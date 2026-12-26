package flows

import (
	"bytes"
	"encoding/binary"
	"errors"
	"net/netip"
	"testing"
	"time"

	nf "github.com/netsampler/goflow2/v2/decoders/netflow"
)

func encode(fields ...any) []byte {
	var b bytes.Buffer
	for _, f := range fields {
		if err := binary.Write(&b, be, f); err != nil {
			panic(err)
		}
	}
	return b.Bytes()
}

var peer = netip.MustParseAddrPort("127.0.0.1:49152")
var a4 = netip.MustParseAddr("192.0.2.3")
var b4 = netip.MustParseAddr("198.51.100.40")
var a6 = netip.MustParseAddr("2001:db8:1::1")
var b6 = netip.MustParseAddr("2001:db8:2::7")

func v5Message() []byte {
	return encode(uint16(5), uint16(1), [20]byte{}, a4.As4(), b4.As4(), [8]byte{}, uint32(12), uint32(3600), [8]byte{}, uint16(12345), uint16(443), [2]byte{}, uint8(6), [9]byte{})
}
func makeSet(id uint16, b []byte) []byte { return encode(id, uint16(len(b)+4), b) }
func message(v uint16, sets ...[]byte) []byte {
	content := bytes.Join(sets, nil)
	if v == 9 {
		return encode(v, uint16(len(sets)), [12]byte{}, uint32(44), content)
	}
	return encode(v, uint16(len(content)+16), [8]byte{}, uint32(44), content)
}
func templateData(v uint16) ([]byte, []byte) {
	id := uint16(0)
	src, dst := a4, b4
	sid, did := uint16(8), uint16(12)
	if v == 10 {
		id = 2
		src, dst = a6, b6
		sid, did = 27, 28
	}
	addressLength := uint16(len(src.AsSlice()))
	header := encode([]uint16{300, 6, sid, addressLength, did, addressLength, 4, 1, 11, 2, 1, 8, 2, 4})
	data := encode(src.AsSlice(), dst.AsSlice(), uint8(17), uint16(53), uint64(1<<35), uint32(73), uint8(0))
	return makeSet(id, header), makeSet(300, data)
}
func sflowMessage() []byte {
	record := encode(uint32(1200), uint32(6), a4.As4(), b4.As4(), []uint32{12345, 443, 0, 0})
	sample := encode([]uint32{12, 1, 100, 1000, 0, 1, 2, 1, 3, uint32(len(record))}, record)
	return encode([]uint32{5, 1}, a4.As4(), []uint32{0, 7, 10000, 1, 1, uint32(len(sample))}, sample)
}
func TestLegacyAndSample(t *testing.T) {
	var d decoder
	for _, tc := range []struct {
		pkt            []byte
		name           string
		bytes, packets uint64
		sampled        bool
	}{{v5Message(), "NetFlow v5", 3600, 12, false}, {sflowMessage(), "sFlow v5", 120000, 100, true}} {
		format, rows, err := d.decode(peer, tc.pkt, time.Now())
		want := record{endpoints{a4, b4, 6, 443}, tc.bytes, tc.packets, tc.sampled}
		if err != nil || len(rows) != 1 || rows[0] != want || format != tc.name {
			t.Fatalf("%s: %v %+v", format, err, rows)
		}
	}
}
func TestTemplates(t *testing.T) {
	t0 := time.Now()
	for _, v := range []uint16{9, 10} {
		var d decoder
		tpl, data := templateData(v)
		_, _, err := d.decode(peer, message(v, tpl), t0)
		if err != nil {
			t.Fatal(v, err)
		}
		_, rows, err := d.decode(peer, message(v, data), t0)
		want := record{endpoints{a4, b4, 17, 53}, 1 << 35, 73, false}
		if v == 10 {
			want.src, want.dst = a6, b6
		}
		if err != nil || len(rows) != 1 || rows[0] != want {
			t.Fatalf("v%d: %v %+v", v, err, rows)
		}
		other := netip.MustParseAddrPort("192.0.2.90:49152")
		for _, test := range []struct {
			peer netip.AddrPort
			when time.Time
		}{{other, t0}, {peer, t0.Add(30 * time.Minute)}} {
			_, r, err := d.decode(test.peer, message(v, data), test.when)
			if len(r) != 0 || !errors.Is(err, nf.ErrorTemplateNotFound) {
				t.Fatalf("unexpected template v%d %v %v", v, err, r)
			}
		}
	}
}
func TestSampledHeaders(t *testing.T) {
	packet := encode([12]byte{}, []uint16{0x88a8, 33, 0x8100, 1, 0x0800}, uint8(0x45), [8]byte{}, uint8(6), [2]byte{}, a4.As4(), b4.As4(), uint16(443), uint16(22))
	if got := readHeader(1, packet); got != (endpoints{a4, b4, 6, 22}) {
		t.Error(got)
	}
	packet[28] = 0x00
	packet[29] = 0x01
	if got := readHeader(1, packet); got.port != 0 {
		t.Error("non-initial fragment", got)
	}
	packet = encode(uint8(0x60), [5]byte{}, uint8(0), uint8(64), a6.As16(), b6.As16(), uint8(17), [7]byte{}, uint16(4444), uint16(53))
	if got := readHeader(12, packet); got != (endpoints{a6, b6, 17, 53}) {
		t.Error(got)
	}
	for i := range packet {
		readHeader(12, packet[:i])
	}
}
func TestShortAndUnknown(t *testing.T) {
	tpl, data := templateData(10)
	var d decoder
	for _, b := range [][]byte{v5Message(), message(10, tpl, data), sflowMessage(), {0, 2, 0, 2}} {
		for i := range b {
			_, rows, _ := d.decode(peer, b[:i], time.Now())
			if len(rows) > 0 {
				t.Fatalf("accepted partial message of %d/%d", i, len(b))
			}
		}
	}
}

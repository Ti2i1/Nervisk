// Package flows aggregates passive exports without retaining packet payloads.
package flows

import (
	"bytes"
	"encoding/binary"
	"errors"
	"net/netip"
	"time"

	nf "github.com/netsampler/goflow2/v2/decoders/netflow"
	v5 "github.com/netsampler/goflow2/v2/decoders/netflowlegacy"
	sf "github.com/netsampler/goflow2/v2/decoders/sflow"
)

const maxDatagram = 9216

var errMessage = errors.New("ungültiges Flow-Datagramm")
var be = binary.BigEndian

type endpoints struct {
	src, dst netip.Addr
	protocol uint8
	port     uint16 // destination transport port, 0 when unknown
}
type record struct {
	endpoints
	bytes, packets uint64
	sampled        bool
}

func (r record) valid() bool {
	return r.src.IsValid() && r.dst.IsValid() && r.src.BitLen() == r.dst.BitLen() && r.bytes > 0
}

type decoder struct{ templates templates }

func (d *decoder) decode(sender netip.AddrPort, data []byte, now time.Time) (format string, records []record, err error) {
	// Keep decoder failures confined to the current datagram. Never log the payload.
	defer func() {
		if recover() != nil {
			format, records, err = "", nil, errMessage
		}
	}()
	if len(data) < 4 || len(data) > maxDatagram {
		return "", nil, errMessage
	}
	buf := bytes.NewBuffer(data)
	version := be.Uint16(data)
	switch {
	case version == 5:
		count := int(be.Uint16(data[2:]))
		if count < 1 || count > 30 || len(data) != 24+48*count {
			return "", nil, errMessage
		}
		var p v5.PacketNetFlowV5
		if err := v5.DecodeMessageVersion(buf, &p); err != nil {
			return "", nil, err
		}
		var a, b [4]byte
		for _, v := range p.Records {
			be.PutUint32(a[:], uint32(v.SrcAddr))
			be.PutUint32(b[:], uint32(v.DstAddr))
			r := record{endpoints{netip.AddrFrom4(a), netip.AddrFrom4(b), v.Proto, v.DstPort}, uint64(v.DOctets), uint64(v.DPkts), p.SamplingInterval&0x3fff > 1}
			if r.valid() {
				records = append(records, r)
			}
		}
		return "NetFlow v5", records, nil
	case version == 9 || version == 10:
		start := 20
		format = "NetFlow v9"
		if version == 10 {
			start, format = 16, "IPFIX"
			if int(be.Uint16(data[2:])) != len(data) {
				return "", nil, errMessage
			}
		}
		if len(data) < start+4 {
			return "", nil, errMessage
		}
		for at := start; at < len(data); {
			if len(data)-at < 4 {
				return "", nil, errMessage
			}
			length := int(be.Uint16(data[at+2:]))
			if length < 4 || length > len(data)-at {
				return "", nil, errMessage
			}
			at += length
		}
		d.templates.prepare(sender, now)
		var v9 nf.NFv9Packet
		var ipfix nf.IPFIXPacket
		err = nf.DecodeMessageVersion(buf, &d.templates, &v9, &ipfix)
		if err != nil && !errors.Is(err, nf.ErrorTemplateNotFound) {
			return "", nil, err
		}
		sets := v9.FlowSets
		if version == 10 {
			sets = ipfix.FlowSets
		}
		for _, set := range sets {
			if dataset, ok := set.(nf.DataFlowSet); ok {
				for _, entry := range dataset.Records {
					if r := fromFields(entry.Values); r.valid() {
						records = append(records, r)
					}
				}
			}
		}
		// A datagram may reference a missing template and contain other valid sets.
		return format, records, err
	case be.Uint32(data) == 5:
		var p sf.Packet
		if err := sf.DecodeMessageVersion(buf, &p); err != nil {
			return "", nil, err
		}
		for _, item := range p.Samples {
			var rate uint32
			var rows []sf.FlowRecord
			switch sample := item.(type) {
			case sf.FlowSample:
				rate, rows = sample.SamplingRate, sample.Records
			case sf.ExpandedFlowSample:
				rate, rows = sample.SamplingRate, sample.Records
			}
			for _, row := range rows {
				if r := fromSample(row.Data, rate); r.valid() {
					records = append(records, r)
					break
				}
			}
		}
		return "sFlow v5", records, nil
	}
	return "", nil, errMessage
}

func number(b []byte) uint64 {
	if len(b) > 8 {
		return 0
	}
	var value uint64
	for _, v := range b {
		value = (value << 8) | uint64(v)
	}
	return value
}
func fromFields(fields []nf.DataField) (r record) {
	var src4, dst4, src6, dst6 netip.Addr
	for _, f := range fields {
		b, ok := f.Value.([]byte)
		if !ok || f.PenProvided {
			continue
		}
		switch f.Type {
		case 1:
			r.bytes = number(b)
		case 2:
			r.packets = number(b)
		case 4:
			if len(b) == 1 {
				r.protocol = b[0]
			}
		case 8:
			if len(b) == 4 {
				src4, _ = netip.AddrFromSlice(b)
			}
		case 11:
			if len(b) == 2 {
				r.port = be.Uint16(b)
			}
		case 12:
			if len(b) == 4 {
				dst4, _ = netip.AddrFromSlice(b)
			}
		case 27:
			if len(b) == 16 {
				src6, _ = netip.AddrFromSlice(b)
			}
		case 28:
			if len(b) == 16 {
				dst6, _ = netip.AddrFromSlice(b)
			}
		case 34:
			r.sampled = number(b) > 1
		}
	}
	if src6.IsValid() && dst6.IsValid() && !(src6.IsUnspecified() && dst6.IsUnspecified()) {
		r.src, r.dst = src6, dst6
	} else {
		r.src, r.dst = src4, dst4
	}
	return r
}

func fromSample(field any, rate uint32) (r record) {
	var ip sf.SampledIPBase
	switch v := field.(type) {
	case sf.SampledHeader:
		r.endpoints = readHeader(v.Protocol, v.HeaderData)
		r.bytes = uint64(v.FrameLength)
	case sf.SampledIPv4:
		ip = v.SampledIPBase
	case sf.SampledIPv6:
		ip = v.SampledIPBase
	default:
		return record{}
	}
	if ip.Length != 0 {
		r.src, _ = netip.AddrFromSlice(ip.SrcIP)
		r.dst, _ = netip.AddrFromSlice(ip.DstIP)
		if ip.Protocol > 255 || ip.DstPort > 65535 {
			return record{}
		}
		r.protocol, r.port = uint8(ip.Protocol), uint16(ip.DstPort)
		r.bytes = uint64(ip.Length)
	}
	if rate == 0 {
		return record{}
	}
	r.packets = uint64(rate)
	r.bytes *= uint64(rate)
	r.sampled = rate > 1
	return r
}

// Read only network addresses, upper-layer protocol and destination port.
// A non-initial fragment has no reliable transport header.
func readHeader(kind uint32, data []byte) (e endpoints) {
	if kind == 1 { // Ethernet, including stacked VLAN tags
		if len(data) < 14 {
			return e
		}
		eth := be.Uint16(data[12:])
		data = data[14:]
		for eth == 0x8100 || eth == 0x88a8 {
			if len(data) < 4 {
				return e
			}
			eth = be.Uint16(data[2:])
			data = data[4:]
		}
		switch eth {
		case 0x0800:
			kind = 11
		case 0x86dd:
			kind = 12
		default:
			return e
		}
	}
	switch kind {
	case 11:
		if len(data) < 20 || data[0]>>4 != 4 {
			return e
		}
		header := int(data[0]&15) * 4
		if header < 20 || header > len(data) {
			return e
		}
		e.src, _ = netip.AddrFromSlice(data[12:16])
		e.dst, _ = netip.AddrFromSlice(data[16:20])
		e.protocol = data[9]
		if be.Uint16(data[6:])&0x1fff != 0 {
			return e
		}
		data = data[header:]
	case 12:
		if len(data) < 40 || data[0]>>4 != 6 {
			return e
		}
		e.src, _ = netip.AddrFromSlice(data[8:24])
		e.dst, _ = netip.AddrFromSlice(data[24:40])
		e.protocol = data[6]
		data = data[40:]
		for i := 0; i < 8; i++ {
			if len(data) < 2 {
				return e
			}
			n := 0
			switch e.protocol {
			case 0, 43, 60:
				n = (int(data[1]) + 1) * 8
			case 44:
				if len(data) < 8 {
					return e
				}
				if be.Uint16(data[2:])&0xfff8 != 0 {
					e.protocol = data[0]
					return e
				}
				n = 8
			case 51:
				n = (int(data[1]) + 2) * 4
			}
			if n == 0 {
				break
			}
			if n > len(data) {
				return e
			}
			e.protocol = data[0]
			data = data[n:]
		}
	default:
		return e
	}
	if (e.protocol == 6 || e.protocol == 17 || e.protocol == 132) && len(data) >= 4 {
		e.port = be.Uint16(data[2:])
	}
	return e
}

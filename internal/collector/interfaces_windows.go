package collector

import (
	"context"
	"errors"
	"net"
	"time"
	"unsafe"

	"github.com/Ti2i1/SteadyNet/internal/core"
	"golang.org/x/sys/windows"
)

// On Windows, each net.Interface.Addrs call enumerates every adapter again.
// Fetch the addresses together, then read the current 64-bit counters by LUID.
func readInterfaces(ctx context.Context, r *core.Reading, now time.Time) error {
	const flags = windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST | windows.GAA_FLAG_SKIP_DNS_SERVER
	size := uint32(16 << 10)
	for attempt := 0; attempt < 3 && size > 0 && size <= 16<<20; attempt++ {
		data := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&data[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, first, &size)
		if errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			continue
		}
		if err != nil {
			return err
		}
		for a := first; a != nil; a = a.Next {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if a.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
				continue
			}
			name := windows.UTF16PtrToString(a.FriendlyName)
			mac := net.HardwareAddr(a.PhysicalAddress[:min(int(a.PhysicalAddressLength), len(a.PhysicalAddress))])
			p := core.Port{ID: "local:" + name, Name: name, MAC: mac.String(), MTU: int(int32(a.Mtu)), Status: "disabled"}
			if a.OperStatus == windows.IfOperStatusUp {
				p.Status = "up"
			}
			for u := a.FirstUnicastAddress; u != nil; u = u.Next {
				ip := u.Address.IP()
				if ip == nil {
					continue
				}
				mask := net.CIDRMask(int(u.OnLinkPrefixLength), len(ip)*8)
				if mask != nil {
					addAddress(&r.Device, &p, ip, (&net.IPNet{IP: ip, Mask: mask}).String())
				}
			}
			row := windows.MibIfRow2{InterfaceLuid: a.Luid}
			if err := windows.GetIfEntry2Ex(windows.MibIfEntryNormal, &row); err != nil {
				// An adapter can disappear between enumeration and measurement.
				p.Status = "unknown"
			} else {
				p.Errors = row.InErrors + row.OutErrors
				p.Discards = row.InDiscards + row.OutDiscards
				if p.Status == "up" && row.ReceiveLinkSpeed == row.TransmitLinkSpeed && row.ReceiveLinkSpeed != ^uint64(0) {
					p.Speed = row.ReceiveLinkSpeed
				}
				r.Counters[p.ID] = core.Counter{At: now, RX: row.InOctets, TX: row.OutOctets, Bits: 64, Epoch: a.Luid}
			}
			r.Device.Ports = append(r.Device.Ports, p)
		}
		return nil
	}
	return windows.ERROR_BUFFER_OVERFLOW
}

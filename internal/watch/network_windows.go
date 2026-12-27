package watch

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ipHelper       = windows.NewLazySystemDLL("iphlpapi.dll")
	getIPNetTable  = ipHelper.NewProc("GetIpNetTable")
	icmpCreateFile = ipHelper.NewProc("IcmpCreateFile")
	icmpClose      = ipHelper.NewProc("IcmpCloseHandle")
	icmpEcho       = ipHelper.NewProc("IcmpSendEcho2Ex")
)

func adapterDetails(_ []net.Interface) map[int]adapterInfo {
	info := map[int]adapterInfo{}
	size := uint32(16 << 10)
	for attempts := 0; attempts < 3; attempts++ {
		data := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&data[0]))
		err := windows.GetAdaptersAddresses(windows.AF_INET, windows.GAA_FLAG_INCLUDE_GATEWAYS, 0, first, &size)
		if errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			continue
		}
		if err == nil {
			for adapter := first; adapter != nil; adapter = adapter.Next {
				// The gateway lookup already contains all unicast IPv4 prefixes.
				details := adapterInfo{prefixes: []netip.Prefix{}}
				for u := adapter.FirstUnicastAddress; u != nil; u = u.Next {
					if ip, ok := netip.AddrFromSlice(u.Address.IP()); ok && ip.Is4() && u.OnLinkPrefixLength <= 32 {
						details.prefixes = append(details.prefixes, netip.PrefixFrom(ip, int(u.OnLinkPrefixLength)))
					}
				}
				for gateway := adapter.FirstGatewayAddress; gateway != nil; gateway = gateway.Next {
					if ip, ok := netip.AddrFromSlice(gateway.Address.IP()); ok && ip.Unmap().Is4() {
						details.gateway = ip.Unmap()
						break
					}
				}
				info[int(adapter.IfIndex)] = details
			}
		}
		break
	}

	// MIB_IPNETTABLE contains a DWORD count and fixed-size MIB_IPNETROWs.
	// Use only complete dynamic entries. A cache entry alone is not a reply.
	size = 0
	getIPNetTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if size < 4 || size > 16<<20 {
		return info
	}
	data := make([]byte, size)
	rc, _, _ := getIPNetTable.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&size)), 0)
	if rc != 0 {
		return info
	}
	const rowSize = 24
	count := min(int(binary.LittleEndian.Uint32(data)), (len(data)-4)/rowSize)
	for i := 0; i < count; i++ {
		row := data[4+i*rowSize:][:rowSize]
		if binary.LittleEndian.Uint32(row[20:]) != 3 || binary.LittleEndian.Uint32(row[4:]) != 6 {
			continue
		}
		idx := int(binary.LittleEndian.Uint32(row))
		adapter := info[idx]
		if adapter.cache == nil {
			adapter.cache = map[netip.Addr]string{}
		}
		adapter.cache[netip.AddrFrom4([4]byte(row[16:20]))] = net.HardwareAddr(row[8:14]).String()
		info[idx] = adapter
	}
	return info
}

// The Windows ICMP API accepts an explicit source address and works without
// opening a raw socket. This call is synchronous and bounded by echoTimeout.
func ping(ctx context.Context, source, target netip.Addr) (time.Duration, error) {
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	handle, _, err := icmpCreateFile.Call()
	if handle == uintptr(windows.InvalidHandle) {
		return 0, err
	}
	defer icmpClose.Call(handle)
	ip := func(addr netip.Addr) uintptr {
		v := addr.As4()
		return uintptr(binary.LittleEndian.Uint32(v[:]))
	}
	var reply [128]byte
	request := []byte("SteadyNet")
	start := time.Now()
	n, _, err := icmpEcho.Call(handle, 0, 0, 0, ip(source), ip(target),
		uintptr(unsafe.Pointer(&request[0])), uintptr(len(request)), 0,
		uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), uintptr(echoTimeout.Milliseconds()))
	if n == 0 {
		// IP_REQ_TIMED_OUT or one of the ICMP destination-unreachable codes.
		if code, ok := err.(windows.Errno); ok && (code == 11010 || code >= 11002 && code <= 11005) {
			return 0, errNoReply
		}
		return 0, err
	}
	// The first two DWORDs of ICMP_ECHO_REPLY are address and IP status.
	if binary.LittleEndian.Uint32(reply[4:]) != 0 || netip.AddrFrom4([4]byte(reply[:4])) != target {
		return 0, errNoReply
	}
	return time.Since(start), nil
}

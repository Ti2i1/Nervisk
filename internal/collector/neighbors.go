package collector

import (
	"context"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Ti2i1/SteadyNet/internal/core"
	snmp "github.com/gosnmp/gosnmp"
)

const (
	lldpLocal      = ".1.0.8802.1.1.2.1.3.7.1.3"
	lldpRemote     = ".1.0.8802.1.1.2.1.4.1.1.7"
	lldpManagement = ".1.0.8802.1.1.2.1.4.2.1.3"
	cdpCache       = ".1.3.6.1.4.1.9.9.23.1.2.1.1"
)

func indexParts(name, root string, n int) []string {
	suffix, ok := strings.CutPrefix(name, root+".")
	if !ok {
		return nil
	}
	parts := strings.Split(suffix, ".")
	if len(parts) != n {
		return nil
	}
	for _, part := range parts {
		if _, err := strconv.ParseUint(part, 10, 32); err != nil {
			return nil
		}
	}
	return parts
}

// Only unambiguous addresses are suggested for enrollment. Link-local v6
// addresses cannot be routed without the operator's interface scope.
func managementAddress(raw []byte) string {
	addr, ok := netip.AddrFromSlice(raw)
	addr = addr.Unmap()
	if !ok || !addr.IsGlobalUnicast() || addr.IsLoopback() {
		return ""
	}
	return addr.String()
}
func lldpAddress(name string) (string, string) {
	// lldpRemTimeMark, localPort, remIndex, addressFamily, length, octets.
	parts := indexParts(name, lldpManagement, 9)
	if parts == nil {
		parts = indexParts(name, lldpManagement, 21)
	}
	if parts == nil {
		return "", ""
	}
	if !(parts[3] == "1" && parts[4] == "4" && len(parts) == 9 ||
		parts[3] == "2" && parts[4] == "16" && len(parts) == 21) {
		return "", ""
	}
	var raw []byte
	for _, part := range parts[5:] {
		n, err := strconv.ParseUint(part, 10, 8)
		if err != nil {
			return "", ""
		}
		raw = append(raw, byte(n))
	}
	return strings.Join(parts[:3], "."), managementAddress(raw)
}

func remoteLabel(p snmp.SnmpPDU) string {
	// A port ID can be a binary chassis-specific identifier.
	if b, ok := p.Value.([]byte); ok && !utf8.Valid(b) {
		return ""
	}
	return textValue(p)
}
func snmpNeighbors(ctx context.Context, c *snmp.GoSNMP, d core.Device, cisco bool) []core.Link {
	columns := func(root string, n int) map[string]snmp.SnmpPDU {
		values := make(map[string]snmp.SnmpPDU)
		if ctx.Err() != nil {
			return values
		}
		_ = walk(ctx, c, root, 256, func(p snmp.SnmpPDU) {
			if parts := indexParts(p.Name, root, n); parts != nil {
				values[strings.Join(parts, ".")] = p
			}
		})
		return values
	}
	known := map[string]core.Port{}
	byLabel := map[string]string{}
	for _, p := range d.Ports {
		known[p.ID] = p
		if _, ok := byLabel[p.Name]; ok {
			byLabel[p.Name] = ""
		} else {
			byLabel[p.Name] = p.ID
		}
	}
	list := []core.Link{}
	systems := columns(lldpNames, 3)
	addresses := map[string]string{}
	if ctx.Err() == nil {
		_ = walk(ctx, c, lldpManagement, 256, func(p snmp.SnmpPDU) {
			key, ip := lldpAddress(p.Name)
			if ip == "" {
				return
			}
			// Prefer a usable IPv4 management address when both families are listed.
			if v := addresses[key]; v == "" || strings.Contains(v, ":") && !strings.Contains(ip, ":") {
				addresses[key] = ip
			}
			if _, ok := systems[key]; !ok && len(systems) < 256 {
				systems[key] = snmp.SnmpPDU{}
			}
		})
	}
	if len(systems) > 0 {
		local, remote := columns(lldpLocal, 1), columns(lldpRemote, 3)
		for id, p := range systems {
			name, ip := textValue(p), addresses[id]
			if name == "" && ip == "" {
				continue
			}
			idx := strings.Split(id, ".")[1]
			label := remoteLabel(local[idx])
			port := byLabel[label]
			if label == "" {
				label = "LLDP " + idx
				port = ""
			}
			list = append(list, core.Link{From: d.ID, To: name, Name: name, Address: ip, Local: label, Remote: remoteLabel(remote[id]), Port: port, Source: "LLDP"})
		}
	}
	if cisco {
		devices := columns(cdpNames, 2)
		if len(devices) > 0 {
			remote := columns(cdpCache+".7", 2)
			kind, addr := columns(cdpCache+".3", 2), columns(cdpCache+".4", 2)
			primaryKind, primaryAddr := columns(cdpCache+".19", 2), columns(cdpCache+".20", 2)
			read := func(t, p snmp.SnmpPDU) string {
				n, _ := number(t)
				b, _ := p.Value.([]byte)
				if n == 1 && len(b) == 4 || n == 20 && len(b) == 16 {
					return managementAddress(b)
				}
				return ""
			}
			for id, p := range devices {
				idx := strings.Split(id, ".")[0]
				name := textValue(p)
				ip := read(primaryKind[id], primaryAddr[id])
				if ip == "" {
					ip = read(kind[id], addr[id])
				}
				if name == "" && ip == "" {
					continue
				}
				port := d.ID + ":" + idx
				label := known[port].Name
				if label == "" {
					label = "ifIndex " + idx
					port = ""
				}
				list = append(list, core.Link{From: d.ID, To: name, Name: name, Address: ip, Local: label, Remote: remoteLabel(remote[id]), Port: port, Source: "CDP"})
			}
		}
	}
	slices.SortFunc(list, func(a, b core.Link) int {
		for _, pair := range [][2]string{{a.Local, b.Local}, {a.Source, b.Source}, {a.Name, b.Name}, {a.Address, b.Address}, {a.Remote, b.Remote}} {
			if n := strings.Compare(pair[0], pair[1]); n != 0 {
				return n
			}
		}
		return 0
	})
	return list
}

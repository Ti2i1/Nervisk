package monitor

import (
	"net/netip"
	"strings"

	"github.com/Ti2i1/SteadyNet/internal/core"
)

func identityKey(s string) string {
	if addr, err := netip.ParseAddr(s); err == nil {
		return addr.Unmap().String()
	}
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
}

func (n *network) rebuildLinks() {
	names := map[string]string{}
	add := func(name, id string) {
		k := identityKey(name)
		if k == "" {
			return
		}
		if v, ok := names[k]; ok && v != id {
			names[k] = ""
			return
		}
		names[k] = id
	}
	for _, d := range n.state.Devices {
		if d.Kind == "sensor" {
			continue
		} // Push identities are not network hostnames.
		add(d.Name, d.ID)
		add(d.Address, d.ID)
		for _, detail := range d.Details {
			if detail.Label == "System name" {
				add(detail.Value, d.ID)
			}
		}
	}
	links, records := []core.Link{}, []core.Link{}
	seen := map[[2]string]bool{}
	for _, d := range n.state.Devices {
		for _, link := range n.links[d.ID] {
			if link.Source != "Configured" {
				if link.Name == "" {
					link.Name = link.To
				}
				named, hasName := names[identityKey(link.Name)]
				address, hasAddress := names[identityKey(link.Address)]
				link.To = ""
				switch {
				case hasAddress && address == "", address != "" && named != "" && address != named:
					link.Conflict = true
				case address != "":
					link.To = address
				case hasName && named == "":
					link.Conflict = true
				default:
					link.To = named
				}
				if link.From == link.To {
					link.To = ""
					link.Conflict = true
				}
				records = append(records, link)
			}
			if link.To == "" || link.From == link.To {
				continue
			}
			k := [2]string{min(link.From, link.To), max(link.From, link.To)}
			if seen[k] {
				continue
			}
			seen[k] = true
			links = append(links, link)
		}
	}
	n.state.Links = links
	n.state.Neighbors = records
}

// Demonstration neighbours include both managed and new devices. No endpoint
// is contacted or offered for enrollment in demo mode.
func demoNeighbors(devices []core.Device, links []core.Link) []core.Link {
	byID := map[string]core.Device{}
	ports := map[string]string{}
	for _, d := range devices {
		byID[d.ID] = d
		for _, p := range d.Ports {
			ports[p.ID] = p.Name
		}
	}
	out := []core.Link{}
	for _, link := range links {
		device := byID[link.To]
		link.Name, link.Address, link.Local, link.Source = device.Name, device.Address, ports[link.Port], "LLDP"
		if device.Vendor == "Cisco" {
			link.Source = "CDP"
		}
		if len(device.Ports) > 0 {
			link.Remote = device.Ports[0].Name
		}
		out = append(out, link)
	}
	return append(out, core.Link{From: "demo-0", Local: "Gi1/0/7", Port: "demo-0:7", Remote: "Gi1/0/48", Name: "ACCESS-SW-03", Address: "192.0.2.87", Source: "LLDP"},
		core.Link{From: "demo-2", Local: "Gi1/0/4", Port: "demo-2:4", Remote: "eth0", Name: "WLAN-AP-03", Address: "2001:db8:20::17", Source: "LLDP"})
}

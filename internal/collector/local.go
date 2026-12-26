package collector

import (
	"context"

	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	psnet "github.com/shirou/gopsutil/v4/net"
)

func Local(ctx context.Context, now time.Time) core.Reading {
	name, _ := os.Hostname()
	if name == "" {
		name = "Localhost"
	}
	d := core.Device{ID: "local", Name: name, Kind: "server", Site: "Lokal", Status: "up", Source: "OS", Model: runtime.GOOS + " / " + runtime.GOARCH, LastSeen: now.Unix(), Ports: []core.Port{}}
	if h, err := host.InfoWithContext(ctx); err == nil {
		d.Uptime = h.Uptime
		d.Details = append(d.Details, core.Detail{Label: "System", Value: h.Platform + " " + h.PlatformVersion}, core.Detail{Label: "Kernel", Value: h.KernelVersion})
	}
	if m, err := mem.VirtualMemoryWithContext(ctx); err == nil && m.Total > 0 {
		addSensor(&d, core.Sensor{ID: "local/memory", Name: "Arbeitsspeicher", Category: "memory", Source: "OS", Unit: "B", Value: value(float64(m.Used)), Capacity: value(float64(m.Total))})
	}
	if c, err := cpu.PercentWithContext(ctx, 0, false); err == nil && len(c) > 0 && c[0] >= 0 && c[0] <= 100 {
		addSensor(&d, core.Sensor{ID: "local/cpu", Name: "CPU", Category: "cpu", Source: "OS", Unit: "%", Value: value(c[0])})
	}
	root := "/"
	if runtime.GOOS == "windows" {
		root = os.Getenv("SystemDrive") + string(os.PathSeparator)
	}
	if usage, err := disk.UsageWithContext(ctx, root); err == nil && usage.Total > 0 {
		addSensor(&d, core.Sensor{ID: "local/system", Name: "Systemlaufwerk " + root, Category: "storage", Source: "OS", Unit: "B", Value: value(float64(usage.Used)), Capacity: value(float64(usage.Total))})
	}
	r := core.Reading{Device: d, Counters: map[string]core.Counter{}}
	ifaces, err := net.Interfaces()
	stats, statErr := psnet.IOCountersWithContext(ctx, true)
	if err != nil || statErr != nil {
		r.Device.Status = "unknown"
		r.Device.Message = "Schnittstellen konnten nicht gelesen werden"
		r.Device.LastSeen = 0
		return r
	}
	byName := make(map[string]psnet.IOCountersStat, len(stats))
	for _, stat := range stats {
		byName[stat.Name] = stat
	}
	for _, nic := range ifaces {
		if nic.Flags&net.FlagLoopback != 0 {
			continue
		}
		p := core.Port{ID: "local:" + nic.Name, Name: nic.Name, MAC: nic.HardwareAddr.String(), MTU: nic.MTU, Status: "disabled"}
		if nic.Flags&net.FlagUp != 0 {
			p.Status = "up"
			if nic.Flags&net.FlagRunning == 0 {
				p.Status = "down"
			}
		}
		addresses, _ := nic.Addrs()
		var ips []string
		for _, a := range addresses {
			ip, _, err := net.ParseCIDR(a.String())
			if err != nil {
				continue
			}
			ips = append(ips, a.String())
			if p.Status == "up" && (r.Device.Address == "" || ip.To4() != nil && strings.Contains(r.Device.Address, ":")) {
				r.Device.Address = ip.String()
			}
		}
		p.Alias = strings.Join(ips, ", ")
		if runtime.GOOS == "linux" && filepath.Base(nic.Name) == nic.Name {
			speed, _ := os.ReadFile(filepath.Join("/sys/class/net", nic.Name, "speed"))
			mbps, err := strconv.ParseUint(strings.TrimSpace(string(speed)), 10, 32)
			if err == nil && mbps != 0xffffffff {
				p.Speed = mbps * 1_000_000
			}
			dup, _ := os.ReadFile(filepath.Join("/sys/class/net", nic.Name, "duplex"))
			switch strings.TrimSpace(string(dup)) {
			case "full":
				p.Duplex = "Vollduplex"
			case "half":
				p.Duplex = "Halbduplex"
			}
		}
		if st, ok := byName[nic.Name]; ok {
			p.Errors = st.Errin + st.Errout
			p.Discards = st.Dropin + st.Dropout
			r.Counters[p.ID] = core.Counter{At: now, RX: st.BytesRecv, TX: st.BytesSent, Bits: 64, Epoch: uint64(nic.Index)}
		}
		r.Device.Ports = append(r.Device.Ports, p)
	}
	slices.SortStableFunc(r.Device.Ports, func(a, b core.Port) int {
		if a.Status == "up" && b.Status != "up" {
			return -1
		}
		if a.Status != "up" && b.Status == "up" {
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return r
}

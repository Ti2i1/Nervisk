package collector

import (
	"context"
	"net"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
)

// Platform and kernel describe the running system. Reading the complete host
// inventory every five seconds also enumerates processes and virtualization.
var systemDetails = sync.OnceValue(func() []core.Detail {
	var details []core.Detail
	if platform, _, version, err := host.PlatformInformation(); err == nil {
		details = append(details, core.Detail{Label: "System", Value: strings.TrimSpace(platform + " " + version)})
	}
	if kernel, err := host.KernelVersion(); err == nil {
		details = append(details, core.Detail{Label: "Kernel", Value: kernel})
	}
	return details
})

func Local(ctx context.Context, now time.Time) core.Reading {
	name, _ := os.Hostname()
	if name == "" {
		name = "Localhost"
	}
	d := core.Device{ID: "local", Name: name, Kind: "server", Site: "Local", Status: "up", Source: "OS", Model: runtime.GOOS + " / " + runtime.GOARCH, LastSeen: now.Unix(), Ports: []core.Port{}}
	d.Details = slices.Clone(systemDetails())
	d.Uptime, _ = host.UptimeWithContext(ctx)
	if m, err := mem.VirtualMemoryWithContext(ctx); err == nil && m.Total > 0 {
		addSensor(&d, core.Sensor{ID: "local/memory", Name: "Memory", Category: "memory", Source: "OS", Unit: "B", Value: value(float64(m.Used)), Capacity: value(float64(m.Total))})
	}
	if c, err := cpu.PercentWithContext(ctx, 0, false); err == nil && len(c) > 0 && c[0] >= 0 && c[0] <= 100 {
		addSensor(&d, core.Sensor{ID: "local/cpu", Name: "CPU", Category: "cpu", Source: "OS", Unit: "%", Value: value(c[0])})
	}
	root := "/"
	if runtime.GOOS == "windows" {
		root = os.Getenv("SystemDrive") + string(os.PathSeparator)
	}
	if usage, err := disk.UsageWithContext(ctx, root); err == nil && usage.Total > 0 {
		addSensor(&d, core.Sensor{ID: "local/system", Name: "System drive " + root, Category: "storage", Source: "OS", Unit: "B", Value: value(float64(usage.Used)), Capacity: value(float64(usage.Total))})
	}
	r := core.Reading{Device: d, Counters: map[string]core.Counter{}}
	if err := readInterfaces(ctx, &r, now); err != nil {
		r.Device.Status = "unknown"
		r.Device.Message = "Unable to read network interfaces"
		r.Device.LastSeen = 0
		r.Device.Ports = []core.Port{}
		r.Counters = nil
		return r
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

func addAddress(d *core.Device, p *core.Port, ip net.IP, cidr string) {
	if p.Alias != "" {
		p.Alias += ", "
	}
	p.Alias += cidr
	if p.Status == "up" && (d.Address == "" || ip.To4() != nil && strings.Contains(d.Address, ":")) {
		d.Address = ip.String()
	}
}

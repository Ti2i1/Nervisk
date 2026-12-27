//go:build !windows

package collector

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/core"
	psnet "github.com/shirou/gopsutil/v4/net"
)

func readInterfaces(ctx context.Context, r *core.Reading, now time.Time) error {
	ifaces, err := net.Interfaces()
	if err != nil {
		return err
	}
	stats, err := psnet.IOCountersWithContext(ctx, true)
	if err != nil {
		return err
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
		for _, a := range addresses {
			if address, ok := a.(*net.IPNet); ok {
				addAddress(&r.Device, &p, address.IP, address.String())
			}
		}
		if runtime.GOOS == "linux" && filepath.Base(nic.Name) == nic.Name {
			speed, _ := os.ReadFile(filepath.Join("/sys/class/net", nic.Name, "speed"))
			mbps, err := strconv.ParseUint(strings.TrimSpace(string(speed)), 10, 32)
			if err == nil && mbps != 0xffffffff {
				p.Speed = mbps * 1_000_000
			}
			dup, _ := os.ReadFile(filepath.Join("/sys/class/net", nic.Name, "duplex"))
			switch strings.TrimSpace(string(dup)) {
			case "full":
				p.Duplex = "Full duplex"
			case "half":
				p.Duplex = "Half duplex"
			}
		}
		if st, ok := byName[nic.Name]; ok {
			p.Errors = st.Errin + st.Errout
			p.Discards = st.Dropin + st.Dropout
			r.Counters[p.ID] = core.Counter{At: now, RX: st.BytesRecv, TX: st.BytesSent, Bits: 64, Epoch: uint64(nic.Index)}
		}
		r.Device.Ports = append(r.Device.Ports, p)
	}
	return nil
}

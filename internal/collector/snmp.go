package collector

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Ti2i1/SteadyNet/internal/core"
	snmp "github.com/gosnmp/gosnmp"
)

const (
	system    = ".1.3.6.1.2.1.1"
	ifEntry   = ".1.3.6.1.2.1.2.2.1"
	ifXEntry  = ".1.3.6.1.2.1.31.1.1.1"
	entity    = ".1.3.6.1.2.1.47.1.1.1.1"
	lldpNames = ".1.0.8802.1.1.2.1.4.1.1.9"
	cdpNames  = ".1.3.6.1.4.1.9.9.23.1.2.1.1.6"
	ciscoCPU  = ".1.3.6.1.4.1.9.9.109.1.1.1.1.8"
)

func session(ctx context.Context, t core.Target, secret core.Secret) *snmp.GoSNMP {
	s := &snmp.GoSNMP{Context: ctx, Target: t.Host, Port: t.Port, Transport: "udp", Timeout: 2 * time.Second, MaxRepetitions: 24}
	switch t.Version {
	case "1":
		s.Version = snmp.Version1
		s.Community = secret.Community
	case "2c":
		s.Version = snmp.Version2c
		s.Community = secret.Community
	case "3":
		s.Version = snmp.Version3
		s.SecurityModel = snmp.UserSecurityModel
		s.MsgFlags = snmp.AuthPriv
		s.SecurityParameters = &snmp.UsmSecurityParameters{UserName: t.User,
			AuthenticationProtocol: snmp.SHA256, AuthenticationPassphrase: secret.Auth,
			PrivacyProtocol: snmp.AES, PrivacyPassphrase: secret.Privacy}
	}
	return s
}
func textValue(p snmp.SnmpPDU) string {
	var s string
	switch v := p.Value.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return ""
	}
	if len(s) > 400 {
		s = s[:400]
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}
func number(p snmp.SnmpPDU) (uint64, bool) {
	switch n := p.Value.(type) {
	case uint32:
		return uint64(n), true
	case uint64:
		return n, true
	case uint:
		return uint64(n), true
	case int:
		if n >= 0 {
			return uint64(n), true
		}
	case int32:
		if n >= 0 {
			return uint64(n), true
		}
	case int64:
		if n >= 0 {
			return uint64(n), true
		}
	}
	return 0, false
}

type table map[int]map[int]snmp.SnmpPDU

func (tab table) put(root string, p snmp.SnmpPDU) {
	col, idx, ok := strings.Cut(strings.TrimPrefix(p.Name, root+"."), ".")
	if !ok {
		return
	}
	c, e := strconv.Atoi(col)
	i, ei := strconv.Atoi(idx)
	if e != nil || ei != nil || i <= 0 || i > 2147483647 || c <= 0 || c > 64 {
		return
	}
	if tab[i] == nil {
		tab[i] = map[int]snmp.SnmpPDU{}
	}
	tab[i][c] = p
}
func (tab table) indices() []int {
	ids := make([]int, 0, len(tab))
	for i := range tab {
		ids = append(ids, i)
	}
	slices.Sort(ids)
	return ids
}
func walk(ctx context.Context, c *snmp.GoSNMP, root string, budget int, visit func(snmp.SnmpPDU)) error {
	fn := func(p snmp.SnmpPDU) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if budget <= 0 {
			return errors.New("MIB table limit reached")
		}
		budget--
		visit(p)
		return nil
	}
	if c.Version == snmp.Version1 {
		return c.Walk(root, fn)
	}
	return c.BulkWalk(root, fn)
}

func readSNMP(ctx context.Context, t core.Target, s core.Secret) core.Reading {
	d := baseDevice(t)
	d.Status = "down"
	d.Kind = "unknown"
	d.Source = "SNMPv" + t.Version
	r := core.Reading{Device: d, Counters: map[string]core.Counter{}}
	c := session(ctx, t, s)
	if err := c.Connect(); err != nil {
		r.Device.Message = "SNMP-Verbindung fehlgeschlagen"
		return r
	}
	defer c.Close()
	start := time.Now()
	packet, err := c.Get([]string{system + ".1.0", system + ".2.0", system + ".3.0", system + ".5.0"})
	if err != nil || packet == nil || packet.PDUType != snmp.GetResponse || packet.Error != snmp.NoError || len(packet.Variables) != 4 {
		r.Device.Message = "SNMP-Abfrage fehlgeschlagen. Ziel, Berechtigungen und Version prüfen."
		return r
	}
	d.Latency = milliseconds(time.Since(start))
	d.LastSeen = time.Now().Unix()
	d.Status = "up"
	desc, object, sysName := textValue(packet.Variables[0]), textValue(packet.Variables[1]), textValue(packet.Variables[3])
	ticks, ok := number(packet.Variables[2])
	if !ok && desc == "" && object == "" && sysName == "" {
		r.Device.Message = "Kein Zugriff auf System-MIB"
		return r
	}
	d.Uptime = ticks / 100
	d.Vendor, d.Kind = identify(object, desc)
	d.Model = desc
	add := func(label, value string) {
		if value != "" {
			d.Details = append(d.Details, core.Detail{Label: label, Value: value})
		}
	}
	add("Systemname", sysName)
	add("sysObjectID", object)
	// Standard port telemetry always takes precedence over optional profiles.
	base, ext := table{}, table{}
	err = walk(ctx, c, ifEntry, 24*512, func(p snmp.SnmpPDU) { base.put(ifEntry, p) })
	if err != nil {
		d.Message = "IF-MIB unvollständig"
	}
	if c.Version != snmp.Version1 {
		if err := walk(ctx, c, ifXEntry, 20*512, func(p snmp.SnmpPDU) { ext.put(ifXEntry, p) }); err != nil {
			d.Message = "Erweiterte IF-MIB unvollständig"
		}
	}
	at := time.Now()
	d.Ports, r.Counters = interfaces(t.ID, base, ext, at)
	if len(d.Ports) == 0 {
		d.Message = "Keine lesbaren Schnittstellen"
	}
	parts := table{}
	_ = walk(ctx, c, entity, 4096, func(p snmp.SnmpPDU) { parts.put(entity, p) })
	for _, i := range parts.indices() {
		row := parts[i]
		class, _ := number(row[5])
		if class != 3 {
			continue
		}
		if model := textValue(row[13]); model != "" {
			d.Model = model
		}
		if vendor := textValue(row[12]); vendor != "" {
			d.Vendor = vendor
		}
		add("Seriennummer", textValue(row[11]))
		add("Hardware", textValue(row[8]))
		add("Firmware", textValue(row[9]))
		add("Software", textValue(row[10]))
		break
	}
	neighbors := func(root, method string, index int) {
		_ = walk(ctx, c, root, 128, func(p snmp.SnmpPDU) {
			id := strings.Split(strings.TrimPrefix(p.Name, root+"."), ".")
			if len(id) <= index {
				return
			}
			name := textValue(p)
			if name == "" {
				return
			}
			// LLDP local port numbers are not necessarily IF-MIB indexes.
			port := ""
			if method == "CDP" {
				port = t.ID + ":" + id[index]
			}
			r.Links = append(r.Links, core.Link{From: t.ID, To: name, Port: port, Source: method})
			add(method+" · "+id[index], name)
		})
	}
	neighbors(lldpNames, "LLDP", 1)
	if strings.HasPrefix(object, ".1.3.6.1.4.1.9.") || strings.Contains(strings.ToLower(d.Vendor), "cisco") {
		neighbors(cdpNames, "CDP", 0)
		_ = walk(ctx, c, ciscoCPU, 16, func(p snmp.SnmpPDU) {
			if pct, ok := number(p); ok && pct <= 100 {
				add("CPU · 1 Min.", fmt.Sprintf("%d %%", pct))
			}
		})
	}
	r.Device = d
	return r
}

func interfaces(id string, base, ext table, now time.Time) ([]core.Port, map[string]core.Counter) {
	ports := []core.Port{}
	counters := map[string]core.Counter{}
	for _, idx := range base.indices() {
		if len(ports) == 512 {
			break
		}
		b, x := base[idx], ext[idx]
		p := core.Port{ID: id + ":" + strconv.Itoa(idx), Name: textValue(x[1]), Alias: textValue(x[18]), Status: "unknown"}
		if p.Name == "" {
			p.Name = textValue(b[2])
		}
		if p.Name == "" {
			p.Name = fmt.Sprintf("ifIndex %d", idx)
		}
		speed, _ := number(b[5])
		if speed == 0xffffffff {
			speed = 0
		}
		if m, ok := number(x[15]); ok && m > 0 && m < 0xffffffff {
			speed = m * 1_000_000
		}
		p.Speed = speed
		mtu, _ := number(b[4])
		p.MTU = int(mtu)
		if mac, ok := b[6].Value.([]byte); ok && len(mac) == 6 {
			p.MAC = net.HardwareAddr(mac).String()
		}
		admin, _ := number(b[7])
		oper, _ := number(b[8])
		switch {
		case admin == 2:
			p.Status = "disabled"
		case oper == 1:
			p.Status = "up"
		case admin == 1 && (oper == 2 || oper == 6 || oper == 7):
			p.Status = "down"
		}
		e1, _ := number(b[14])
		e2, _ := number(b[20])
		p.Errors = e1 + e2
		d1, _ := number(b[13])
		d2, _ := number(b[19])
		p.Discards = d1 + d2
		rx, a := number(x[6])
		tx, both := number(x[10])
		bits := 64
		if !a || !both {
			rx, a = number(b[10])
			tx, both = number(b[16])
			bits = 32
		}
		epoch, _ := number(x[19])
		if a && both {
			counters[p.ID] = core.Counter{At: now, RX: rx, TX: tx, Bits: bits, Epoch: epoch}
		}
		ports = append(ports, p)
	}
	return ports, counters
}
func identify(oid, description string) (string, string) {
	vendor := ""
	for id, name := range map[string]string{"9": "Cisco", "11": "HPE", "2636": "Juniper", "8072": "Net-SNMP", "12356": "Fortinet", "14988": "MikroTik", "14823": "Aruba", "6876": "VMware", "41112": "Ubiquiti", "2011": "Huawei", "807": "SynOptics", "6574": "Synology"} {
		if strings.HasPrefix(strings.TrimPrefix(oid, "."), "1.3.6.1.4.1."+id+".") {
			vendor = name
			break
		}
	}
	lower := strings.ToLower(description)
	for _, entry := range [][2]string{{"firewall", "firewall"}, {"fortigate", "firewall"}, {"adaptive security", "firewall"}, {"access point", "ap"}, {"wireless ap", "ap"}, {"catalyst", "switch"}, {"switch", "switch"}, {"nexus", "switch"}, {"router", "router"}, {"linux", "server"}, {"windows", "server"}} {
		if strings.Contains(lower, entry[0]) {
			return vendor, entry[1]
		}
	}
	return vendor, "unknown"
}

package events

import (
	"crypto/subtle"
	"fmt"
	"strings"

	"github.com/Ti2i1/SteadyNet/internal/core"
	snmp "github.com/gosnmp/gosnmp"
)

const (
	genericOID = ".1.3.6.1.6.3.1.1.5."
	trapOID    = ".1.3.6.1.6.3.1.1.4.1.0"
	ifIndexOID = ".1.3.6.1.2.1.2.2.1.1."
)

// Only persist the notification identifier and an optional ifIndex. Never
// render a community, sender-supplied varbind string or the raw payload.
func parseTrap(data []byte, community string) (out core.Event, ok bool) {
	defer func() {
		if recover() != nil {
			out, ok = core.Event{}, false
		}
	}()
	if community == "" {
		return out, false
	}
	decoder := snmp.GoSNMP{Version: snmp.Version2c}
	p, err := decoder.SnmpDecodePacket(data)
	if err != nil || p == nil || subtle.ConstantTimeCompare([]byte(p.Community), []byte(community)) != 1 {
		return out, false
	}
	var oid, version string
	switch {
	case p.Version == snmp.Version1 && p.PDUType == snmp.Trap:
		version = "SNMP v1"
		if p.GenericTrap >= 0 && p.GenericTrap < 6 {
			oid = fmt.Sprint(genericOID, p.GenericTrap+1)
		} else if p.GenericTrap == 6 && p.Enterprise != "" && p.SpecificTrap >= 0 {
			oid = fmt.Sprintf("%s.0.%d", p.Enterprise, p.SpecificTrap)
		}
	case p.Version == snmp.Version2c && p.PDUType == snmp.SNMPv2Trap:
		version = "SNMP v2c"
		for _, v := range p.Variables {
			if v.Name == trapOID && v.Type == snmp.ObjectIdentifier {
				oid, _ = v.Value.(string)
				break
			}
		}
	default:
		return out, false
	}
	if oid == "" || len(oid) > 400 {
		return out, false
	}
	name, severity := "Gerätemeldung", 5
	switch oid {
	case genericOID + "1":
		name, severity = "Kaltstart", 4
	case genericOID + "2":
		name = "Warmstart"
	case genericOID + "3":
		name, severity = "Verbindung getrennt", 3
	case genericOID + "4":
		name, severity = "Verbindung hergestellt", 6
	case genericOID + "5":
		name, severity = "Anmeldung fehlgeschlagen", 4
	case genericOID + "6":
		name, severity = "EGP-Nachbar verloren", 3
	}
	for _, v := range p.Variables {
		if strings.HasPrefix(v.Name, ifIndexOID) && v.Type == snmp.Integer {
			index := snmp.ToBigInt(v.Value)
			if index.Sign() > 0 && index.BitLen() <= 31 {
				name += " · ifIndex " + index.String()
			}
			break
		}
	}
	return core.Event{Kind: "trap", Topic: version, Severity: severity, Message: name + " · " + oid}, true
}

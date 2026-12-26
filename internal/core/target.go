package core

import (
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// Target is safe to persist. Secrets are a separate, write-only input.
type Target struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Site     string `json:"site"`
	Host     string `json:"host"`
	Protocol string `json:"protocol"`
	Port     uint16 `json:"port"`
	Path     string `json:"path,omitempty"`
	Interval int    `json:"interval"`
	Version  string `json:"version,omitempty"`
	User     string `json:"user,omitempty"`
	Profile  string `json:"profile,omitempty"`
	Parent   string `json:"parent,omitempty"`
}
type Secret struct {
	Community string `json:"community"`
	Auth      string `json:"auth"`
	Privacy   string `json:"privacy"`
}
type Enrollment struct {
	Target Target `json:"target"`
	Secret Secret `json:"secret"`
}

var label = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
var profile = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,39}$`)

func HostOK(host string) bool {
	if len(host) > 253 || host == "" {
		return false
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Zone() == "" && !addr.Unmap().IsMulticast() && !addr.Unmap().IsUnspecified() && addr.Unmap() != netip.AddrFrom4([4]byte{255, 255, 255, 255})
	}
	if strings.Trim(host, ".0123456789") == "" {
		return false
	}
	for _, part := range strings.Split(strings.TrimSuffix(host, "."), ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	return true
}
func (t *Target) Validate() error {
	t.Name = strings.TrimSpace(t.Name)
	t.Site = strings.TrimSpace(t.Site)
	t.Host = strings.TrimSpace(t.Host)
	if len(t.Name) > 90 || t.Name == "" || len(t.Site) > 90 || strings.IndexFunc(t.Name+t.Site+t.User, unicode.IsControl) != -1 {
		return errors.New("Name oder Standort ungültig")
	}
	if t.Site == "" {
		t.Site = "Standard"
	}
	if !HostOK(t.Host) {
		return errors.New("einzelne IP-Adresse oder DNS-Name erforderlich")
	}
	if t.Interval < 5 || t.Interval > 3600 {
		return errors.New("Intervall muss zwischen 5 und 3600 Sekunden liegen")
	}
	switch t.Protocol {
	case "icmp":
		if t.Port != 0 {
			return errors.New("ICMP hat keinen Port")
		}
	case "tcp":
		if t.Port == 0 {
			return errors.New("TCP-Port fehlt")
		}
	case "http", "https":
		if t.Port == 0 {
			t.Port = 80
			if t.Protocol == "https" {
				t.Port = 443
			}
		}
		if t.Path == "" {
			t.Path = "/"
		}
		u, err := url.ParseRequestURI(t.Path)
		if err != nil || u.Host != "" || u.IsAbs() || !strings.HasPrefix(t.Path, "/") || strings.HasPrefix(t.Path, "//") || strings.ContainsAny(t.Path, "?#\\") || len(t.Path) > 512 {
			return errors.New("HTTP-Pfad ohne Host, Abfrage oder Fragment erforderlich")
		}
	case "snmp":
		if t.Port == 0 {
			t.Port = 161
		}
		if t.Version != "1" && t.Version != "2c" && t.Version != "3" {
			return errors.New("SNMP-Version fehlt")
		}
		if t.Version == "3" && (len(t.User) == 0 || len(t.User) > 32) {
			return errors.New("SNMPv3-Benutzer fehlt oder zu lang")
		}
		if t.Version != "3" && t.User != "" {
			return errors.New("Benutzer nur bei SNMPv3")
		}
		if t.Profile != "" && !profile.MatchString(t.Profile) {
			return errors.New("Profilname muss mit A–Z beginnen und darf nur A–Z, 0–9 und _ enthalten")
		}
	default:
		return errors.New("Prüfprotokoll ungültig")
	}
	if t.Protocol != "snmp" && (t.User != "" || t.Profile != "" || t.Version != "") {
		return errors.New("unerwartete SNMP-Parameter")
	}
	if t.Protocol != "http" && t.Protocol != "https" && t.Path != "" {
		return errors.New("Pfad nur für HTTP(S) erlaubt")
	}
	return nil
}
func (s Secret) Validate(t Target) error {
	if t.Protocol != "snmp" {
		if s != (Secret{}) {
			return errors.New("unerwartete Zugangsdaten")
		}
		return nil
	}
	if t.Version == "3" {
		if len(s.Auth) < 8 || len(s.Privacy) < 8 || len(s.Auth) > 256 || len(s.Privacy) > 256 || s.Community != "" {
			return errors.New("Auth- und Privacy-Passwort müssen jeweils 8 bis 256 Byte umfassen")
		}
	} else if len(s.Community) == 0 || len(s.Community) > 255 || s.Auth != "" || s.Privacy != "" {
		return errors.New("SNMP-Community fehlt oder ist zu lang")
	}
	return nil
}

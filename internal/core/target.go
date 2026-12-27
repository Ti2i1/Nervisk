package core

import (
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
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
	// A JSON round trip must preserve the exact target and path.
	for _, value := range []string{t.ID, t.Name, t.Host, t.Site, t.Protocol, t.Path, t.Version, t.User, t.Profile, t.Parent} {
		if !utf8.ValidString(value) {
			return errors.New("target fields must be valid UTF-8")
		}
	}
	t.Name = strings.TrimSpace(t.Name)
	t.Site = strings.TrimSpace(t.Site)
	t.Host = strings.TrimSpace(t.Host)
	if len(t.Name) > 90 || t.Name == "" || len(t.Site) > 90 || strings.IndexFunc(t.Name+t.Site+t.User, unicode.IsControl) != -1 {
		return errors.New("invalid name or site")
	}
	if t.Site == "" {
		t.Site = "Default"
	}
	if !HostOK(t.Host) {
		return errors.New("enter one IP address or DNS name")
	}
	if t.Interval < 5 || t.Interval > 3600 {
		return errors.New("poll interval must be between 5 and 3600 seconds")
	}
	switch t.Protocol {
	case "icmp":
		if t.Port != 0 {
			return errors.New("ICMP does not use a port")
		}
	case "tcp":
		if t.Port == 0 {
			return errors.New("enter a TCP port")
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
			return errors.New("enter an HTTP path without a host, query or fragment")
		}
	case "snmp":
		if t.Port == 0 {
			t.Port = 161
		}
		if t.Version != "1" && t.Version != "2c" && t.Version != "3" {
			return errors.New("select an SNMP version")
		}
		if t.Version == "3" && (len(t.User) == 0 || len(t.User) > 32) {
			return errors.New("enter an SNMPv3 username of up to 32 bytes")
		}
		if t.Version != "3" && t.User != "" {
			return errors.New("only SNMPv3 accepts a username")
		}
		if t.Profile != "" && !profile.MatchString(t.Profile) {
			return errors.New("profile names must start with A–Z and contain only A–Z, 0–9 and _")
		}
	default:
		return errors.New("unsupported check protocol")
	}
	if t.Protocol != "snmp" && (t.User != "" || t.Profile != "" || t.Version != "") {
		return errors.New("unexpected SNMP parameters")
	}
	if t.Protocol != "http" && t.Protocol != "https" && t.Path != "" {
		return errors.New("only HTTP and HTTPS accept a path")
	}
	return nil
}
func (s Secret) Validate(t Target) error {
	if t.Protocol != "snmp" {
		if s != (Secret{}) {
			return errors.New("unexpected credentials")
		}
		return nil
	}
	if t.Version == "3" {
		if len(s.Auth) < 8 || len(s.Privacy) < 8 || len(s.Auth) > 256 || len(s.Privacy) > 256 || s.Community != "" {
			return errors.New("authentication and privacy passwords must each be 8 to 256 bytes long")
		}
	} else if len(s.Community) == 0 || len(s.Community) > 255 || s.Auth != "" || s.Privacy != "" {
		return errors.New("enter an SNMP community of up to 255 bytes")
	}
	return nil
}

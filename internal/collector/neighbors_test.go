package collector

import (
	"testing"
)

func TestLLDPManagementAddress(t *testing.T) {
	for suffix, want := range map[string]string{
		".42.2.110.1.4.192.0.2.4":                            "192.0.2.4",
		".42.2.110.2.16.32.1.13.184.0.0.0.0.0.0.0.0.0.0.0.1": "2001:db8::1",
		".42.2.110.1.4.192.0.256.4":                          "",
		".42.2.110.1.4.127.0.0.1":                            "",
		".42.2.110.1.4.0.0.0.0":                              "",
		".42.2.110.2.4.192.0.2.1":                            "",
		".42.2.110.1.4.192.0.2":                              "",
	} {
		id, got := lldpAddress(lldpManagement + suffix)
		if got != want || want != "" && id != "42.2.110" {
			t.Errorf("%s -> %s %s", suffix, id, got)
		}
	}
}

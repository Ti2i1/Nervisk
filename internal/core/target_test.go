package core

import (
	"strings"
	"testing"
)

func TestTarget(t *testing.T) {
	for _, h := range []string{"127.0.0.1", "::1", "router.net", "2001:db8::40", "core-sw", "router.example."} {
		if !HostOK(h) {
			t.Fatal(h)
		}
	}
	for _, h := range []string{"", "10.0.0.0/8", "localhost:80", "::", "224.0.0.4", "0.0.0.0", "255.255.255.255", "999.345.32.11", "w@x", "https://example.test", "-start", "a..b", "::ffff:0.0.0.0"} {
		if HostOK(h) {
			t.Fatal(h)
		}
	}
	for _, path := range []string{"//host", "https://host", "/?password=abc", "/a#x", "/\\bad", strings.Repeat("/", 600)} {
		target := Target{Host: "localhost", Name: "App", Protocol: "https", Interval: 30, Path: path}
		if target.Validate() == nil {
			t.Fatal(path)
		}
	}
	target := Target{Host: "localhost", Name: "App", Protocol: "https", Interval: 30}
	if target.Validate() != nil || target.Port != 443 || target.Path != "/" {
		t.Fatal(target)
	}
}

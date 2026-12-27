package core

import (
	"encoding/json"
	"testing"
)

// Accepted configurations must survive a save and reload without changing
// their meaning. No network operation or credential lookup occurs here.
func FuzzTargetRoundTrip(f *testing.F) {
	f.Add("localhost", "http", "/health", 80, 5)
	f.Add("::1", "tcp", "", 443, 60)
	f.Add("invalid host", "icmp", "", 0, -1)
	f.Fuzz(func(t *testing.T, host, protocol, path string, port, interval int) {
		if len(host)+len(protocol)+len(path) > 2048 || port < 0 || port > 65535 {
			return
		}
		target := Target{ID: "test", Name: "Lab", Host: host, Protocol: protocol, Path: path, Port: uint16(port), Interval: interval}
		if target.Validate() != nil {
			return
		}
		data, err := json.Marshal(target)
		if err != nil {
			t.Fatal(err)
		}
		var loaded Target
		if json.Unmarshal(data, &loaded) != nil || loaded.Validate() != nil || loaded != target {
			t.Fatal("target changed on reload")
		}
	})
}

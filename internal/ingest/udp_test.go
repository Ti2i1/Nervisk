package ingest

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestConfiguration(t *testing.T) {
	for _, input := range [][2]string{{"0.0.0.0:123", "127.0.0.1"}, {"[::]:123", "::1"}, {"127.0.0.1:0", ""}, {"127.0.0.1:0", "10.0.0.0/8"}, {"127.0.0.1:0", "224.0.0.1"}, {"localhost:125", "::1"}} {
		if x, err := Listen(input[0], input[1]); err == nil {
			x.Close()
			t.Fatalf("invalid configuration %v", input)
		}
	}
}
func TestLoopback(t *testing.T) {
	for _, tc := range []struct {
		source  string
		payload string
		accept  bool
	}{{"127.0.0.1", "ok", true}, {"192.0.2.1", "ok", false}, {"127.0.0.1", "too long", false}} {
		l, err := Listen("127.0.0.1:0", tc.source)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		result := make(chan bool, 1)
		end := make(chan error, 1)
		go func() {
			end <- l.Serve(ctx, 4, 50, func(_ netip.AddrPort, b []byte, _ time.Time) { result <- string(b) == "ok" }, func() { result <- false })
		}()
		c, err := net.Dial("udp4", l.Address())
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		_, err = c.Write([]byte(tc.payload))
		c.Close()
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		select {
		case ok := <-result:
			if ok != tc.accept {
				t.Errorf("input %v: got %v", tc, ok)
			}
		case <-ctx.Done():
			t.Error("receiver timeout")
		}
		cancel()
		if err := <-end; err != nil {
			t.Fatal(err)
		}
	}
}

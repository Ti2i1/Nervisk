package application

import (
	"flag"
	"testing"
	"time"
)

func TestResourceFlags(t *testing.T) {
	for _, name := range []string{"small", "standard", "large"} {
		c, err := Profile(name)
		if err != nil || c.Poll.Validate() != nil || c.Storage.Validate() != nil {
			t.Fatal(name, err)
		}
	}
	fs := flag.NewFlagSet("profile", flag.ContinueOnError)
	resolve := ResourceFlags(fs)
	if err := fs.Parse([]string{"-workers", "6", "-profile", "small", "-raw-days=3", "-max-backoff=30s", "-event-days", "9"}); err != nil {
		t.Fatal(err)
	}
	c, err := resolve()
	if err != nil || c.Poll.Workers != 6 || c.Storage.CacheMiB != 4 || c.Poll.MaxBackoff != 30*time.Second || c.Storage.EventDays != 9 || c.Storage.RawDays != 3 {
		t.Fatal(c, err)
	}
	for _, arg := range []string{"-profile=invalid", "-workers=0", "-workers=40", "-max-targets=5000", "-archive-days=2", "-cache-mib=1024", "-reserve-mib=-1", "-poll-timeout=0", "-flow-hours=4000"} {
		fs = flag.NewFlagSet("profile", flag.ContinueOnError)
		resolve = ResourceFlags(fs)
		if err = fs.Parse([]string{arg}); err != nil {
			t.Fatal(err)
		}
		if _, err = resolve(); err == nil {
			t.Errorf("%s unexpectedly accepted", arg)
		}
	}
}

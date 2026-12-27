package control

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// Launch accepts the service flags supported by the historical desktop.
// Values are passed as separate arguments to the adjacent, trusted binary.
// The desktop never imports the storage engine or the device collectors.
type Launch struct {
	Dir        string
	AttachOnly bool
	Import     string
	Args       []string
}

func ParseLaunch(args []string) (Launch, error) {
	var l Launch
	fs := flag.NewFlagSet("desktop", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&l.Dir, "data", "", "")
	fs.StringVar(&l.Import, "import", "", "")
	fs.BoolVar(&l.AttachOnly, "attach-only", false, "")
	for _, name := range []string{"port", "profile", "workers", "max-targets", "cache-mib", "reserve-mib", "raw-days", "archive-days", "sensor-days", "event-days", "health-days", "alarm-days", "flow-hours", "poll-timeout", "max-backoff", "flows", "exporters", "syslog", "traps", "event-sources", "api", "api-devices", "api-cert", "api-key-file"} {
		fs.String(name, "", "")
	}
	fs.Bool("no-web", false, "")
	fs.Bool("rotate-session", false, "")
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return Launch{}, errors.New("invalid desktop arguments")
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "data", "attach-only", "import":
		default:
			l.Args = append(l.Args, "-"+f.Name+"="+f.Value.String())
		}
	})
	if l.AttachOnly && (len(l.Args) > 0 || l.Import != "") {
		return Launch{}, errors.New("attach-only does not change the service configuration")
	}
	dir, err := DataDir(l.Dir)
	l.Dir = dir
	return l, err
}

func (l Launch) command() (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	name := "steadynetd"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(filepath.Dir(exe), name)
	args := []string{"-data", l.Dir, "-port", "0"}
	args = append(args, l.Args...)
	if l.Import != "" {
		args = append(args, "-import", l.Import)
	}
	cmd := exec.Command(path, args...)
	detach(cmd)
	return cmd, nil
}

func (l Launch) RunImport() error {
	if l.Import == "" {
		return errors.New("missing import file")
	}
	cmd, err := l.command()
	if err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

// Ensure connects first. The database ownership lock in the service is the
// final arbiter when two clients start at once. Disconnecting either client
// must leave the elected owner running.
func (l Launch) Ensure(ctx context.Context, c *Client) error {
	if c.Dir != l.Dir || l.Import != "" {
		return errors.New("invalid service launch")
	}
	check := func() error {
		probe, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_, err := c.Do(probe, "GET", "health", nil)
		return err
	}
	err := check()
	if err == nil {
		if len(l.Args) > 0 {
			return errors.New("service already running, restart it before changing service flags")
		}
		return nil
	}
	if l.AttachOnly || !errors.Is(err, ErrUnavailable) || ctx.Err() != nil {
		return err
	}
	cmd, err := l.command()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("cannot start the adjacent steadynetd executable: %w", err)
	}
	if err = cmd.Process.Release(); err != nil {
		return err
	}
	timeout, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	delay := 50 * time.Millisecond
	for {
		select {
		case <-timeout.Done():
			return errors.New("service did not become ready, run steadynetd in a terminal to see the startup error")
		case <-time.After(delay):
			err = check()
			if err == nil || errors.Is(err, ErrPrivate) {
				return err
			}
			delay = min(delay*2, 500*time.Millisecond)
		}
	}
}

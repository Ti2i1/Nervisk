// Command steadyctl operates the local service belonging to one data directory.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/control"
	"github.com/Ti2i1/SteadyNet/internal/storage"
	"github.com/pkg/browser"
)

const usage = `Usage: steadyctl [-data DIRECTORY] COMMAND
  start              Start the adjacent service or attach to a running one
  status             Print service health, storage and scheduler counters
  devices            Print the live inventory snapshot as JSON
  open [--operator]  Open the browser console (read-only by default)
  backup             Save a verified database snapshot in the backups folder
  restore FILE       Restore to a new, explicit -data directory, staying offline
  stop               Request a graceful shutdown of the local service`

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var launchURL = regexp.MustCompile(`^http://127\.0\.0\.1:[0-9]{1,5}/#ticket=[A-Za-z0-9]{26,128}$`)

func run(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("steadyctl", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	data := fs.String("data", "", "existing service directory, or new directory for restore")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		_, err = fmt.Fprintln(out, usage)
		return err
	} else if err != nil || fs.NArg() == 0 {
		return errors.New(usage)
	}
	dir, err := control.DataDir(*data)
	if err != nil {
		return err
	}
	client := &control.Client{Dir: dir}
	defer client.Close()
	cmd := fs.Arg(0)
	if fs.NArg() != 1 && !(fs.NArg() == 2 && (cmd == "open" && fs.Arg(1) == "--operator" || cmd == "restore")) {
		return errors.New(usage)
	}
	call := func(route string, body string) (json.RawMessage, error) {
		method := "GET"
		if body != "" {
			method = "POST"
		}
		return client.Do(ctx, method, route, []byte(body))
	}
	var result json.RawMessage
	switch cmd {
	case "start":
		if err = (control.Launch{Dir: dir}).Ensure(ctx, client); err != nil {
			return err
		}
		fallthrough
	case "status":
		result, err = call("health", "")
	case "devices":
		result, err = call("state?mode=live", "")
	case "backup":
		result, err = call("backup", "{}")
	case "restore":
		if *data == "" || fs.NArg() != 2 || fs.Arg(1) == "" {
			return errors.New("restore needs an explicit new -data directory and a backup file")
		}
		deadline, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		if err = storage.Restore(deadline, fs.Arg(1), dir); err != nil {
			return err
		}
		result, err = json.Marshal(dir)
	case "open":
		session, err := control.Load(dir)
		if err != nil {
			return err
		}
		if session.Web == "" {
			return errors.New("browser console disabled")
		}
		link, err := call("ticket", fmt.Sprintf(`{"readOnly":%t}`, fs.NArg() == 1))
		if err != nil {
			return err
		}
		var url string
		if json.Unmarshal(link, &url) != nil || !launchURL.MatchString(url) {
			return errors.New("invalid launch link")
		}
		browser.Stdout, browser.Stderr = io.Discard, io.Discard
		if browser.OpenURL(url) != nil {
			return errors.New("could not open the local console in the default browser")
		}
		return nil
	case "stop":
		result, err = call("stop", `{"confirm":true}`)
	default:
		return errors.New(usage)
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}

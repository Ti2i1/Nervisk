package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Ti2i1/SteadyNet/internal/application"
	"github.com/Ti2i1/SteadyNet/internal/control"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() (result error) {
	noWeb := flag.Bool("no-web", false, "disable the browser console")
	rotate := flag.Bool("rotate-session", false, "discard any previous web session")
	generateKey := flag.Bool("generate-key", false, "print a new device API key and exit without starting any listeners")
	port := flag.Int("port", 9731, "HTTP port on 127.0.0.1 (0 = automatic)")
	data := flag.String("data", "", "data directory")
	importFile := flag.String("import", "", "enroll one target from JSON and exit")
	resources := application.ResourceFlags(flag.CommandLine)
	receivers := application.ReceiverFlags(flag.CommandLine)
	integrations := application.IntegrationFlags(flag.CommandLine)
	flag.Parse()
	if flag.NArg() != 0 || *port < 0 || *port > 65535 {
		return errors.New("invalid arguments or HTTP port")
	}
	if *generateKey {
		var key [32]byte
		if _, err := rand.Read(key[:]); err != nil {
			return err
		}
		fmt.Println(base64.RawURLEncoding.EncodeToString(key[:]))
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	opts, err := resources()
	if err != nil {
		return err
	}
	dir, err := control.DataDir(*data)
	if err != nil {
		return err
	}
	app, err := application.OpenWithOptions(context.Background(), dir, opts)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, app.Close()) }()
	if *importFile != "" {
		if err := app.Import(*importFile); err != nil {
			return err
		}
		return nil
	}
	if err := app.StartReceivers(receivers); err != nil {
		return err
	}
	if err := app.StartIntegrations(integrations); err != nil {
		return err
	}
	return serve(ctx, stop, app, dir, *port, *noWeb, *rotate, opts)
}

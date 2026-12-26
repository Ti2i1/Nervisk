package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"github.com/Ti2i1/SteadyNet/frontend"
	"github.com/Ti2i1/SteadyNet/internal/application"
	"github.com/Ti2i1/SteadyNet/internal/httpui"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	port := flag.Int("port", 9731, "HTTP port on 127.0.0.1 (0 = automatic)")
	data := flag.String("data", "", "data directory")
	importFile := flag.String("import", "", "enroll one target from JSON and exit")
	receivers := application.ReceiverFlags(flag.CommandLine)
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	app, err := application.Open(ctx, *data)
	if err != nil {
		return err
	}
	defer app.Close()
	if *importFile != "" {
		if err := app.Import(*importFile); err != nil {
			return err
		}
		return nil
	}
	if err := app.StartReceivers(receivers); err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return err
	}
	defer listener.Close()
	token := rand.Text()
	host := listener.Addr().String()
	srv := &http.Server{Handler: httpui.New(app.Engine, app.Registry, frontend.Assets(), host, token), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	fmt.Printf("SteadyNet · http://%s/#token=%s\n", host, token)
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

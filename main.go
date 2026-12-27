//go:build desktop

package main

import (
	"context"
	_ "embed"
	"errors"
	"log"
	"os"

	"github.com/Ti2i1/SteadyNet/frontend"
	"github.com/Ti2i1/SteadyNet/internal/control"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed packaging/icon.png
var icon []byte

// Bridge keeps the service credential and the OS file dialog outside the
// bundled webview. A closed window never shuts down the monitoring owner.
type Bridge struct {
	ctx    context.Context
	client *control.Client
}

func (b *Bridge) Request(method, route, body string) (string, error) {
	return b.client.Console(b.ctx, method, route, body)
}

func (b *Bridge) SaveCSV(content string) (bool, error) {
	path, err := wr.SaveFileDialog(b.ctx, wr.SaveDialogOptions{Title: "Export readings", DefaultFilename: "Nervisk.csv", Filters: []wr.FileFilter{{DisplayName: "CSV", Pattern: "*.csv"}}})
	if err != nil || path == "" {
		return false, err
	}
	return true, os.WriteFile(path, []byte(content), 0600)
}

func main() {
	launch, err := control.ParseLaunch(os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	if launch.Import != "" {
		if err = launch.RunImport(); err != nil {
			log.Fatal(err)
		}
		return
	}
	client := &control.Client{Dir: launch.Dir}
	defer client.Close()
	if err = launch.Ensure(context.Background(), client); err != nil {
		// Attach-only clients can wait in the UI for the service to appear.
		if !launch.AttachOnly || !errors.Is(err, control.ErrUnavailable) {
			log.Fatal(err)
		}
	}
	if err = wails.Run(desktopOptions(client)); err != nil {
		log.Print(err)
	}
}

func desktopOptions(client *control.Client) *options.App {
	b := &Bridge{client: client}
	return &options.App{
		Title: "Nervisk · Network Monitor", Width: 1480, Height: 940, MinWidth: 960, MinHeight: 660,
		BackgroundColour: options.NewRGB(12, 17, 27),
		Linux:            &linux.Options{Icon: icon, ProgramName: "SteadyNet", WebviewGpuPolicy: linux.WebviewGpuPolicyNever},
		AssetServer:      &assetserver.Options{Assets: frontend.Assets()},
		Bind:             []any{b}, OnStartup: func(ctx context.Context) { b.ctx = ctx },
	}
}

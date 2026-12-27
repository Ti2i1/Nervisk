//go:build desktop

package main

import (
	"context"
	_ "embed"
	"flag"
	"github.com/Ti2i1/SteadyNet/frontend"
	"github.com/Ti2i1/SteadyNet/internal/application"
	"github.com/Ti2i1/SteadyNet/internal/core"
	"github.com/Ti2i1/SteadyNet/internal/flows"
	"github.com/Ti2i1/SteadyNet/internal/integration"
	"github.com/Ti2i1/SteadyNet/internal/monitor"
	"github.com/Ti2i1/SteadyNet/internal/storage"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"log"
	"os"
)

//go:embed packaging/icon.png
var icon []byte

// Bridge exposes only the intended operations to the bundled webview.
type Bridge struct {
	ctx          context.Context
	engine       *monitor.Engine
	registry     *monitor.Registry
	integrations *integration.Hub
}

func (b *Bridge) Integrations(mode string) (integration.Info, error) {
	return b.integrations.Info(mode)
}
func (b *Bridge) Analyze(preview string) (string, error) {
	return b.integrations.Analyze(b.ctx, preview)
}
func (b *Bridge) ConfigureWatch(mode string, config core.WatchConfig) error {
	return b.engine.ConfigureWatch(mode, config)
}

func (b *Bridge) CheckNow(mode string) error {
	return b.engine.CheckNow(mode)
}

func (b *Bridge) Trend(mode, device, metric string, hours int) (core.Trend, error) {
	return b.engine.Trend(b.ctx, mode, device, metric, hours)
}
func (b *Bridge) Journal(mode, kind string, severity int, search string) (core.Journal, error) {
	return b.engine.Journal(b.ctx, mode, kind, severity, search)
}
func (b *Bridge) Flows(mode string, minutes int, exporter string) (flows.Report, error) {
	return b.engine.Flows(mode, minutes, exporter)
}
func (b *Bridge) Report(mode string, hours int) (core.Report, error) {
	return b.engine.Report(b.ctx, mode, hours)
}
func (b *Bridge) SetWindow(mode string, window core.Maintenance) error {
	return b.engine.SetWindow(mode, window)
}
func (b *Bridge) AddTarget(in core.Enrollment) (string, error) { return b.registry.Add(in) }
func (b *Bridge) RemoveTarget(id string) error                 { return b.registry.Remove(id) }
func (b *Bridge) State(mode string) (core.State, error)        { return b.engine.State(mode) }
func (b *Bridge) History(mode, port string, start, end int64, buckets int) (monitor.Series, error) {
	return b.engine.History(b.ctx, mode, port, start, end, buckets)
}
func (b *Bridge) Ack(mode string, id int64) error { return b.engine.Ack(mode, id) }
func (b *Bridge) SetLimit(mode, port string, value int) error {
	return b.engine.SetLimit(mode, port, value)
}
func (b *Bridge) Audit(mode string) ([]storage.AuditEntry, error) { return b.engine.Audit(mode) }
func (b *Bridge) SaveCSV(content string) (bool, error) {
	path, err := wr.SaveFileDialog(b.ctx, wr.SaveDialogOptions{Title: "Export readings", DefaultFilename: "SteadyNet.csv", Filters: []wr.FileFilter{{DisplayName: "CSV", Pattern: "*.csv"}}})
	if err != nil || path == "" {
		return false, err
	}
	return true, os.WriteFile(path, []byte(content), 0600)
}
func main() {
	data := flag.String("data", "", "data directory")
	importFile := flag.String("import", "", "enroll one target from JSON and exit")
	receivers := application.ReceiverFlags(flag.CommandLine)
	integrations := application.IntegrationFlags(flag.CommandLine)
	flag.Parse()
	app, err := application.Open(context.Background(), *data)
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()
	if *importFile != "" {
		if err := app.Import(*importFile); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := app.StartReceivers(receivers); err != nil {
		log.Print(err)
		return
	}
	if err := app.StartIntegrations(integrations); err != nil {
		log.Print(err)
		return
	}
	b := &Bridge{engine: app.Engine, registry: app.Registry, integrations: app.Integrations}
	err = wails.Run(&options.App{
		Title: "SteadyNet", Width: 1480, Height: 940, MinWidth: 960, MinHeight: 660,
		BackgroundColour: options.NewRGB(12, 17, 27),
		Linux:            &linux.Options{Icon: icon, ProgramName: "SteadyNet", WebviewGpuPolicy: linux.WebviewGpuPolicyNever},
		AssetServer:      &assetserver.Options{Assets: frontend.Assets()},
		Bind:             []any{b}, OnStartup: func(ctx context.Context) { b.ctx = ctx },
	})
	if err != nil {
		log.Print(err)
	}
}

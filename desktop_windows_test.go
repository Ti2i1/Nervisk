//go:build desktop && production && e2e && windows

package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ti2i1/SteadyNet/internal/control"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	win32 "golang.org/x/sys/windows"
)

// TestDesktopService uses an isolated WebView2 profile, the built embedded
// console and a real private daemon with the HTTP console disabled.
func TestDesktopService(t *testing.T) {
	// The Go test runner starts each test on a worker goroutine. Unlike the
	// production main goroutine, this thread has no WebView2 COM apartment.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := win32.CoInitializeEx(0, win32.COINIT_APARTMENTTHREADED); err != nil {
		t.Fatal(err)
	}
	defer win32.CoUninitialize()
	dir := t.TempDir()
	client := &control.Client{Dir: dir}
	defer client.Close()
	cmd := exec.CommandContext(t.Context(), filepath.Join("bin", "steadynetd.exe"), "-data", dir, "-no-web", "-profile", "small")
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "STEADYNET_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := client.Do(shutdown, "POST", "stop", []byte(`{"confirm":true}`)); err != nil {
			_ = cmd.Process.Kill()
			t.Error(err)
		}
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	}()
	for until := time.Now().Add(15 * time.Second); ; {
		if _, err := client.Do(t.Context(), "GET", "health", nil); err == nil {
			break
		}
		if time.Now().After(until) {
			t.Fatal("service not available")
		}
		time.Sleep(100 * time.Millisecond)
	}
	app := desktopOptions(client)
	app.StartHidden = true
	profile := filepath.Join(dir, "browser")
	app.Windows = &windows.Options{WebviewUserDataPath: profile}
	// The separate WebView2 process can still flush its profile after
	// Wails exits. Retry only inside this test's private directory.
	t.Cleanup(func() {
		deadline := time.Now().Add(10 * time.Second)
		for {
			err := os.RemoveAll(profile)
			if err == nil {
				return
			}
			if time.Now().After(deadline) {
				t.Errorf("WebView2 profile cleanup: %v", err)
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	done := make(chan string, 1)
	var once sync.Once
	app.OnDomReady = func(ctx context.Context) {
		finish := func(result string) {
			once.Do(func() { done <- result; wr.Quit(ctx) })
		}
		wr.EventsOnce(ctx, "test:desktop", func(args ...interface{}) {
			if len(args) == 1 {
				if name, ok := args[0].(string); ok {
					finish(name)
					return
				}
			}
			finish("unexpected test signal")
		})
		go func() {
			select {
			case <-time.After(30 * time.Second):
				finish("webview timeout")
			case <-ctx.Done():
			}
		}()
		wr.WindowExecJS(ctx, `(async()=>{
   let step='initial snapshot'
   const wait=async ready=>{
    for(let i=0;i<80;i++){if(ready())return;await new Promise(r=>setTimeout(r,100))}
    throw Error()
   }
   try{
    await wait(()=>document.querySelector('footer .up')?.textContent.includes('Desktop'))
    step='Nervisk heading'
    if(document.querySelector('header .brand')?.textContent.trim()!=='Nervisk')throw Error()
    step='live selection'
    const source=document.querySelector('select[aria-label="Data source"]')
    source.value='live'
    source.dispatchEvent(new Event('change',{bubbles:true}))
    await wait(()=>document.querySelector('footer .status-source')?.textContent.includes('Live'))
    step='health from service'
    document.querySelector('nav [aria-label="Settings"]').click()
    await wait(()=>document.querySelector('.settings')?.textContent.includes('/ 4 busy'))
    step='native mutation'
    await window.go.main.Bridge.Request('POST','threshold',JSON.stringify({mode:'demo',port:'demo-0:1',value:71}))
    step='deny admin action'
    const denied=await window.go.main.Bridge.Request('POST','stop','{"confirm":true}').then(()=>false,()=>true)
    if(!denied)throw Error()
    step='ok'
   } catch {}
   window.runtime.EventsEmit('test:desktop',step)
  })()`)
	}
	if err := wails.Run(app); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-done:
		if result != "ok" {
			t.Fatalf("native workflow failed at %s", result)
		}
	default:
		t.Fatal("native webview closed without a test result")
	}
	body, err := client.Do(t.Context(), "GET", "audit?mode=demo", nil)
	var changes []struct{ Value int }
	if err != nil || json.Unmarshal(body, &changes) != nil || len(changes) == 0 || changes[0].Value != 71 {
		t.Fatal("service did not survive native window closure", err)
	}
}

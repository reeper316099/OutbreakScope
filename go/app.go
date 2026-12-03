package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/reeper316099/outbreakscope/internal/shell"
)

// version is the app version (set at build time with -ldflags "-X main.version=...").
var version = "0.2.0-dev"

// startedAt is when the process began (used for the start-up metric).
var startedAt = time.Now()

// AppInfo is what the About view shows.
type AppInfo struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Electron string `json:"electron"` // kept for the About view; this app has no Electron
	Chrome   string `json:"chrome"`   // the web view engine
	Platform string `json:"platform"`
	Packaged bool   `json:"isPackaged"`
}

// ExternalResult is the outcome of opening a link.
type ExternalResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// App holds the methods the web page can call. It is the Go counterpart of the Electron preload API: exactly four
// functions (OpenFile, SaveFile, OpenExternal, GetAppInfo) plus Ready, which only reports start-up in test runs.
type App struct {
	ctx     context.Context
	dataDir string
	once    sync.Once
}

// startup remembers the window context (called by Wails).
func (a *App) startup(ctx context.Context) { a.ctx = ctx }

// OpenFile shows the native open dialog and returns the validated text of the chosen file.
func (a *App) OpenFile(req shell.OpenFileRequest) shell.OpenFileResult {
	filter, ok := shell.OpenFilter(shell.FileKind(req.Kind))
	if !ok {
		return shell.OpenFileResult{Reason: "read_error", Message: "Request was not accepted."}
	}
	path, err := chooseOpenPath(a.ctx, filter)
	if err != nil || path == "" {
		return shell.OpenFileResult{Reason: "cancelled", Message: "No file chosen."}
	}
	return shell.ReadOpenedFile(path, filter)
}

// SaveFile validates the request, shows the native save dialog and writes the file.
func (a *App) SaveFile(req shell.SaveFileRequest) shell.SaveFileResult {
	prepared, bad := shell.PrepareSave(req)
	if bad != nil {
		return *bad
	}
	path, err := chooseSavePath(a.ctx, prepared.Filter, prepared.DefaultName)
	if err != nil || path == "" {
		return shell.SaveFail("cancelled", "Save cancelled.")
	}
	return shell.WriteSaved(path, prepared.Bytes)
}

// OpenExternal opens an allowlisted https link in the system browser.
func (a *App) OpenExternal(url string) ExternalResult {
	if len(url) == 0 || len(url) > 2048 || !shell.IsAllowedExternalURL(url) {
		return ExternalResult{Message: "Link is not on the allowlist (https only)."}
	}
	wailsruntime.BrowserOpenURL(a.ctx, url)
	return ExternalResult{OK: true}
}

// GetAppInfo describes the running app.
func (a *App) GetAppInfo() AppInfo {
	return AppInfo{
		Name: "OutbreakScope", Version: version, Electron: "none (Go + Wails)", Chrome: webviewName(), Platform: runtime.GOOS,
		Packaged: os.Getenv("OUTBREAKSCOPE_DEV") != "1",
	}
}

// webviewName names the operating system's web view that renders the page.
func webviewName() string {
	switch runtime.GOOS {
	case "darwin":
		return "WebKit (WKWebView)"
	case "windows":
		return "WebView2"
	default:
		return "WebKitGTK"
	}
}

// Ready is called by the page once it has drawn its first result and finished its self-checks. With OUTBREAKSCOPE_METRICS=1 it
// prints the start-up time and the self-check results on standard output, which the automated smoke test and the benchmark read.
func (a *App) Ready(checks string) {
	a.once.Do(func() {
		defer afterReady(a.ctx) // does nothing in release builds
		if os.Getenv("OUTBREAKSCOPE_METRICS") != "1" {
			return
		}
		fmt.Printf("READY %d\n", time.Since(startedAt).Milliseconds())
		var compact any
		if json.Unmarshal([]byte(checks), &compact) == nil {
			if b, err := json.Marshal(compact); err == nil {
				fmt.Printf("CHECKS %s\n", b)
			}
		}
	})
}

// Log receives diagnostics from the page (script errors and blocked requests) and prints them in test runs only.
func (a *App) Log(message string) {
	if os.Getenv("OUTBREAKSCOPE_METRICS") == "1" && len(message) < 2000 {
		fmt.Printf("LOG %s\n", message)
	}
}

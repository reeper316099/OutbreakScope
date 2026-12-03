// OutbreakScope desktop app (Go + Wails): a window around the operating system's web view, with the secure shell rules in
// internal/shell and the numerical core in internal/sim. No Electron and no Node at run time.
package main

import (
	"context"
	"embed"
	"net/http"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/reeper316099/outbreakscope/internal/shell"
)

//go:embed all:frontend/dist
var assets embed.FS

// appIcon is the window icon on Linux (macOS and Windows take theirs from the packaged app, built from the same file).
//
//go:embed build/appicon.png
var appIcon []byte

// dataDirectory is where the app keeps its few settings (the same folder name the Electron version used).
func dataDirectory() string {
	if d := os.Getenv("OUTBREAKSCOPE_USER_DATA"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "outbreakscope")
	}
	return filepath.Join(base, "outbreakscope")
}

// main starts the window; OUTBREAKSCOPE_HIDDEN=1 keeps the window hidden (never shown, never focused) so automated runs never disturb the user.
func main() {
	hidden := os.Getenv("OUTBREAKSCOPE_HIDDEN") == "1"
	if hidden {
		hideDockIcon()
	}
	dir := dataDirectory()
	state := shell.LoadWindowState(dir)
	app := &App{dataDir: dir}
	var ctx context.Context
	getCtx := func() context.Context { return ctx }

	startState := options.Normal
	if state.Maximized {
		startState = options.Maximised
	}
	err := wails.Run(&options.App{
		Title:            "OutbreakScope",
		StartHidden:      hidden,
		Width:            state.Width,
		Height:           state.Height,
		MinWidth:         1100,
		MinHeight:        720,
		WindowStartState: startState,
		AssetServer: &assetserver.Options{
			Assets:     assets,
			Middleware: func(next http.Handler) http.Handler { return shell.Headers(next) },
		},
		Menu: buildMenu(getCtx),
		Bind: []interface{}{app, &Compute{app: app}},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "com.reeper316099.outbreakscope",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				if ctx != nil {
					runtime.WindowUnminimise(ctx)
					runtime.WindowShow(ctx)
				}
			},
		},
		Linux: &linux.Options{Icon: appIcon, ProgramName: "OutbreakScope"},
		Mac:   &mac.Options{About: &mac.AboutInfo{Title: "OutbreakScope", Message: "An outbreak simulator for teaching.\nNot a forecast."}},
		OnStartup: func(c context.Context) {
			ctx = c
			app.startup(c)
			restorePosition(c, state)
		},
		OnBeforeClose: func(c context.Context) bool {
			saveGeometry(c, dir)
			return false
		},
	})
	if err != nil {
		println("error:", err.Error())
		os.Exit(1)
	}
}

// restorePosition moves the window back to where it was, unless that spot is no longer on a screen.
func restorePosition(ctx context.Context, s shell.WindowState) {
	if s.X == nil || s.Y == nil {
		return
	}
	var sizes [][2]int
	if screens, err := runtime.ScreenGetAll(ctx); err == nil {
		for _, sc := range screens {
			sizes = append(sizes, [2]int{sc.Size.Width, sc.Size.Height})
		}
	}
	if len(sizes) == 0 || shell.OnScreen(s, sizes) {
		runtime.WindowSetPosition(ctx, *s.X, *s.Y)
	}
}

// saveGeometry stores the window size and position (not while maximised, so the normal size is kept).
func saveGeometry(ctx context.Context, dir string) {
	maximised := runtime.WindowIsMaximised(ctx)
	prev := shell.LoadWindowState(dir)
	if maximised {
		prev.Maximized = true
		shell.SaveWindowState(dir, prev)
		return
	}
	w, h := runtime.WindowGetSize(ctx)
	x, y := runtime.WindowGetPosition(ctx)
	shell.SaveWindowState(dir, shell.WindowState{Width: w, Height: h, X: &x, Y: &y})
}

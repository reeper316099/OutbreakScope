// OutbreakScope desktop shell (Go + Wails). Phase 0: an empty window, used to measure the size and start-up cost of the new stack.
package main

import (
	"embed"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

// main starts the window; OUTBREAKSCOPE_HIDDEN=1 keeps it hidden so automated runs never steal focus.
func main() {
	app := &App{}
	err := wails.Run(&options.App{
		Title:       "OutbreakScope",
		Width:       1280,
		Height:      800,
		MinWidth:    1100,
		MinHeight:   720,
		StartHidden: os.Getenv("OUTBREAKSCOPE_HIDDEN") == "1",
		AssetServer: &assetserver.Options{Assets: assets},
		Bind:        []interface{}{app},
	})
	if err != nil {
		println("error:", err.Error())
		os.Exit(1)
	}
}

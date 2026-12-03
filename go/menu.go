package main

import (
	"context"
	goruntime "runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const repoURL = "https://github.com/reeper316099/OutbreakScope"

// menuActions is the fixed list of actions the menu can send to the page (never user text).
var menuActions = map[string]bool{
	"file:open-csv": true, "file:open-scenario": true, "file:save-scenario": true, "file:export-csv": true, "file:export-png": true,
	"view:toggle-dark": true, "view:simulator": true, "view:explainer": true, "view:fit": true, "view:about": true,
}

// buildMenu builds the application menu (File / View / Help, plus the app and edit menus on macOS). Clicks are delivered to the
// page as a "menu" event, which the page turns into the same CustomEvent the Electron version used.
func buildMenu(ctx func() context.Context) *menu.Menu {
	act := func(action string) menu.Callback {
		return func(_ *menu.CallbackData) {
			if menuActions[action] && ctx() != nil {
				runtime.EventsEmit(ctx(), "menu", action)
			}
		}
	}
	link := func(url string) menu.Callback {
		return func(_ *menu.CallbackData) { runtime.BrowserOpenURL(ctx(), url) }
	}
	shift := func(key string) *keys.Accelerator { return keys.Combo(key, keys.CmdOrCtrlKey, keys.ShiftKey) }
	m := menu.NewMenu()
	if goruntime.GOOS == "darwin" {
		m.Append(menu.AppMenu())
	}
	file := m.AddSubmenu("File")
	file.AddText("Open Scenario…", keys.CmdOrCtrl("o"), act("file:open-scenario"))
	file.AddText("Open CSV…", shift("o"), act("file:open-csv"))
	file.AddText("Save Scenario…", keys.CmdOrCtrl("s"), act("file:save-scenario"))
	file.AddSeparator()
	file.AddText("Export CSV…", keys.CmdOrCtrl("e"), act("file:export-csv"))
	file.AddText("Export PNG…", shift("e"), act("file:export-png"))
	if goruntime.GOOS != "darwin" {
		file.AddSeparator()
		file.AddText("Quit", keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) { runtime.Quit(ctx()) })
	}
	if goruntime.GOOS == "darwin" {
		m.Append(menu.EditMenu())
	}
	view := m.AddSubmenu("View")
	view.AddText("Simulator", keys.CmdOrCtrl("1"), act("view:simulator"))
	view.AddText("How this works", keys.CmdOrCtrl("2"), act("view:explainer"))
	view.AddText("Fit to data", keys.CmdOrCtrl("3"), act("view:fit"))
	view.AddText("About", keys.CmdOrCtrl("4"), act("view:about"))
	view.AddSeparator()
	view.AddText("Toggle Dark Mode", keys.CmdOrCtrl("d"), act("view:toggle-dark"))
	help := m.AddSubmenu("Help")
	help.AddText("About OutbreakScope", nil, act("view:about"))
	help.AddText("Data sources", nil, act("view:about"))
	help.AddSeparator()
	help.AddText("GitHub repository", nil, link(repoURL))
	help.AddText("Report an issue", nil, link(repoURL+"/issues"))
	return m
}

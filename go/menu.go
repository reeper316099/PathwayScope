package main

import (
	"os"
	"runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/reeper316099/PathwayScope/go/internal/allowlist"
	"github.com/reeper316099/PathwayScope/go/internal/desktop"
	"github.com/reeper316099/PathwayScope/go/internal/diskcache"
)

// buildMenu creates the native menu: the same items and shortcuts as the Electron version. Items that concern the page send a
// "menu:action" event to it; the others run here.
func buildMenu(sh *shell, userData string, cache *diskcache.DiskCache) *menu.Menu {
	send := func(action string, payload any) {
		wr.EventsEmit(sh.ctx, "menu:action", map[string]any{"action": action, "payload": payload})
	}
	item := func(m *menu.Menu, label string, accel *keys.Accelerator, action string) {
		m.AddText(label, accel, func(*menu.CallbackData) { send(action, nil) })
	}
	root := menu.NewMenu()
	if runtime.GOOS == "darwin" {
		root.Append(menu.AppMenu())
	}

	file := root.AddSubmenu("File")
	file.AddText("Open Session…", keys.CmdOrCtrl("o"), func(*menu.CallbackData) { openSession(sh, send) })
	item(file, "Save Session…", keys.CmdOrCtrl("s"), "saveSession")
	item(file, "Export CSV…", keys.CmdOrCtrl("e"), "exportCsv")
	file.AddSeparator()
	item(file, "Manage Stored Data…", nil, "manageData")
	file.AddText("Show Data Folder", nil, func(*menu.CallbackData) { _ = desktop.RevealInFolder(userData) })
	file.AddText("Clear Cache", nil, func(*menu.CallbackData) { send("cacheCleared", map[string]any{"removed": cache.Clear()}) })
	if runtime.GOOS != "darwin" {
		file.AddSeparator()
		file.AddText("Quit", keys.CmdOrCtrl("q"), func(*menu.CallbackData) { wr.Quit(sh.ctx) })
	}

	if runtime.GOOS == "darwin" {
		root.Append(menu.EditMenu())
	}

	goMenu := root.AddSubmenu("Go")
	item(goMenu, "Home", keys.Combo("h", keys.CmdOrCtrlKey, keys.ShiftKey), "mode:home")
	item(goMenu, "Focus Search", keys.CmdOrCtrl("k"), "focusSearch")
	item(goMenu, "Gene Explorer", keys.CmdOrCtrl("1"), "mode:explorer")
	item(goMenu, "Enrichment Analysis", keys.CmdOrCtrl("2"), "mode:enrichment")
	item(goMenu, "Pathway Browser", keys.CmdOrCtrl("3"), "mode:browser")
	item(goMenu, "Settings", keys.CmdOrCtrl("4"), "mode:settings")

	view := root.AddSubmenu("View")
	view.AddText("Reload", keys.CmdOrCtrl("r"), func(*menu.CallbackData) { wr.WindowReload(sh.ctx) })
	item(view, "Toggle Dark Mode", keys.CmdOrCtrl("d"), "toggleTheme")
	view.AddSeparator()
	fullscreen := false
	view.AddText("Toggle Full Screen", keys.Combo("f", keys.CmdOrCtrlKey, keys.ControlKey), func(*menu.CallbackData) {
		fullscreen = !fullscreen
		if fullscreen {
			wr.WindowFullscreen(sh.ctx)
		} else {
			wr.WindowUnfullscreen(sh.ctx)
		}
	})

	if runtime.GOOS == "darwin" {
		root.Append(menu.WindowMenu())
	}

	help := root.AddSubmenu("Help")
	item(help, "About PathwayScope", nil, "about")
	item(help, "Data Sources", nil, "dataSources")
	help.AddSeparator()
	help.AddText("GitHub Repository", nil, func(*menu.CallbackData) { _ = sh.OpenURL("https://github.com/reeper316099/PathwayScope") })
	help.AddText("Report an Issue", nil, func(*menu.CallbackData) { _ = sh.OpenURL("https://github.com/reeper316099/PathwayScope/issues") })
	return root
}

// openSession lets the user pick a session file and sends its text to the page (the page never touches the file system).
func openSession(sh *shell, send func(string, any)) {
	path, err := wr.OpenFileDialog(sh.ctx, wr.OpenDialogOptions{Filters: []wr.FileFilter{{DisplayName: "Session", Pattern: "*.json"}}})
	if err != nil || path == "" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		return
	}
	if info.Size() > int64(allowlist.DefaultLimits.MaxSessionFile) {
		_, _ = wr.MessageDialog(sh.ctx, wr.MessageDialogOptions{Type: wr.ErrorDialog, Title: "File too large", Message: "This session file is too large to open."})
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		_, _ = wr.MessageDialog(sh.ctx, wr.MessageDialogOptions{Type: wr.ErrorDialog, Title: "Could not open session", Message: err.Error()})
		return
	}
	send("openSession", string(data))
}

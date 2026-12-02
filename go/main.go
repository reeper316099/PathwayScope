// PathwayScope desktop app: a Wails shell (native window with the system web view) around the Go services. The page gets no
// network and no file access of its own; everything goes through the eight validated functions of Bridge plus menu events.
package main

import (
	"context"
	"embed"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/reeper316099/PathwayScope/go/internal/allowlist"
	"github.com/reeper316099/PathwayScope/go/internal/desktop"
	"github.com/reeper316099/PathwayScope/go/internal/diskcache"
	"github.com/reeper316099/PathwayScope/go/internal/fetch"
	"github.com/reeper316099/PathwayScope/go/internal/windowstate"
)

// The built web page (see scripts/prepare-frontend.sh); only the placeholder is committed.
//
//go:embed all:frontend/dist
var assets embed.FS

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

// shell implements the native pieces the services need (dialogs, opening links) on top of the Wails runtime.
type shell struct{ ctx context.Context }

// SaveFile shows the native "Save as" dialog.
func (s *shell) SaveFile(defaultName string) (string, bool, error) {
	p, err := wr.SaveFileDialog(s.ctx, wr.SaveDialogOptions{DefaultFilename: defaultName})
	return p, p != "", err
}

// OpenURL opens a validated https link in the system browser.
func (s *shell) OpenURL(url string) error {
	wr.BrowserOpenURL(s.ctx, url)
	return nil
}

// wailsVersion reads the Wails version from the build information.
func wailsVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Path == "github.com/wailsapp/wails/v2" {
				return d.Version
			}
		}
	}
	return "unknown"
}

// main builds the services, the window and the menu, and runs the app.
func main() {
	userData, err := desktop.UserDataDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot find the data folder:", err)
		os.Exit(1)
	}
	// Refuse to start with a stale page (see CheckBridgeScript) instead of showing a blank window.
	if err := desktop.CheckBridgeScript(assets, "desktop"); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	cache := diskcache.New(desktop.CacheDir(userData))
	sh := &shell{}
	svc := &desktop.Services{
		Cache: cache, Fetcher: fetch.New(cache), Dialogs: sh, Opener: sh, Limits: allowlist.DefaultLimits,
		Info: desktop.Info{Name: "PathwayScope", Version: version, Runtime: fmt.Sprintf("Wails %s · %s", wailsVersion(), runtime.Version()), Packaged: true},
	}
	appCtx := &desktop.AppContext{}
	bridge := desktop.NewBridge(svc, appCtx)
	state := windowstate.Load(userData)
	normal := state // the last size the window had while not maximised
	titleBar := 0   // height the window frame adds to the requested content height (macOS title bar); measured at startup

	err = wails.Run(&options.App{
		Title: "PathwayScope", Width: state.Width, Height: state.Height, MinWidth: 1000, MinHeight: 700,
		BackgroundColour: &options.RGBA{R: 0x1E, G: 0x1B, B: 0x4B, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		Menu:             buildMenu(sh, userData, cache),
		Bind:             []any{bridge},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "io.github.reeper316099.pathwayscope",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				wr.WindowUnminimise(sh.ctx)
				wr.Show(sh.ctx)
			},
		},
		OnStartup: func(ctx context.Context) {
			sh.ctx = ctx
			appCtx.Set(ctx)
			// WindowGetSize reports the whole frame but the requested size is the content area: measure the difference once, or the
			// saved height would grow by the title bar height at every start.
			if _, h := wr.WindowGetSize(ctx); h > state.Height && h-state.Height <= 100 {
				titleBar = h - state.Height
			}
			if state.X != nil && state.Y != nil {
				wr.WindowSetPosition(ctx, *state.X, *state.Y)
			}
			if state.Maximized {
				wr.WindowMaximise(ctx)
			}
		},
		OnBeforeClose: func(ctx context.Context) bool {
			maximised := wr.WindowIsMaximised(ctx)
			if !maximised {
				w, h := wr.WindowGetSize(ctx)
				x, y := wr.WindowGetPosition(ctx)
				normal = windowstate.State{Width: w, Height: h - titleBar, X: &x, Y: &y}
			}
			normal.Maximized = maximised
			_ = windowstate.Save(userData, normal) // failing to save the window size is harmless
			return false
		},
		Mac: &mac.Options{
			TitleBar: mac.TitleBarDefault(),
			About:    &mac.AboutInfo{Title: "PathwayScope", Message: "Interactive pathway explorer on the Reactome knowledgebase.\nEducational use only. Not medical advice.\nVersion " + version},
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

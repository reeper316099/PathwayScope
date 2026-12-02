package desktop

import (
	"fmt"
	"io/fs"
	"strings"
)

// CheckBridgeScript makes sure the page script embedded in the app talks to the bridge under the name Wails will really give it
// ("window.go.<package>.Bridge"). A stale build of the page once left an old name in the app and the window stayed blank, so
// the app now refuses to start with a clear message instead. pkg is the package name of the Bridge type.
func CheckBridgeScript(assets fs.FS, pkg string) error {
	var data []byte
	err := fs.WalkDir(assets, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, "bridge.js") {
			data, err = fs.ReadFile(assets, path)
		}
		return err
	})
	if err != nil {
		return err
	}
	if data == nil {
		return fmt.Errorf("the page script bridge.js is missing from the app: run go/scripts/prepare-frontend.sh and build again")
	}
	if want := "window.go." + pkg + ".Bridge"; !strings.Contains(string(data), want) {
		return fmt.Errorf("the page script in the app is out of date (it does not use %q): run go/scripts/prepare-frontend.sh and build again", want)
	}
	return nil
}

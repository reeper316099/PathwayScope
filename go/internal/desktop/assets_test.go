package desktop

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

// TestCheckBridgeScript checks that a missing or out-of-date page script is detected, and a current one passes.
func TestCheckBridgeScript(t *testing.T) {
	pkg := reflect.TypeOf(Bridge{}).PkgPath()
	pkg = pkg[strings.LastIndex(pkg, "/")+1:]
	if pkg != "desktop" {
		t.Fatalf("the page script and this check assume the bridge is exposed as window.go.desktop.Bridge, but the package is %q", pkg)
	}
	good := fstest.MapFS{"frontend/dist/bridge.js": {Data: []byte("return window.go.desktop.Bridge[name](...args)")}}
	if err := CheckBridgeScript(good, pkg); err != nil {
		t.Fatal(err)
	}
	stale := fstest.MapFS{"frontend/dist/bridge.js": {Data: []byte("return window.go.main.Bridge[name](...args)")}}
	if err := CheckBridgeScript(stale, pkg); err == nil || !strings.Contains(err.Error(), "out of date") {
		t.Fatalf("a stale script must be refused: %v", err)
	}
	if err := CheckBridgeScript(fstest.MapFS{"frontend/dist/.gitkeep": {}}, pkg); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("a missing script must be refused: %v", err)
	}
}

// TestShippedBridgeScriptMatchesTheBridge checks the real script in the repository against the real package name.
func TestShippedBridgeScriptMatchesTheBridge(t *testing.T) {
	data, err := osReadFile("../../frontend/bridge.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "window.go.desktop.Bridge") {
		t.Fatal("go/frontend/bridge.js must call window.go.desktop.Bridge (the Bridge type lives in package desktop)")
	}
}

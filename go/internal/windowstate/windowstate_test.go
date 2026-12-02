package windowstate

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSaveAndLoadRoundTrip checks a saved state comes back unchanged.
func TestSaveAndLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	x, y := 120, 80
	want := State{Width: 1100, Height: 760, X: &x, Y: &y, Maximized: true}
	if err := Save(dir, want); err != nil {
		t.Fatal(err)
	}
	got := Load(dir)
	if got.Width != 1100 || got.Height != 760 || got.X == nil || *got.X != 120 || *got.Y != 80 || !got.Maximized {
		t.Fatalf("got %+v", got)
	}
}

// TestInvalidFilesFallBackToDefaults checks missing, corrupt and out-of-range files.
func TestInvalidFilesFallBackToDefaults(t *testing.T) {
	cases := map[string]string{"missing": "", "corrupt": "{nope", "tiny": `{"width":10,"height":10}`, "huge": `{"width":99999,"height":800}`,
		"fractional": `{"width":1000.5,"height":800}`, "text": `{"width":"1000","height":"800"}`, "empty object": `{}`}
	for name, content := range cases {
		dir := t.TempDir()
		if content != "" {
			_ = os.WriteFile(filepath.Join(dir, "window-state.json"), []byte(content), 0o600)
		}
		if got := Load(dir); got != Default {
			t.Errorf("%s: got %+v want the defaults", name, got)
		}
	}
}

// TestPositionIsOptional checks that a state without a position (or with half of one) loads without it, and that the file format
// matches the Electron version's (keys width, height, x, y, maximized).
func TestPositionIsOptional(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "window-state.json"), []byte(`{"width":1000,"height":700,"x":5}`), 0o600)
	if s := Load(dir); s.X != nil || s.Y != nil || s.Width != 1000 {
		t.Fatalf("%+v", s)
	}
	_ = os.WriteFile(filepath.Join(dir, "window-state.json"), []byte(`{"x":10,"y":20,"width":1200,"height":800,"maximized":false}`), 0o600)
	if s := Load(dir); s.X == nil || *s.X != 10 || *s.Y != 20 || s.Maximized {
		t.Fatalf("Electron-format file: %+v", s)
	}
}

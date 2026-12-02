// Package windowstate remembers the window size and position between launches in window-state.json (same format as the
// Electron version, so a saved state works for both).
package windowstate

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// State is the saved window geometry. X and Y are nil when no position was saved.
type State struct {
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	X         *int `json:"x,omitempty"`
	Y         *int `json:"y,omitempty"`
	Maximized bool `json:"maximized"`
}

// Default is used when nothing valid was saved.
var Default = State{Width: 1280, Height: 820}

// whole reports whether v is a whole number in a sane window-size range.
func inRange(v any) (int, bool) {
	f, ok := v.(float64)
	if !ok || f != float64(int(f)) || f < 200 || f > 10000 {
		return 0, false
	}
	return int(f), true
}

// Load reads the saved state, falling back to the defaults if the file is missing or invalid.
func Load(dir string) State {
	data, err := os.ReadFile(filepath.Join(dir, "window-state.json"))
	if err != nil {
		return Default
	}
	var raw map[string]any
	if json.Unmarshal(data, &raw) != nil {
		return Default
	}
	w, ok1 := inRange(raw["width"])
	h, ok2 := inRange(raw["height"])
	if !ok1 || !ok2 {
		return Default
	}
	s := State{Width: w, Height: h}
	if x, ok := raw["x"].(float64); ok && x == float64(int(x)) {
		if y, ok := raw["y"].(float64); ok && y == float64(int(y)) {
			xi, yi := int(x), int(y)
			s.X, s.Y = &xi, &yi
		}
	}
	s.Maximized = raw["maximized"] == true
	return s
}

// Save writes the state; failing to save is harmless, so errors are returned for the caller to ignore.
func Save(dir string, s State) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "window-state.json"), data, 0o600)
}

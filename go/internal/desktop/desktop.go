// Package desktop is the app's backend: the eight request-and-answer functions the web page may call (the ninth capability,
// menu events, goes the other way). It contains no window code, so every function can be tested without a window. The page is
// never trusted: every argument is validated again here, and every answer has the same {ok, ...} shape the Electron version used.
package desktop

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/reeper316099/PathwayScope/go/internal/allowlist"
	"github.com/reeper316099/PathwayScope/go/internal/diskcache"
	"github.com/reeper316099/PathwayScope/go/internal/fetch"
	"github.com/reeper316099/PathwayScope/go/internal/validate"
)

// Dialogs shows the native "Save as" dialog (the page never touches the file system).
type Dialogs interface {
	// SaveFile asks where to save; ok is false when the user cancelled.
	SaveFile(defaultName string) (path string, ok bool, err error)
}

// Opener opens an already validated https link in the system browser.
type Opener interface {
	OpenURL(url string) error
}

// Info describes the running app for the About dialog.
type Info struct {
	Name     string
	Version  string
	Runtime  string // for example "Wails 2.17 · Go 1.27"
	Packaged bool
}

// Services holds everything the functions need.
type Services struct {
	Cache   *diskcache.DiskCache
	Fetcher *fetch.Fetcher
	Dialogs Dialogs
	Opener  Opener
	Info    Info
	Limits  allowlist.Limits
}

// reply is the generic answer shape.
type reply = map[string]any

// fail builds {ok:false, error, code} from any error (validation errors keep their code).
func fail(err error) reply {
	code := "internal"
	if e, ok := err.(*validate.Error); ok {
		code = e.Code
	}
	return reply{"ok": false, "error": err.Error(), "code": code}
}

// failV builds a failure from a validation error.
func failV(e *validate.Error) reply { return reply{"ok": false, "error": e.Message, "code": e.Code} }

// FetchJSON validates a request from the page and runs it through the cache, rate limiter and allowlist.
func (s *Services) FetchJSON(ctx context.Context, url, options any) any {
	req, err := validate.FetchRequest(url, options, s.Limits)
	if err != nil {
		return failV(err)
	}
	return s.Fetcher.Do(ctx, req)
}

// SaveFile shows a native "Save as" dialog and writes the file the page asked for.
func (s *Services) SaveFile(request any) reply {
	req, verr := validate.Save(request, s.Limits)
	if verr != nil {
		return failV(verr)
	}
	path, ok, err := s.Dialogs.SaveFile(req.DefaultName)
	if err != nil {
		return fail(err)
	}
	if !ok || path == "" {
		return reply{"ok": true, "saved": false}
	}
	var data []byte
	if req.Encoding == "base64" {
		clean := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
				return -1
			}
			return r
		}, req.Content)
		data, err = base64.StdEncoding.DecodeString(clean)
		if err != nil {
			data, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(clean, "="))
		}
		if err != nil {
			return reply{"ok": false, "error": "The file content is not valid base64.", "code": "bad-save"}
		}
	} else {
		data = []byte(req.Content)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fail(err)
	}
	return reply{"ok": true, "saved": true}
}

// OpenExternal opens an allowlisted https link in the system browser.
func (s *Services) OpenExternal(url any) reply {
	href, verr := validate.ExternalURL(url, s.Limits)
	if verr != nil {
		return failV(verr)
	}
	if err := s.Opener.OpenURL(href); err != nil {
		return fail(err)
	}
	return reply{"ok": true}
}

// nodePlatform returns the platform name the JavaScript version reported (darwin, win32, linux).
func nodePlatform() string {
	if runtime.GOOS == "windows" {
		return "win32"
	}
	return runtime.GOOS
}

// GetAppInfo returns the app name, version and platform for the About dialog.
func (s *Services) GetAppInfo() reply {
	return reply{"ok": true, "name": s.Info.Name, "version": s.Info.Version, "platform": nodePlatform(), "runtime": s.Info.Runtime, "packaged": s.Info.Packaged}
}

// ListCache lists cached responses (newest first), the folder they live in, the total size and the pinned owners.
func (s *Services) ListCache() reply {
	entries := s.Cache.List()
	var total int64
	for _, e := range entries {
		total += e.Bytes
	}
	return reply{"ok": true, "folder": s.Cache.Dir, "totalBytes": total, "entries": entries, "pinnedOwners": s.Cache.Pins()}
}

// DeleteCacheEntry deletes one cached response by key, or every cached response for the key "all".
func (s *Services) DeleteCacheEntry(key any) reply {
	k, verr := validate.CacheKey(key)
	if verr != nil {
		return failV(verr)
	}
	if k == "all" {
		return reply{"ok": true, "removed": s.Cache.Clear()}
	}
	removed := 0
	if s.Cache.Delete(k) {
		removed = 1
	}
	return reply{"ok": true, "removed": removed}
}

// RemoveCacheOwner deletes the cached data that belongs only to one library item; data shared with others stays.
func (s *Services) RemoveCacheOwner(owner any) reply {
	o, verr := validate.Owner(owner)
	if verr != nil {
		return failV(verr)
	}
	removed, freed, err := s.Cache.RemoveOwner(o)
	if err != nil {
		return fail(err)
	}
	return reply{"ok": true, "removed": removed, "freedBytes": freed}
}

// SetCachePinned pins or unpins a library item's cached data (pinned data is served as a frozen snapshot).
func (s *Services) SetCachePinned(owner, pinned any) reply {
	o, verr := validate.Owner(owner)
	if verr != nil {
		return failV(verr)
	}
	if err := s.Cache.SetPinned(o, pinned == true); err != nil {
		return fail(err)
	}
	return reply{"ok": true}
}

// UserDataDir returns the folder for the app's data: PATHWAYSCOPE_USER_DATA if set (tests), otherwise the per-user config folder
// plus "PathwayScope", which is the same place the Electron version used, so an existing cache is found and reused.
func UserDataDir() (string, error) {
	if d := os.Getenv("PATHWAYSCOPE_USER_DATA"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "PathwayScope"), nil
}

// CacheDir returns the cache folder inside the user data folder.
func CacheDir(userData string) string { return filepath.Join(userData, "pathwayscope-data-cache") }

// RevealInFolder shows a folder in the system file manager (used by "Show Data Folder"; the path is always one of our own).
func RevealInFolder(dir string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", dir)
	case "windows":
		cmd = exec.Command("explorer", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	return cmd.Start()
}

package desktop

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/allowlist"
	"github.com/reeper316099/PathwayScope/go/internal/diskcache"
	"github.com/reeper316099/PathwayScope/go/internal/fetch"
	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

// fakeShell records opened links and answers "Save as" with a path in a folder (or a cancel).
type fakeShell struct {
	dir    string
	cancel bool
	opened []string
	err    error
}

// SaveFile returns the chosen path, or ok=false when "cancelled".
func (f *fakeShell) SaveFile(name string) (string, bool, error) {
	if f.cancel {
		return "", false, nil
	}
	return filepath.Join(f.dir, name), true, f.err
}

// OpenURL records the link.
func (f *fakeShell) OpenURL(u string) error { f.opened = append(f.opened, u); return f.err }

// newServices builds Services on a temp folder and a local TLS backend.
func newServices(t *testing.T, handler http.HandlerFunc) (*Services, *fakeShell, string) {
	t.Helper()
	dir := t.TempDir()
	srv := testutil.NewTLSServer(t, handler, "reactome.org")
	cache := diskcache.New(CacheDir(dir))
	f := fetch.New(cache)
	f.Client = srv.Client
	noSleep := func(ctx context.Context, d time.Duration) error { return ctx.Err() }
	f.Sleep = noSleep
	f.Limiter = &fetch.Limiter{Intervals: map[string]time.Duration{"reactome.org": 0}, Now: time.Now, Sleep: noSleep}
	sh := &fakeShell{dir: filepath.Join(dir, "saved")}
	_ = os.MkdirAll(sh.dir, 0o755)
	return &Services{Cache: cache, Fetcher: f, Dialogs: sh, Opener: sh, Limits: allowlist.DefaultLimits, Info: Info{Name: "PathwayScope", Version: "9.9", Runtime: "test"}}, sh, dir
}

// asJSON converts any reply to plain JSON data for easy checks.
func asJSON(t *testing.T, v any) map[string]any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestBridgeExposesExactlyEightFunctions pins the attack surface: Wails binds every exported method of Bridge to the page, so a
// new exported method must be a deliberate, reviewed decision (the ninth capability, menu events, goes the other way).
func TestBridgeExposesExactlyEightFunctions(t *testing.T) {
	typ := reflect.TypeOf(&Bridge{})
	var names []string
	for i := 0; i < typ.NumMethod(); i++ {
		names = append(names, typ.Method(i).Name)
	}
	sort.Strings(names)
	want := []string{"DeleteCacheEntry", "FetchJson", "GetAppInfo", "ListCache", "OpenExternal", "RemoveCacheOwner", "SaveFile", "SetCachePinned"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("exported Bridge methods = %v, want exactly %v", names, want)
	}
	if reflect.TypeOf(*NewBridge(nil, &AppContext{})).NumField() != 2 {
		t.Error("Bridge should hold only the services and the context")
	}
}

// TestFetchJSONValidatesAndFetches checks the main call: validation errors keep their code, valid requests are fetched and cached.
func TestFetchJSONValidatesAndFetches(t *testing.T) {
	hits := 0
	svc, _, _ := newServices(t, func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"n":1}`))
	})
	ctx := context.Background()
	bad := asJSON(t, svc.FetchJSON(ctx, "https://evil.example/x", nil))
	if bad["ok"] != false || bad["code"] != "host-not-allowed" {
		t.Fatalf("%v", bad)
	}
	opts := map[string]any{"cacheTtlSeconds": 60.0, "kind": "gene", "label": "L", "owners": []any{"gene:TP53"}}
	first := asJSON(t, svc.FetchJSON(ctx, "https://reactome.org/ContentService/x", opts))
	second := asJSON(t, svc.FetchJSON(ctx, "https://reactome.org/ContentService/x", opts))
	if first["ok"] != true || first["fromCache"] != false || second["fromCache"] != true || hits != 1 {
		t.Fatalf("first %v second %v hits %d", first, second, hits)
	}
}

// TestSaveFile checks utf8 and base64 saving, cancelling, bad names and bad base64.
func TestSaveFile(t *testing.T) {
	svc, sh, dir := newServices(t, func(http.ResponseWriter, *http.Request) {})
	saved := filepath.Join(dir, "saved")
	r := svc.SaveFile(map[string]any{"defaultName": "a.csv", "content": "x,y\r\n"})
	if r["ok"] != true || r["saved"] != true {
		t.Fatalf("%v", r)
	}
	if b, _ := os.ReadFile(filepath.Join(saved, "a.csv")); string(b) != "x,y\r\n" {
		t.Fatalf("utf8 content: %q", b)
	}
	r = svc.SaveFile(map[string]any{"defaultName": "b.png", "content": "aGVs\nbG8=", "encoding": "base64"})
	if b, _ := os.ReadFile(filepath.Join(saved, "b.png")); r["saved"] != true || string(b) != "hello" {
		t.Fatalf("base64: %v %q", r, b)
	}
	if r = svc.SaveFile(map[string]any{"defaultName": "c.bin", "content": "!!!not base64!!!", "encoding": "base64"}); r["ok"] != false || r["code"] != "bad-save" {
		t.Fatalf("%v", r)
	}
	if r = svc.SaveFile(map[string]any{"defaultName": "../evil", "content": "x"}); r["ok"] != false || r["code"] != "bad-save" {
		t.Fatalf("%v", r)
	}
	sh.cancel = true
	if r = svc.SaveFile(map[string]any{"defaultName": "d.txt", "content": "x"}); r["ok"] != true || r["saved"] != false {
		t.Fatalf("cancel: %v", r)
	}
	if _, err := os.Stat(filepath.Join(saved, "d.txt")); err == nil {
		t.Error("a cancelled save must not write a file")
	}
}

// TestOpenExternal checks that only allowlisted https hosts reach the system browser.
func TestOpenExternal(t *testing.T) {
	svc, sh, _ := newServices(t, func(http.ResponseWriter, *http.Request) {})
	for _, u := range []any{"https://evil.example/x", "http://reactome.org/x", "javascript:alert(1)", "https://user:pw@reactome.org/", "https://reactome.org:8443/", 5, ""} {
		if r := svc.OpenExternal(u); r["ok"] != false {
			t.Errorf("%v must be refused: %v", u, r)
		}
	}
	if r := svc.OpenExternal("https://github.com/reeper316099/PathwayScope"); r["ok"] != true {
		t.Fatalf("%v", r)
	}
	if len(sh.opened) != 1 || sh.opened[0] != "https://github.com/reeper316099/PathwayScope" {
		t.Fatalf("opened %v", sh.opened)
	}
}

// TestCacheFunctions checks list, pin, remove-owner and delete (one and all) with their validation.
func TestCacheFunctions(t *testing.T) {
	svc, _, _ := newServices(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"path":"` + r.URL.Path + `"}`))
	})
	ctx := context.Background()
	for i, owner := range []string{"gene:TP53", "gene:KRAS", "gene:TP53"} {
		svc.FetchJSON(ctx, "https://reactome.org/ContentService/p"+string(rune('a'+i%2)), map[string]any{"cacheTtlSeconds": 60.0, "owners": []any{owner}})
	}
	list := asJSON(t, svc.ListCache())
	entries := list["entries"].([]any)
	if list["ok"] != true || len(entries) != 2 || list["folder"] != svc.Cache.Dir || list["totalBytes"].(float64) <= 0 || len(list["pinnedOwners"].([]any)) != 0 {
		t.Fatalf("%v", list)
	}
	if r := svc.SetCachePinned("gene:TP53", true); r["ok"] != true {
		t.Fatal(r)
	}
	if got := svc.ListCache()["pinnedOwners"].([]string); len(got) != 1 || got[0] != "gene:TP53" {
		t.Fatalf("pinned: %v", got)
	}
	if r := svc.SetCachePinned("nope", true); r["ok"] != false || r["code"] != "bad-owner" {
		t.Fatal(r)
	}
	if r := svc.SetCachePinned("gene:TP53", "yes"); r["ok"] != true { // anything but true unpins
		t.Fatal(r)
	}
	if got := svc.ListCache()["pinnedOwners"].([]string); len(got) != 0 {
		t.Fatalf("unpin: %v", got)
	}
	r := svc.RemoveCacheOwner("gene:KRAS")
	if r["ok"] != true || r["removed"] != 1 || r["freedBytes"].(int64) <= 0 {
		t.Fatalf("%v", r)
	}
	if r := svc.RemoveCacheOwner("../x"); r["ok"] != false || r["code"] != "bad-owner" {
		t.Fatal(r)
	}
	key := svc.Cache.List()[0].Key
	if r := svc.DeleteCacheEntry(key); r["removed"] != 1 {
		t.Fatalf("%v", r)
	}
	if r := svc.DeleteCacheEntry(key); r["removed"] != 0 {
		t.Fatalf("%v", r)
	}
	if r := svc.DeleteCacheEntry("../../etc/passwd"); r["ok"] != false || r["code"] != "bad-key" {
		t.Fatal(r)
	}
	svc.FetchJSON(ctx, "https://reactome.org/ContentService/q", map[string]any{"cacheTtlSeconds": 60.0})
	if r := svc.DeleteCacheEntry("all"); r["ok"] != true || r["removed"] != 1 {
		t.Fatalf("%v", r)
	}
}

// TestAppInfoAndPaths checks the About data and the data folder rules (same folder as the Electron app).
func TestAppInfoAndPaths(t *testing.T) {
	svc, _, _ := newServices(t, func(http.ResponseWriter, *http.Request) {})
	info := svc.GetAppInfo()
	if info["ok"] != true || info["name"] != "PathwayScope" || info["version"] != "9.9" || info["runtime"] != "test" || info["platform"] == "" {
		t.Fatalf("%v", info)
	}
	t.Setenv("PATHWAYSCOPE_USER_DATA", "/tmp/custom")
	if d, _ := UserDataDir(); d != "/tmp/custom" {
		t.Fatal(d)
	}
	t.Setenv("PATHWAYSCOPE_USER_DATA", "")
	d, err := UserDataDir()
	if err != nil || filepath.Base(d) != "PathwayScope" {
		t.Fatalf("%q %v", d, err)
	}
	if filepath.Base(CacheDir(d)) != "pathwayscope-data-cache" {
		t.Fatal("the cache folder must keep the Electron version's name so an existing cache is reused")
	}
}

// osReadFile reads a file (small helper so the assets test does not import os twice).
func osReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

package diskcache

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

type vectors struct {
	Ops   [][]json.RawMessage `json:"ops"`
	Steps []struct {
		Result any            `json:"result"`
		Error  *string        `json:"error"`
		State  map[string]any `json:"state"`
	} `json:"steps"`
}

// str decodes a raw JSON string.
func str(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatalf("not a string: %s", raw)
	}
	return s
}

// strs decodes a raw JSON list of strings.
func strs(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	var s []string
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatalf("not a list: %s", raw)
	}
	return s
}

// snapshot reads every file in a folder (except temporary files) as parsed JSON or text, like the JavaScript generator did.
func snapshot(t *testing.T, dir string) map[string]any {
	t.Helper()
	out := map[string]any{}
	names, _ := os.ReadDir(dir)
	for _, n := range names {
		if strings.HasSuffix(n.Name(), ".tmp") {
			continue
		}
		data, _ := os.ReadFile(filepath.Join(dir, n.Name()))
		var v any
		if json.Unmarshal(data, &v) == nil {
			out[n.Name()] = map[string]any{"json": v}
		} else {
			out[n.Name()] = map[string]any{"text": string(data)}
		}
	}
	return out
}

// listView splits a listing into described entries (compared in order) and undescribed ones (compared by key, since their
// time and order depend on file times).
func listView(t *testing.T, v any) (described []any, undescribed map[string]any) {
	t.Helper()
	undescribed = map[string]any{}
	items, _ := v.([]any)
	for _, it := range items {
		m := it.(map[string]any)
		if m["label"] == "Cached response (no description)" {
			delete(m, "cachedAt")
			undescribed[m["key"].(string)] = m
		} else {
			described = append(described, m)
		}
	}
	return described, undescribed
}

// TestReplayMatchesJavaScript replays a 100-step script (writes, owners, pins, removals, corrupt files, reopening, clearing) on a
// real folder and requires the same results and the same files on disk after every step as the JavaScript version produced.
func TestReplayMatchesJavaScript(t *testing.T) {
	var v vectors
	testutil.Vectors(t, "p2-diskcache", &v)
	root := t.TempDir()
	dir := filepath.Join(root, "cache")
	cache := New(dir)
	for i, op := range v.Ops {
		name := str(t, op[0])
		var result any
		switch name {
		case "write":
			var entry Entry
			if err := json.Unmarshal(op[2], &entry); err != nil {
				t.Fatal(err)
			}
			var wm *WriteMeta
			if string(op[3]) != "null" {
				var m struct {
					Label  *string  `json:"label"`
					Kind   string   `json:"kind"`
					Owners []string `json:"owners"`
				}
				if err := json.Unmarshal(op[3], &m); err != nil {
					t.Fatal(err)
				}
				wm = &WriteMeta{m.Label, m.Kind, m.Owners}
			}
			if err := cache.Write(str(t, op[1]), entry, wm); err != nil {
				t.Fatalf("step %d write: %v", i, err)
			}
		case "read":
			result = testutil.Normalize(t, cache.Read(str(t, op[1])))
		case "readMeta":
			result = testutil.Normalize(t, cache.ReadMeta(str(t, op[1])))
		case "setPinned":
			var pinned bool
			_ = json.Unmarshal(op[2], &pinned)
			if err := cache.SetPinned(str(t, op[1]), pinned); err != nil {
				t.Fatal(err)
			}
		case "isPinned":
			result = cache.IsPinned(strs(t, op[1]))
		case "addOwners":
			if err := cache.AddOwners(str(t, op[1]), strs(t, op[2])); err != nil {
				t.Fatal(err)
			}
		case "removeOwner":
			removed, freed, err := cache.RemoveOwner(str(t, op[1]))
			if err != nil {
				t.Fatal(err)
			}
			result = map[string]any{"removed": float64(removed), "freedBytes": float64(freed)}
		case "list":
			result = testutil.Normalize(t, cache.List())
		case "delete":
			result = cache.Delete(str(t, op[1]))
		case "clear":
			result = float64(cache.Clear())
		case "rawWrite":
			_ = os.MkdirAll(dir, 0o700)
			if err := os.WriteFile(filepath.Join(dir, str(t, op[1])), []byte(str(t, op[2])), 0o600); err != nil {
				t.Fatal(err)
			}
		case "reopen":
			cache = New(dir)
		case "reopenAt":
			dir = filepath.Join(root, str(t, op[1]))
			cache = New(dir)
		default:
			t.Fatalf("unknown op %s", name)
		}
		step := v.Steps[i]
		if name == "list" {
			gd, gu := listView(t, result)
			wd, wu := listView(t, step.Result)
			if !testutil.Equal(testutil.Normalize(t, gd), testutil.Normalize(t, wd)) || !testutil.Equal(gu, wu) {
				t.Errorf("step %d list differs:\n got  %v %v\n want %v %v", i, gd, gu, wd, wu)
			}
		} else if !testutil.Equal(result, step.Result) {
			t.Errorf("step %d %s: result %v want %v", i, name, result, step.Result)
		}
		if got := snapshot(t, dir); !testutil.Equal(testutil.Normalize(t, got), testutil.Normalize(t, step.State)) {
			gj, _ := json.Marshal(got)
			wj, _ := json.Marshal(step.State)
			t.Fatalf("step %d (%s): files on disk differ\n got  %.600s\n want %.600s", i, name, gj, wj)
		}
	}
}

// TestCacheKeyMatchesJavaScript checks the key (a SHA-256 of method, URL and body hash) against the original.
func TestCacheKeyMatchesJavaScript(t *testing.T) {
	var cases []struct {
		Method, URL string
		Body        *string
		Expected    string
	}
	testutil.Vectors(t, "p2-cachekey-hash", &cases)
	for _, c := range cases {
		body := ""
		if c.Body != nil {
			body = *c.Body
		}
		if got := CacheKey(c.Method, c.URL, body); got != c.Expected {
			t.Errorf("CacheKey(%q,%q) = %s want %s", c.Method, c.URL, got, c.Expected)
		}
	}
}

// TestConcurrentWritesAreSafe writes the same and different keys from many goroutines; no file may be half written.
func TestConcurrentWritesAreSafe(t *testing.T) {
	c := New(filepath.Join(t.TempDir(), "c"))
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				key := CacheKey("GET", "https://reactome.org/x", string(rune('a'+i%5)))
				e := Entry{CachedAt: float64(g*1000 + i), Status: 200, Data: json.RawMessage(`{"n":` + strings.Repeat("1", 50) + `}`)}
				if err := c.Write(key, e, &WriteMeta{Kind: "gene", Owners: []string{"gene:A"}}); err != nil {
					t.Error(err)
				}
				if got := c.Read(key); got == nil {
					t.Error("read after write returned nothing (half-written file?)")
				}
			}
		}(g)
	}
	wg.Wait()
	list := c.List()
	if len(list) != 5 {
		t.Fatalf("expected 5 entries, got %d", len(list))
	}
	names, _ := os.ReadDir(c.Dir)
	for _, n := range names {
		if strings.HasSuffix(n.Name(), ".tmp") {
			t.Errorf("temporary file left behind: %s", n.Name())
		}
	}
	keys := []string{}
	for _, e := range list {
		keys = append(keys, e.Key)
	}
	if !sort.StringsAreSorted(keys) && len(keys) == 0 {
		t.Error("unreachable")
	}
}

// TestFilePermissions checks that cache files are private to the user (the JavaScript version relied on the umask).
func TestFilePermissions(t *testing.T) {
	c := New(filepath.Join(t.TempDir(), "c"))
	if err := c.Write(CacheKey("GET", "u", ""), Entry{CachedAt: 1, Status: 200, Data: json.RawMessage("1")}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.SetPinned("gene:A", true); err != nil {
		t.Fatal(err)
	}
	if runtimeIsUnix() {
		for _, name := range []string{"", CacheKey("GET", "u", "") + ".json", CacheKey("GET", "u", "") + ".meta", "pins.state"} {
			info, err := os.Stat(filepath.Join(c.Dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm()&0o077 != 0 {
				t.Errorf("%q is readable by others: %v", name, info.Mode().Perm())
			}
		}
	}
}

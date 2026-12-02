// Package diskcache is the persistent cache in the app's data folder: one JSON file per request (named by a SHA-256 key), a tiny
// description file next to it (label, kind, owners, size) and a list of pinned owners. The files use exactly the same format as
// the JavaScript version, so a cache written by one version is read by the other.
package diskcache

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
)

var (
	reJSONName = regexp.MustCompile(`^[a-f0-9]{64}\.json$`)
	reMetaName = regexp.MustCompile(`^[a-f0-9]{64}\.meta$`)
	tmpCounter atomic.Uint64
)

// MaxOwners is how many owners one cached response keeps.
const MaxOwners = 16

// CacheKey builds the cache key from method, URL and a hash of the body, so identical POSTs share an entry.
func CacheKey(method, url, body string) string {
	bodyHash := sha256.Sum256([]byte(body))
	sum := sha256.Sum256([]byte(method + "\n" + url + "\n" + hex.EncodeToString(bodyHash[:])))
	return hex.EncodeToString(sum[:])
}

// Entry is one cached response: when it was stored (milliseconds since 1970), the HTTP status and the data as JSON.
type Entry struct {
	CachedAt float64         `json:"cachedAt"`
	Status   int             `json:"status"`
	Data     json.RawMessage `json:"data"`
}

// Meta is the small description file stored next to a response.
type Meta struct {
	Label    *string  `json:"label"`
	Kind     string   `json:"kind"`
	CachedAt float64  `json:"cachedAt"`
	Bytes    int64    `json:"bytes"`
	Owners   []string `json:"owners"`
}

// WriteMeta is what a caller supplies when storing a response.
type WriteMeta struct {
	Label  *string
	Kind   string
	Owners []string
}

// ListEntry is one row of the "Manage stored data" list.
type ListEntry struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Kind     string   `json:"kind"`
	CachedAt float64  `json:"cachedAt"`
	Bytes    int64    `json:"bytes"`
	Owners   []string `json:"owners"`
}

// DiskCache works on one folder. It is safe for concurrent use.
type DiskCache struct {
	Dir string

	mu     sync.Mutex
	loaded bool
	pins   []string // in the order they were pinned (the file keeps that order)
}

// New returns a cache for a folder (created on first write).
func New(dir string) *DiskCache { return &DiskCache{Dir: dir} }

// path returns the full path of a file in the cache folder.
func (c *DiskCache) path(name string) string { return filepath.Join(c.Dir, name) }

// ReadMeta reads one entry's description file, or nil if it is missing or unreadable.
func (c *DiskCache) ReadMeta(key string) *Meta {
	data, err := readFile(c.path(key + ".meta"))
	if err != nil {
		return nil
	}
	var raw struct {
		Label    *string  `json:"label"`
		Kind     *string  `json:"kind"`
		CachedAt float64  `json:"cachedAt"`
		Bytes    int64    `json:"bytes"`
		Owners   []string `json:"owners"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return nil
	}
	m := &Meta{Label: raw.Label, Kind: "other", CachedAt: raw.CachedAt, Bytes: raw.Bytes, Owners: raw.Owners}
	if raw.Kind != nil {
		m.Kind = *raw.Kind
	}
	return m
}

// loadPins reads the pinned owners once (caller holds the lock).
func (c *DiskCache) loadPins() {
	if c.loaded {
		return
	}
	c.loaded = true
	c.pins = []string{}
	data, err := readFile(c.path("pins.state"))
	if err != nil {
		return
	}
	var list []string
	if json.Unmarshal(data, &list) != nil {
		return
	}
	seen := map[string]bool{}
	for _, o := range list {
		if !seen[o] {
			seen[o] = true
			c.pins = append(c.pins, o)
		}
	}
}

// Pins returns the pinned owner ids.
func (c *DiskCache) Pins() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadPins()
	return append([]string{}, c.pins...)
}

// SetPinned pins or unpins an owner: responses owned by a pinned owner are served however old they are (a frozen snapshot).
func (c *DiskCache) SetPinned(owner string, pinned bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadPins()
	i := indexOf(c.pins, owner)
	switch {
	case pinned && i < 0:
		c.pins = append(c.pins, owner)
	case !pinned && i >= 0:
		c.pins = append(c.pins[:i:i], c.pins[i+1:]...)
	}
	if err := os.MkdirAll(c.Dir, 0o700); err != nil {
		return err
	}
	data, _ := json.Marshal(c.pins)
	return writeFileAtomic(c.path("pins.state"), data)
}

// IsPinned reports whether any of the owners is pinned.
func (c *DiskCache) IsPinned(owners []string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadPins()
	for _, o := range owners {
		if indexOf(c.pins, o) >= 0 {
			return true
		}
	}
	return false
}

// indexOf returns the position of v in list, or -1.
func indexOf(list []string, v string) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return -1
}

// union returns a followed by the items of b that are not in a, cut to MaxOwners.
func union(a, b []string) []string {
	out := append([]string{}, a...)
	for _, o := range b {
		if indexOf(out, o) < 0 {
			out = append(out, o)
		}
	}
	if len(out) > MaxOwners {
		out = out[:MaxOwners]
	}
	return out
}

// retryWindows runs op, and on Windows repeats it for a few milliseconds when it fails: Windows refuses to replace, delete or open a
// file for the instant another goroutine has it open, which Linux and macOS allow. Other systems run op once.
func retryWindows(op func() error) error {
	err := op()
	for i := 0; i < 50 && err != nil && runtime.GOOS == "windows" && !errors.Is(err, os.ErrNotExist); i++ {
		time.Sleep(2 * time.Millisecond)
		err = op()
	}
	return err
}

// readFile reads a whole file (with the Windows retry above).
func readFile(path string) ([]byte, error) {
	var data []byte
	err := retryWindows(func() (e error) { data, e = os.ReadFile(path); return })
	return data, err
}

// writeFileAtomic writes to a temporary file and renames it, so a crash never leaves half a file.
func writeFileAtomic(path string, data []byte) error {
	tmp := fmt.Sprintf("%s.%d.%d.tmp", path, os.Getpid(), tmpCounter.Add(1))
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := retryWindows(func() error { return os.Rename(tmp, path) }); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// encode marshals a value as compact JSON without HTML escaping (so stored text matches what the JavaScript wrote).
func encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// AddOwners adds owners to an existing entry's description (used when a cached response is reused by another item).
func (c *DiskCache) AddOwners(key string, owners []string) error {
	meta := c.ReadMeta(key)
	if meta == nil {
		return nil
	}
	merged := union(meta.Owners, owners)
	if len(merged) == len(meta.Owners) {
		return nil
	}
	meta.Owners = merged
	return c.writeMeta(key, meta)
}

// writeMeta stores a description file.
func (c *DiskCache) writeMeta(key string, m *Meta) error {
	if m.Owners == nil {
		m.Owners = []string{}
	}
	data, err := encode(m)
	if err != nil {
		return err
	}
	return os.WriteFile(c.path(key+".meta"), data, 0o600)
}

// RemoveOwner removes an owner from every entry; entries left with no owner are deleted (except "shared" ones that every
// lookup needs). It also unpins the owner. It returns how many entries were deleted and how many bytes that freed.
func (c *DiskCache) RemoveOwner(owner string) (removed int, freedBytes int64, err error) {
	names, rerr := os.ReadDir(c.Dir)
	if rerr != nil {
		return 0, 0, nil
	}
	for _, e := range names {
		if !reMetaName.MatchString(e.Name()) {
			continue
		}
		key := strings.TrimSuffix(e.Name(), ".meta")
		meta := c.ReadMeta(key)
		if meta == nil || indexOf(meta.Owners, owner) < 0 {
			continue
		}
		left := []string{}
		for _, o := range meta.Owners {
			if o != owner {
				left = append(left, o)
			}
		}
		if len(left) == 0 && meta.Kind != "shared" {
			freedBytes += meta.Bytes
			if c.Delete(key) {
				removed++
			}
		} else {
			meta.Owners = left
			if werr := c.writeMeta(key, meta); werr != nil {
				return removed, freedBytes, werr
			}
		}
	}
	return removed, freedBytes, c.SetPinned(owner, false)
}

// Read reads an entry (even if stale; the caller decides by age) or returns nil when missing or corrupt.
func (c *DiskCache) Read(key string) *Entry {
	data, err := readFile(c.path(key + ".json"))
	if err != nil {
		return nil
	}
	var raw struct {
		CachedAt *float64        `json:"cachedAt"`
		Status   int             `json:"status"`
		Data     json.RawMessage `json:"data"`
	}
	if json.Unmarshal(data, &raw) != nil || raw.CachedAt == nil {
		return nil
	}
	return &Entry{CachedAt: *raw.CachedAt, Status: raw.Status, Data: raw.Data}
}

// Write stores an entry atomically plus its description file. Owners are merged with those already stored.
func (c *DiskCache) Write(key string, entry Entry, meta *WriteMeta) error {
	if err := os.MkdirAll(c.Dir, 0o700); err != nil {
		return err
	}
	if len(entry.Data) == 0 {
		entry.Data = json.RawMessage("null")
	}
	if !json.Valid(entry.Data) {
		return errors.New("diskcache: entry data is not valid JSON")
	}
	// Built by hand so the data is stored exactly as given (Go's encoder would rewrite characters such as U+2028).
	body := []byte(`{"cachedAt":` + jscompat.Number(entry.CachedAt) + `,"status":` + strconv.Itoa(entry.Status) + `,"data":`)
	body = append(append(body, entry.Data...), '}')
	if err := writeFileAtomic(c.path(key+".json"), body); err != nil {
		return err
	}
	var existing []string
	if m := c.ReadMeta(key); m != nil {
		existing = m.Owners
	}
	desc := &Meta{Kind: "other", CachedAt: entry.CachedAt, Bytes: int64(len(body))}
	if meta != nil {
		desc.Label = meta.Label
		if meta.Kind != "" {
			desc.Kind = meta.Kind
		}
		desc.Owners = union(existing, meta.Owners)
	} else {
		desc.Owners = union(existing, nil)
	}
	return c.writeMeta(key, desc)
}

// List lists cached entries (newest first) from the small description files, without reading the large response files.
func (c *DiskCache) List() []ListEntry {
	names, err := os.ReadDir(c.Dir)
	if err != nil {
		return []ListEntry{}
	}
	entries := []ListEntry{}
	for _, n := range names {
		if !reJSONName.MatchString(n.Name()) {
			continue
		}
		key := strings.TrimSuffix(n.Name(), ".json")
		if m := c.ReadMeta(key); m != nil {
			label := "Cached response"
			if m.Label != nil {
				label = *m.Label
			}
			owners := m.Owners
			if owners == nil {
				owners = []string{}
			}
			entries = append(entries, ListEntry{key, label, m.Kind, m.CachedAt, m.Bytes, owners})
			continue
		}
		if info, serr := n.Info(); serr == nil {
			entries = append(entries, ListEntry{key, "Cached response (no description)", "other", float64(info.ModTime().UnixMilli()), info.Size(), []string{}})
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].CachedAt != entries[j].CachedAt {
			return entries[i].CachedAt > entries[j].CachedAt
		}
		return entries[i].Key < entries[j].Key
	})
	return entries
}

// Delete removes one entry (response and description) and reports whether anything was removed.
func (c *DiskCache) Delete(key string) bool {
	removed := false
	for _, ext := range []string{"json", "meta"} {
		if err := os.Remove(c.path(key + "." + ext)); err == nil {
			removed = true
		}
	}
	return removed
}

// Clear deletes every cached file (but not the pinned list) and returns how many responses were removed.
func (c *DiskCache) Clear() int {
	names, err := os.ReadDir(c.Dir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, n := range names {
		name := n.Name()
		if strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".meta") || strings.HasSuffix(name, ".tmp") {
			if err := os.Remove(c.path(name)); err == nil && strings.HasSuffix(name, ".json") {
				removed++
			} else if err != nil && !errors.Is(err, os.ErrNotExist) {
				continue
			}
		}
	}
	return removed
}

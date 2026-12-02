// Package library is the Library model: things the user has looked up (genes, pathways, analyses), the folders they are filed
// in, and which cached responses belong to which item. It is plain data plus functions, with no storage or UI, so it is easy to test.
package library

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/export"
	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
)

// Limits of the model.
const (
	Version        = 1
	MaxFolderDepth = 8
	MaxFolders     = 500
	MaxItems       = 5000
	maxName        = 60
)

var (
	ownerPattern = regexp.MustCompile(`^(gene|pathway|analysis):[A-Za-z0-9._:-]{1,64}$`)
	aliasPattern = regexp.MustCompile(`^[A-Z0-9._@-]{1,30}$`)
	reSpaces     = regexp.MustCompile(`[\s\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)
)

// Error is an error with a message that is safe to show the user.
type Error struct{ Message string }

// Error returns the user-safe message.
func (e *Error) Error() string { return e.Message }

// fail builds a user-safe error.
func fail(message string) error { return &Error{message} }

// ValidOwner reports whether text is a well-formed owner id such as "gene:TP53".
func ValidOwner(text string) bool { return ownerPattern.MatchString(text) }

// OwnerID builds the owner id for a thing (gene symbols are upper-cased so TP53 and tp53 are the same item).
func OwnerID(typ, key string) string {
	if typ == "gene" {
		key = strings.ToUpper(key)
	}
	return typ + ":" + key
}

// Item is something the user looked up.
type Item struct {
	ID           string   `json:"id"`
	Type         string   `json:"type"`
	Key          string   `json:"key"`
	Label        string   `json:"label"`
	Aliases      []string `json:"aliases"`
	CreatedAt    string   `json:"createdAt"`
	LastOpenedAt string   `json:"lastOpenedAt"`
	Pinned       bool     `json:"pinned"`
	FolderIDs    []string `json:"folderIds"`
}

// Folder is a (possibly nested) folder; ParentID is nil at the top level.
type Folder struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	ParentID  *string `json:"parentId"`
	CreatedAt string  `json:"createdAt"`
}

// Library holds items and folders in insertion order (the order matters for listings and alias lookups).
type Library struct {
	items       map[string]*Item
	itemOrder   []string
	folders     map[string]*Folder
	folderOrder []string
}

// New creates an empty library.
func New() *Library { return &Library{items: map[string]*Item{}, folders: map[string]*Folder{}} }

// Items returns all items in insertion order.
func (l *Library) Items() []*Item {
	out := make([]*Item, len(l.itemOrder))
	for i, id := range l.itemOrder {
		out[i] = l.items[id]
	}
	return out
}

// Folders returns all folders in insertion order.
func (l *Library) Folders() []*Folder {
	out := make([]*Folder, len(l.folderOrder))
	for i, id := range l.folderOrder {
		out[i] = l.folders[id]
	}
	return out
}

// Item returns the item with this id, or nil.
func (l *Library) Item(id string) *Item { return l.items[id] }

// Folder returns the folder with this id, or nil.
func (l *Library) Folder(id string) *Folder { return l.folders[id] }

// OwnersOf lists every owner id that refers to an item: its own id plus one per gene alias (e.g. HER2 for ERBB2).
func OwnersOf(item *Item) []string {
	out := []string{item.ID}
	for _, a := range item.Aliases {
		out = append(out, OwnerID("gene", a))
	}
	return out
}

// FindItemByOwner finds the item an owner id refers to (directly, or through a gene alias); nil if none.
func (l *Library) FindItemByOwner(owner string) *Item {
	if it := l.items[owner]; it != nil {
		return it
	}
	for _, id := range l.itemOrder {
		it := l.items[id]
		if it.Type != "gene" {
			continue
		}
		for _, a := range it.Aliases {
			if OwnerID("gene", a) == owner {
				return it
			}
		}
	}
	return nil
}

// aliasIndex maps every gene-alias owner id to the first item (in insertion order) that has that alias, so many lookups
// cost one pass over the items instead of one pass each.
func (l *Library) aliasIndex() map[string]*Item {
	idx := map[string]*Item{}
	for _, id := range l.itemOrder {
		it := l.items[id]
		if it.Type != "gene" {
			continue
		}
		for _, a := range it.Aliases {
			if o := OwnerID("gene", a); idx[o] == nil {
				idx[o] = it
			}
		}
	}
	return idx
}

// findIndexed is FindItemByOwner using a prebuilt alias index.
func (l *Library) findIndexed(owner string, idx map[string]*Item) *Item {
	if it := l.items[owner]; it != nil {
		return it
	}
	return idx[owner]
}

// Upsert describes an item to create or refresh.
type Upsert struct {
	Type, Key, Label string
	Aliases          []string
	CreatedAt        string // optional; defaults to now
}

// UpsertItem creates an item, or refreshes its label, aliases and last-opened time if it exists. It returns the item.
func (l *Library) UpsertItem(u Upsert, now time.Time) (*Item, error) {
	if u.Type != "gene" && u.Type != "pathway" && u.Type != "analysis" {
		return nil, fail("Unknown item type.")
	}
	id := OwnerID(u.Type, u.Key)
	if !ownerPattern.MatchString(id) {
		return nil, fail("Invalid item key.")
	}
	stamp := export.ISOTime(now)
	item := l.items[id]
	if item == nil {
		if len(l.items) >= MaxItems {
			return nil, fail("The library is full; delete some items first.")
		}
		key := u.Key
		if u.Type == "gene" {
			key = strings.ToUpper(key)
		}
		created := u.CreatedAt
		if created == "" {
			created = stamp
		}
		item = &Item{ID: id, Type: u.Type, Key: key, Label: u.Label, Aliases: []string{}, CreatedAt: created, LastOpenedAt: stamp, FolderIDs: []string{}}
		l.items[id] = item
		l.itemOrder = append(l.itemOrder, id)
	}
	if u.Label != "" {
		item.Label = u.Label
	}
	item.LastOpenedAt = stamp
	known := map[string]bool{}
	for _, a := range item.Aliases {
		known[strings.ToUpper(a)] = true
	}
	for _, alias := range u.Aliases {
		up := strings.ToUpper(alias)
		if up != item.Key && !known[up] && aliasPattern.MatchString(up) {
			item.Aliases = append(item.Aliases, up)
			known[up] = true
		}
	}
	return item, nil
}

// removeOrder deletes id from an order slice.
func removeOrder(order []string, id string) []string {
	for i, v := range order {
		if v == id {
			return append(order[:i:i], order[i+1:]...)
		}
	}
	return order
}

// RemoveItem removes an item from the library (its cached data is deleted separately) and returns it, or nil.
func (l *Library) RemoveItem(id string) *Item {
	item := l.items[id]
	if item != nil {
		delete(l.items, id)
		l.itemOrder = removeOrder(l.itemOrder, id)
	}
	return item
}

// SetPinned pins or unpins an item ("keep": never swept by clean-up and served as a frozen snapshot).
func (l *Library) SetPinned(id string, pinned bool) error {
	if l.items[id] == nil {
		return fail("Unknown item.")
	}
	l.items[id].Pinned = pinned
	return nil
}

// cleanName validates and normalizes a folder name.
func cleanName(name string) (string, error) {
	text := jscompat.Trim(reSpaces.ReplaceAllString(name, " "))
	n := jscompat.UTF16Len(text)
	if n < 1 {
		return "", fail("Please enter a folder name.")
	}
	if n > maxName {
		return "", fail(fmt.Sprintf("Folder names can be at most %d characters.", maxName))
	}
	for _, r := range text {
		if r < ' ' {
			return "", fail("That folder name has invalid characters.")
		}
	}
	return text, nil
}

// sameParent reports whether two optional parent ids are equal.
func sameParent(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// ChildFolders returns the folders directly inside a parent (nil = top level), sorted by name.
func (l *Library) ChildFolders(parent *string) []*Folder {
	out := []*Folder{}
	for _, f := range l.Folders() {
		if sameParent(f.ParentID, parent) {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return jscompat.LocaleCompare(out[i].Name, out[j].Name) < 0 })
	return out
}

// FolderPath returns the chain of folders from the top level down to this folder (empty for the top level).
func (l *Library) FolderPath(folderID *string) ([]*Folder, error) {
	var path []*Folder
	for id := folderID; id != nil; {
		if len(path) > MaxFolderDepth+1 {
			return nil, fail("The folder structure is too deep.")
		}
		f := l.folders[*id]
		if f == nil {
			break
		}
		path = append([]*Folder{f}, path...)
		id = f.ParentID
	}
	return path, nil
}

// FolderAndDescendants returns the ids of a folder and every folder nested inside it.
func (l *Library) FolderAndDescendants(folderID string) []string {
	ids := []string{folderID}
	for i := 0; i < len(ids); i++ {
		parent := ids[i]
		for _, f := range l.ChildFolders(&parent) {
			ids = append(ids, f.ID)
		}
	}
	return ids
}

// hasFolderNamed reports whether a sibling (other than exceptID) already has this name, ignoring case.
func (l *Library) hasFolderNamed(parent *string, name, exceptID string) bool {
	for _, f := range l.ChildFolders(parent) {
		if f.ID != exceptID && strings.ToLower(f.Name) == strings.ToLower(name) {
			return true
		}
	}
	return false
}

// randomSuffix returns six random base-36 characters (replaceable in tests).
var randomSuffix = func() string {
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, 6)
	for i := range b {
		b[i] = alphabet[rand.IntN(len(alphabet))]
	}
	return string(b)
}

// CreateFolder creates a folder (optionally inside another one). Names must be unique among siblings.
func (l *Library) CreateFolder(name string, parent *string, now time.Time) (*Folder, error) {
	clean, err := cleanName(name)
	if err != nil {
		return nil, err
	}
	if parent != nil && l.folders[*parent] == nil {
		return nil, fail("The parent folder does not exist.")
	}
	if len(l.folders) >= MaxFolders {
		return nil, fail("Too many folders.")
	}
	path, err := l.FolderPath(parent)
	if err != nil {
		return nil, err
	}
	if len(path) >= MaxFolderDepth {
		return nil, fail(fmt.Sprintf("Folders can be nested at most %d levels deep.", MaxFolderDepth))
	}
	if l.hasFolderNamed(parent, clean, "") {
		return nil, fail("A folder with that name already exists here.")
	}
	id := "f-" + strconv.FormatInt(now.UnixMilli(), 36) + "-" + randomSuffix()
	f := &Folder{ID: id, Name: clean, ParentID: parent, CreatedAt: export.ISOTime(now)}
	l.folders[id] = f
	l.folderOrder = append(l.folderOrder, id)
	return f, nil
}

// RenameFolder renames a folder.
func (l *Library) RenameFolder(folderID, name string) error {
	f := l.folders[folderID]
	if f == nil {
		return fail("Unknown folder.")
	}
	clean, err := cleanName(name)
	if err != nil {
		return err
	}
	if l.hasFolderNamed(f.ParentID, clean, folderID) {
		return fail("A folder with that name already exists here.")
	}
	f.Name = clean
	return nil
}

// MoveFolder moves a folder (with everything in it) into another folder or to the top level; loops and too-deep trees are refused.
func (l *Library) MoveFolder(folderID string, newParent *string) error {
	f := l.folders[folderID]
	if f == nil {
		return fail("Unknown folder.")
	}
	if newParent != nil && l.folders[*newParent] == nil {
		return fail("The destination folder does not exist.")
	}
	inside := l.FolderAndDescendants(folderID)
	if newParent != nil {
		for _, id := range inside {
			if id == *newParent {
				return fail("A folder cannot be moved into itself.")
			}
		}
	}
	self := folderID
	ownPath, err := l.FolderPath(&self)
	if err != nil {
		return err
	}
	deepest := 0
	for _, id := range inside {
		id := id
		p, err := l.FolderPath(&id)
		if err != nil {
			return err
		}
		deepest = max(deepest, len(p))
	}
	destPath, err := l.FolderPath(newParent)
	if err != nil {
		return err
	}
	if len(destPath)+1+(deepest-len(ownPath)) > MaxFolderDepth {
		return fail(fmt.Sprintf("Folders can be nested at most %d levels deep.", MaxFolderDepth))
	}
	if l.hasFolderNamed(newParent, f.Name, folderID) {
		return fail("A folder with that name already exists there.")
	}
	f.ParentID = newParent
	return nil
}

// DeleteFolder deletes a folder and the folders inside it. Items are NOT deleted: they only lose that filing.
func (l *Library) DeleteFolder(folderID string) (foldersRemoved, itemsAffected int, err error) {
	if l.folders[folderID] == nil {
		return 0, 0, fail("Unknown folder.")
	}
	ids := l.FolderAndDescendants(folderID)
	gone := map[string]bool{}
	for _, id := range ids {
		gone[id] = true
	}
	for _, item := range l.Items() {
		kept := []string{}
		for _, f := range item.FolderIDs {
			if !gone[f] {
				kept = append(kept, f)
			}
		}
		if len(kept) != len(item.FolderIDs) {
			itemsAffected++
		}
		item.FolderIDs = kept
	}
	for _, id := range ids {
		delete(l.folders, id)
		l.folderOrder = removeOrder(l.folderOrder, id)
	}
	return len(ids), itemsAffected, nil
}

// AddToFolder files an item in a folder (an item can be in several folders).
func (l *Library) AddToFolder(itemID, folderID string) error {
	item := l.items[itemID]
	if item == nil {
		return fail("Unknown item.")
	}
	if l.folders[folderID] == nil {
		return fail("Unknown folder.")
	}
	for _, f := range item.FolderIDs {
		if f == folderID {
			return nil
		}
	}
	item.FolderIDs = append(item.FolderIDs, folderID)
	return nil
}

// RemoveFromFolder takes an item out of one folder (the item itself stays in the library).
func (l *Library) RemoveFromFolder(itemID, folderID string) error {
	item := l.items[itemID]
	if item == nil {
		return fail("Unknown item.")
	}
	kept := []string{}
	for _, f := range item.FolderIDs {
		if f != folderID {
			kept = append(kept, f)
		}
	}
	item.FolderIDs = kept
	return nil
}

// ListContents returns what to show for one place: its sub-folders and items (nil = top-level folders plus unfiled items).
func (l *Library) ListContents(folderID *string) ([]*Folder, []*Item) {
	items := []*Item{}
	for _, item := range l.Items() {
		if folderID == nil {
			if len(item.FolderIDs) == 0 {
				items = append(items, item)
			}
			continue
		}
		for _, f := range item.FolderIDs {
			if f == *folderID {
				items = append(items, item)
				break
			}
		}
	}
	return l.ChildFolders(folderID), items
}

// ItemIDsInFolderTree returns the ids of items filed in a folder or in any folder nested inside it.
func (l *Library) ItemIDsInFolderTree(folderID string) map[string]bool {
	in := map[string]bool{}
	for _, id := range l.FolderAndDescendants(folderID) {
		in[id] = true
	}
	out := map[string]bool{}
	for _, item := range l.Items() {
		for _, f := range item.FolderIDs {
			if in[f] {
				out[item.ID] = true
				break
			}
		}
	}
	return out
}

// Entry is one cached response as the disk cache reports it.
type Entry struct {
	Key    string
	Bytes  int64
	Kind   string
	Owners []string
}

// Bucket is a group of cache entries counted together.
type Bucket struct {
	Bytes int64    `json:"bytes"`
	Count int      `json:"count"`
	Keys  []string `json:"keys"`
}

// ItemUsage is how much space one item uses: data only it uses, data it shares with others, and its saved session.
type ItemUsage struct {
	Own     int64    `json:"own"`
	Shared  int64    `json:"shared"`
	Session int64    `json:"session"`
	Keys    []string `json:"keys"`
}

// Usage is the result of ComputeUsage.
type Usage struct {
	Items      map[string]*ItemUsage
	Shared     Bucket // data every lookup needs (kind "shared")
	Unsorted   Bucket // data no library item owns
	EntryBytes map[string]int64
	TotalBytes int64
}

// ItemTotal is the total of own, shared and session bytes of an item.
func (u *Usage) ItemTotal(id string) int64 {
	it := u.Items[id]
	return it.Own + it.Shared + it.Session
}

// ComputeUsage works out how much space each item uses. sessionBytes maps an analysis item id to its saved session size.
func (l *Library) ComputeUsage(entries []Entry, sessionBytes map[string]int64) *Usage {
	u := &Usage{Items: map[string]*ItemUsage{}, EntryBytes: map[string]int64{}, Shared: Bucket{Keys: []string{}}, Unsorted: Bucket{Keys: []string{}}}
	for _, item := range l.Items() {
		u.Items[item.ID] = &ItemUsage{Session: sessionBytes[item.ID], Keys: []string{}}
	}
	idx := l.aliasIndex()
	for _, e := range entries {
		u.EntryBytes[e.Key] = e.Bytes
		if e.Kind == "shared" {
			u.Shared.Bytes += e.Bytes
			u.Shared.Count++
			u.Shared.Keys = append(u.Shared.Keys, e.Key)
			continue
		}
		var owning []string
		seen := map[string]bool{}
		for _, o := range e.Owners {
			if it := l.findIndexed(o, idx); it != nil && !seen[it.ID] {
				seen[it.ID] = true
				owning = append(owning, it.ID)
			}
		}
		if len(owning) == 0 {
			u.Unsorted.Bytes += e.Bytes
			u.Unsorted.Count++
			u.Unsorted.Keys = append(u.Unsorted.Keys, e.Key)
			continue
		}
		for _, id := range owning {
			if len(owning) == 1 {
				u.Items[id].Own += e.Bytes
			} else {
				u.Items[id].Shared += e.Bytes
			}
			u.Items[id].Keys = append(u.Items[id].Keys, e.Key)
		}
	}
	for _, e := range entries {
		u.TotalBytes += e.Bytes
	}
	for _, b := range sessionBytes {
		u.TotalBytes += b
	}
	return u
}

// FolderSize is the size of a folder.
type FolderSize struct {
	Items int   `json:"items"`
	Bytes int64 `json:"bytes"`
}

// FolderUsage is the size of a folder: the distinct cached responses and sessions of every item inside it, counted once.
func (l *Library) FolderUsage(u *Usage, folderID string) FolderSize {
	ids := l.ItemIDsInFolderTree(folderID)
	keys := map[string]bool{}
	var session int64
	for id := range ids {
		if iu := u.Items[id]; iu != nil {
			for _, k := range iu.Keys {
				keys[k] = true
			}
			session += iu.Session
		}
	}
	bytes := session
	for k := range keys {
		bytes += u.EntryBytes[k]
	}
	return FolderSize{len(ids), bytes}
}

// Breakdown splits all stored bytes into four honest groups for the storage bar. Each response and session is counted once.
type Breakdown struct {
	Pinned   int64 `json:"pinned"`
	Items    int64 `json:"items"`
	Shared   int64 `json:"shared"`
	Unsorted int64 `json:"unsorted"`
	Total    int64 `json:"total"`
}

// StorageBreakdown splits stored bytes into pinned items, other items, shared data and data no item owns.
func (l *Library) StorageBreakdown(entries []Entry, sessionBytes map[string]int64) Breakdown {
	var out Breakdown
	idx := l.aliasIndex()
	for _, e := range entries {
		var group *int64
		if e.Kind == "shared" {
			group = &out.Shared
		} else {
			any, pinned := false, false
			for _, o := range e.Owners {
				if it := l.findIndexed(o, idx); it != nil {
					any = true
					pinned = pinned || it.Pinned
				}
			}
			switch {
			case !any:
				group = &out.Unsorted
			case pinned:
				group = &out.Pinned
			default:
				group = &out.Items
			}
		}
		*group += e.Bytes
		out.Total += e.Bytes
	}
	for id, bytes := range sessionBytes {
		if it := l.items[id]; it != nil && it.Pinned {
			out.Pinned += bytes
		} else {
			out.Items += bytes
		}
		out.Total += bytes
	}
	return out
}

// SessionRef is the part of a saved session the library needs.
type SessionRef struct{ ID, Label, CreatedAt string }

// parseISO reads an ISO timestamp string.
func parseISO(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fail("Invalid date.")
}

// SyncSessions makes the library match the saved sessions: adds an analysis item for each session that has none (never
// overwriting an existing item) and drops analysis items whose session was deleted.
func (l *Library) SyncSessions(sessions []SessionRef) error {
	live := map[string]bool{}
	for _, s := range sessions {
		id := OwnerID("analysis", s.ID)
		live[id] = true
		if l.items[id] == nil {
			t, err := parseISO(s.CreatedAt)
			if err != nil {
				return err
			}
			if _, err := l.UpsertItem(Upsert{Type: "analysis", Key: s.ID, Label: "Analysis of " + s.Label, CreatedAt: s.CreatedAt}, t); err != nil {
				return err
			}
		}
	}
	for _, item := range l.Items() {
		if item.Type == "analysis" && !live[item.ID] {
			l.RemoveItem(item.ID)
		}
	}
	return nil
}

// HistoryEntry is one entry of the older History list.
type HistoryEntry struct{ Type, Key, Label, At string }

// ImportHistory is the one-time import of the older History list (genes and pathways) so existing users see something on Home.
func (l *Library) ImportHistory(history []HistoryEntry, now time.Time) error {
	for i := len(history) - 1; i >= 0; i-- {
		h := history[i]
		if h.Type != "gene" && h.Type != "pathway" {
			continue
		}
		id := OwnerID(h.Type, h.Key)
		if !ownerPattern.MatchString(id) || l.items[id] != nil {
			continue
		}
		label := h.Label
		if h.Type == "gene" { // the Library shows the type as a badge, so a gene's label is just its symbol
			label = strings.ToUpper(h.Key)
		}
		when := now
		if h.At != "" {
			t, err := parseISO(h.At)
			if err != nil {
				return err
			}
			when = t
		}
		item, err := l.UpsertItem(Upsert{Type: h.Type, Key: h.Key, Label: label, CreatedAt: h.At}, when)
		if err != nil {
			return err
		}
		if h.At != "" {
			item.LastOpenedAt = h.At
		}
	}
	return nil
}

// MarshalJSON writes the library in the same shape the JavaScript version stored (objects keep insertion order).
func (l *Library) MarshalJSON() ([]byte, error) {
	var b strings.Builder
	b.WriteString(`{"version":` + strconv.Itoa(Version) + `,"items":{`)
	for i, id := range l.itemOrder {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(id)
		v, err := json.Marshal(l.items[id])
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteString(`},"folders":{`)
	for i, id := range l.folderOrder {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(id)
		v, err := json.Marshal(l.folders[id])
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteString("}}")
	return []byte(b.String()), nil
}

type kv struct {
	key string
	val json.RawMessage
}

// orderedEntries reads a JSON object's members in file order; ok is false if raw is not an object.
func orderedEntries(raw json.RawMessage) (entries []kv, isObject bool, err error) {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	tok, err := dec.Token()
	if err != nil {
		return nil, false, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, false, nil
	}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, true, err
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, true, err
		}
		entries = append(entries, kv{kt.(string), v})
	}
	return entries, true, nil
}

// field reads a member of a decoded object, reporting whether it was present.
func field(o map[string]any, key string) (any, bool) { v, ok := o[key]; return v, ok }

// textField reads a member as text like JavaScript's String(value ?? ""): missing or null becomes "".
func textField(o map[string]any, key string) string {
	v, ok := field(o, key)
	if !ok || v == nil {
		return ""
	}
	return jscompat.String(v)
}

// Parse checks that loaded JSON looks like a library and returns a clean copy; anything else gives an empty library.
func Parse(raw []byte) *Library {
	var top map[string]json.RawMessage
	if json.Unmarshal(raw, &top) != nil {
		return New()
	}
	var version float64
	if json.Unmarshal(top["version"], &version) != nil || version != Version {
		return New()
	}
	folderEntries, fOK, ferr := orderedEntries(top["folders"])
	itemEntries, iOK, ierr := orderedEntries(mustRaw(top["items"]))
	if ferr != nil || ierr != nil || !isObjectOrArray(top["items"], iOK) || !isObjectOrArray(top["folders"], fOK) {
		return New()
	}
	lib := New()
	for _, e := range folderEntries {
		var f map[string]any
		if json.Unmarshal(e.val, &f) != nil || f == nil {
			continue
		}
		name, nameOK := f["name"].(string)
		fid, _ := f["id"].(string)
		parent, hasParent := f["parentId"]
		_, parentIsStr := parent.(string)
		if !nameOK || fid != e.key || !hasParent || !(parent == nil || parentIsStr) {
			continue
		}
		folder := &Folder{ID: e.key, Name: jscompat.TruncateUTF16(name, maxName), CreatedAt: textField(f, "createdAt")}
		if s, ok := parent.(string); ok {
			folder.ParentID = &s
		}
		lib.folders[e.key] = folder
		lib.folderOrder = append(lib.folderOrder, e.key)
	}
	for _, e := range itemEntries {
		var i map[string]any
		if json.Unmarshal(e.val, &i) != nil || i == nil {
			continue
		}
		id, _ := i["id"].(string)
		typ, _ := i["type"].(string)
		label, labelOK := i["label"].(string)
		if id != e.key || !ownerPattern.MatchString(e.key) || !(typ == "gene" || typ == "pathway" || typ == "analysis") || !labelOK {
			continue
		}
		key := "undefined"
		if v, ok := i["key"]; ok {
			key = jscompat.String(v)
		}
		item := &Item{ID: e.key, Type: typ, Key: key, Label: jscompat.TruncateUTF16(label, 200), Aliases: []string{},
			CreatedAt: textField(i, "createdAt"), LastOpenedAt: textField(i, "lastOpenedAt"), FolderIDs: []string{}}
		if a, ok := i["aliases"].([]any); ok {
			for _, x := range a {
				if s, ok := x.(string); ok && len(item.Aliases) < 10 {
					item.Aliases = append(item.Aliases, s)
				}
			}
		}
		item.Pinned = i["pinned"] == true
		if fs, ok := i["folderIds"].([]any); ok {
			for _, x := range fs {
				if s, ok := x.(string); ok && lib.folders[s] != nil {
					item.FolderIDs = append(item.FolderIDs, s)
				}
			}
		}
		lib.items[e.key] = item
		lib.itemOrder = append(lib.itemOrder, e.key)
	}
	for _, f := range lib.Folders() {
		if f.ParentID != nil && lib.folders[*f.ParentID] == nil {
			f.ParentID = nil // repair orphans
		}
	}
	return lib
}

// mustRaw returns raw, or JSON null when the member is missing.
func mustRaw(raw json.RawMessage) json.RawMessage {
	if raw == nil {
		return json.RawMessage("null")
	}
	return raw
}

// isObjectOrArray mirrors JavaScript's typeof === "object" check: objects and arrays pass, null and plain values do not.
func isObjectOrArray(raw json.RawMessage, isObject bool) bool {
	if isObject {
		return true
	}
	s := strings.TrimSpace(string(raw))
	return strings.HasPrefix(s, "[")
}

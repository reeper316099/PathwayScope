package library

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

type vectorFile struct {
	Ops   [][]any `json:"ops"`
	Steps []struct {
		Result any     `json:"result"`
		Error  *string `json:"error"`
		State  any     `json:"state"`
	} `json:"steps"`
	Suffixes     []string         `json:"suffixes"`
	Entries      []Entry          `json:"entries"`
	SessionBytes map[string]int64 `json:"sessionBytes"`
	Parses       []struct {
		Text     string `json:"text"`
		Expected any    `json:"expected"`
	} `json:"parses"`
}

// asString returns the argument as a string, or "" when it is null.
func asString(a any) string { s, _ := a.(string); return s }

// optString returns a pointer for a string argument, or nil for null (the top level).
func optString(a any) *string {
	if s, ok := a.(string); ok {
		return &s
	}
	return nil
}

// strList converts a list of ids to plain strings.
func ids[T any](list []T, id func(T) string) []string {
	out := []string{}
	for _, x := range list {
		out = append(out, id(x))
	}
	return out
}

// TestScriptMatchesJavaScript replays a 70-step script (items, folders, pins, usage, sync, history) on both versions and
// requires the same results, the same error messages and the same library state after every single step.
func TestScriptMatchesJavaScript(t *testing.T) {
	var v vectorFile
	testutil.Vectors(t, "library", &v)
	next := 0
	original := randomSuffix
	t.Cleanup(func() { randomSuffix = original })
	randomSuffix = func() string { s := v.Suffixes[next]; next++; return s }
	lib := New()
	var folderIDs []string
	resolve := func(a any) any {
		if s, ok := a.(string); ok && strings.HasPrefix(s, "$") {
			var n int
			for _, c := range s[1:] {
				n = n*10 + int(c-'0')
			}
			if n < len(folderIDs) {
				return folderIDs[n]
			}
			return "unresolved"
		}
		return a
	}
	for i, raw := range v.Ops {
		now := time.Date(2026, 1, 1, 0, 0, i, 0, time.UTC)
		name := raw[0].(string)
		args := make([]any, len(raw)-1)
		for j := range args {
			args[j] = resolve(raw[j+1])
		}
		var result any
		var err error
		switch name {
		case "upsert":
			m := args[0].(map[string]any)
			u := Upsert{Type: asString(m["type"]), Key: asString(m["key"]), Label: asString(m["label"]), CreatedAt: asString(m["createdAt"])}
			if al, ok := m["aliases"].([]any); ok {
				for _, a := range al {
					u.Aliases = append(u.Aliases, a.(string))
				}
			}
			var item *Item
			if item, err = lib.UpsertItem(u, now); err == nil {
				result = testutil.Normalize(t, item)
			}
		case "folder":
			var f *Folder
			if f, err = lib.CreateFolder(asString(args[0]), optString(args[1]), now); err == nil {
				folderIDs = append(folderIDs, f.ID)
				result = testutil.Normalize(t, f)
			}
		case "add":
			err = lib.AddToFolder(asString(args[0]), asString(args[1]))
		case "removeFrom":
			err = lib.RemoveFromFolder(asString(args[0]), asString(args[1]))
		case "rename":
			err = lib.RenameFolder(asString(args[0]), asString(args[1]))
		case "move":
			err = lib.MoveFolder(asString(args[0]), optString(args[1]))
		case "pin":
			err = lib.SetPinned(asString(args[0]), args[1].(bool))
		case "deleteFolder":
			var removed, affected int
			if removed, affected, err = lib.DeleteFolder(asString(args[0])); err == nil {
				result = map[string]any{"foldersRemoved": float64(removed), "itemsAffected": float64(affected)}
			}
		case "removeItem":
			if item := lib.RemoveItem(asString(args[0])); item != nil {
				result = testutil.Normalize(t, item)
			}
		case "usage":
			u := lib.ComputeUsage(v.Entries, v.SessionBytes)
			totals := map[string]any{}
			for id := range u.Items {
				totals[id] = float64(u.ItemTotal(id))
			}
			result = testutil.Normalize(t, map[string]any{"items": u.Items, "shared": u.Shared, "unsorted": u.Unsorted, "entryBytes": u.EntryBytes, "totalBytes": u.TotalBytes, "itemTotals": totals})
		case "folderUsage":
			result = testutil.Normalize(t, lib.FolderUsage(lib.ComputeUsage(v.Entries, v.SessionBytes), asString(args[0])))
		case "breakdown":
			result = testutil.Normalize(t, lib.StorageBreakdown(v.Entries, v.SessionBytes))
		case "find":
			if it := lib.FindItemByOwner(asString(args[0])); it != nil {
				result = it.ID
			}
		case "owners":
			result = testutil.Normalize(t, OwnersOf(lib.Item(asString(args[0]))))
		case "contents":
			folders, items := lib.ListContents(optString(args[0]))
			result = testutil.Normalize(t, map[string]any{"folders": ids(folders, func(f *Folder) string { return f.ID }), "items": ids(items, func(x *Item) string { return x.ID })})
		case "tree":
			set := lib.ItemIDsInFolderTree(asString(args[0]))
			list := []string{}
			for id := range set {
				list = append(list, id)
			}
			sort.Strings(list)
			result = testutil.Normalize(t, list)
		case "path":
			id := asString(args[0])
			var p []*Folder
			if p, err = lib.FolderPath(&id); err == nil {
				result = testutil.Normalize(t, ids(p, func(f *Folder) string { return f.ID }))
			}
		case "descendants":
			result = testutil.Normalize(t, lib.FolderAndDescendants(asString(args[0])))
		case "sync":
			var refs []SessionRef
			for _, a := range args[0].([]any) {
				m := a.(map[string]any)
				refs = append(refs, SessionRef{asString(m["id"]), asString(m["label"]), asString(m["createdAt"])})
			}
			err = lib.SyncSessions(refs)
		case "history":
			var hs []HistoryEntry
			for _, a := range args[0].([]any) {
				m := a.(map[string]any)
				hs = append(hs, HistoryEntry{asString(m["type"]), asString(m["key"]), asString(m["label"]), asString(m["at"])})
			}
			err = lib.ImportHistory(hs, now)
		default:
			t.Fatalf("unknown op %s", name)
		}

		step := v.Steps[i]
		if step.Error != nil {
			if err == nil || err.Error() != *step.Error {
				t.Errorf("step %d %v: error %v, want %q", i, raw, err, *step.Error)
			}
		} else if err != nil {
			t.Errorf("step %d %v: unexpected error %v", i, raw, err)
		} else if name == "tree" {
			want := []string{}
			for _, x := range step.Result.([]any) {
				want = append(want, x.(string))
			}
			sort.Strings(want)
			if !testutil.Equal(result, testutil.Normalize(t, want)) {
				t.Errorf("step %d tree: got %v want %v", i, result, want)
			}
		} else if !testutil.Equal(result, step.Result) {
			t.Errorf("step %d %v: result\n got  %v\n want %v", i, raw[0], result, step.Result)
		}
		if got := testutil.Normalize(t, lib); !testutil.Equal(got, step.State) {
			gj, _ := json.Marshal(got)
			wj, _ := json.Marshal(step.State)
			t.Fatalf("step %d %v: library state differs\n got  %.400s\n want %.400s", i, raw[0], gj, wj)
		}
	}
}

// TestParseMatchesJavaScript loads good and broken stored libraries and requires the same cleaned result.
func TestParseMatchesJavaScript(t *testing.T) {
	var v vectorFile
	testutil.Vectors(t, "library", &v)
	for i, p := range v.Parses {
		got := testutil.Normalize(t, Parse([]byte(p.Text)))
		if !testutil.Equal(got, p.Expected) {
			gj, _ := json.Marshal(got)
			wj, _ := json.Marshal(p.Expected)
			t.Errorf("parse %d (%.60q):\n got  %.300s\n want %.300s", i, p.Text, gj, wj)
		}
	}
}

// TestRoundTripAndLimits checks saving and loading, plus the hard limits that protect the library.
func TestRoundTripAndLimits(t *testing.T) {
	lib := New()
	now := time.Date(2026, 5, 5, 5, 5, 5, 0, time.UTC)
	if _, err := lib.UpsertItem(Upsert{Type: "gene", Key: "tp53", Label: "TP53", Aliases: []string{"p53"}}, now); err != nil {
		t.Fatal(err)
	}
	f, _ := lib.CreateFolder("Cancer", nil, now)
	_ = lib.AddToFolder("gene:TP53", f.ID)
	data, err := json.Marshal(lib)
	if err != nil {
		t.Fatal(err)
	}
	back := Parse(data)
	if !testutil.Equal(testutil.Normalize(t, back), testutil.Normalize(t, lib)) {
		t.Error("a saved library must load back identically")
	}
	if it := back.FindItemByOwner("gene:P53"); it == nil || it.ID != "gene:TP53" {
		t.Error("aliases must resolve to the canonical item")
	}

	// Depth limit: 8 levels are allowed, the 9th is refused.
	deep := New()
	var parent *string
	for level := 1; level <= MaxFolderDepth+1; level++ {
		nf, err := deep.CreateFolder("L"+string(rune('0'+level)), parent, now)
		if level <= MaxFolderDepth && err != nil {
			t.Fatalf("level %d should be allowed: %v", level, err)
		}
		if level > MaxFolderDepth {
			if err == nil {
				t.Fatal("the 9th level must be refused")
			}
			break
		}
		parent = &nf.ID
	}

	// Item limit.
	full := New()
	for i := 0; i < MaxItems; i++ {
		if _, err := full.UpsertItem(Upsert{Type: "pathway", Key: "R-HSA-" + string(rune('0'+i%10)) + strings.Repeat("x", i/10%5) + string(rune('a'+i/50%26)) + string(rune('a'+i/1300%26)) + string(rune('a'+i%26)), Label: "p"}, now); err != nil {
			t.Fatalf("item %d: %v", i, err)
		}
	}
	if len(full.Items()) != MaxItems {
		t.Fatalf("expected %d items, have %d", MaxItems, len(full.Items()))
	}
	if _, err := full.UpsertItem(Upsert{Type: "gene", Key: "NEWGENE", Label: "x"}, now); err == nil {
		t.Error("the library must refuse items beyond the limit")
	}
	if !slices.Contains([]string{"gene:TP53"}, OwnerID("gene", "tp53")) || !ValidOwner("pathway:R-HSA-1") || ValidOwner("bad:x") {
		t.Error("owner id helpers")
	}
}

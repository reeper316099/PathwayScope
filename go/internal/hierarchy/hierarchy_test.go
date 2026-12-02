package hierarchy

import (
	"slices"
	"testing"

	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

type vNode struct {
	StID        string   `json:"stId"`
	Name        string   `json:"name"`
	IsLowest    bool     `json:"isLowestLevel"`
	HasDiagram  bool     `json:"hasDiagram"`
	Size        *float64 `json:"size"`
	ParentStIDs []string `json:"parentStIds"`
	ChildStIDs  []string `json:"childStIds"`
	Type        string   `json:"type"`
}

type vSet struct {
	Raw           []Raw    `json:"raw"`
	Nodes         []vNode  `json:"nodes"`
	TopLevelStIDs []string `json:"topLevelStIds"`
	Queries       []struct {
		ID                          string
		Ancestors, Descendants, Top []string
		Paths, Paths2               [][]string
	}
	Missing struct {
		Ancestors, Top []string
		Paths          [][]string
	}
	Search []struct {
		Q     string
		Limit int
		IDs   []string
	}
	Expand []struct {
		M    []string
		Open []string
	}
	Flatten []struct {
		Expanded []string
		Only     []string
		Roots    []string
		Rows     []struct {
			Key, StID, Name       string
			Depth                 int
			HasChildren, Expanded bool
		} `json:"rows"`
	}
}

// TestHierarchyMatchesJavaScript builds the real Reactome fixture and a synthetic multi-parent graph, then compares every query.
func TestHierarchyMatchesJavaScript(t *testing.T) {
	var sets map[string]vSet
	testutil.Vectors(t, "hierarchy", &sets)
	for label, v := range sets {
		h := Build(v.Raw)
		if !slices.Equal(h.TopLevelStIDs, v.TopLevelStIDs) || len(h.Order) != len(v.Nodes) {
			t.Fatalf("%s: top level or node count differs", label)
		}
		for i, want := range v.Nodes {
			n := h.Nodes[h.Order[i]]
			got := vNode{n.StID, n.Name, n.IsLowest, n.HasDiagram, n.Size, n.ParentStIDs, n.ChildStIDs, n.Type}
			if got.StID != want.StID || got.Name != want.Name || got.IsLowest != want.IsLowest || got.HasDiagram != want.HasDiagram || got.Type != want.Type ||
				!slices.Equal(got.ParentStIDs, want.ParentStIDs) || !slices.Equal(got.ChildStIDs, want.ChildStIDs) || (got.Size == nil) != (want.Size == nil) || (got.Size != nil && *got.Size != *want.Size) {
				t.Errorf("%s node %d differs: %+v vs %+v", label, i, got, want)
			}
		}
		for _, q := range v.Queries {
			if !slices.Equal(h.Ancestors(q.ID), q.Ancestors) || !slices.Equal(h.Descendants(q.ID), q.Descendants) || !slices.Equal(h.TopLevelAncestors(q.ID), q.Top) {
				t.Errorf("%s %s: ancestors/descendants/top differ", label, q.ID)
			}
			if !slices.EqualFunc(h.PathsToTop(q.ID, 0), q.Paths, slices.Equal[[]string]) || !slices.EqualFunc(h.PathsToTop(q.ID, 1), q.Paths2, slices.Equal[[]string]) {
				t.Errorf("%s %s: paths differ", label, q.ID)
			}
		}
		if len(h.Ancestors("nope")) != 0 || len(h.TopLevelAncestors("nope")) != 0 || len(h.PathsToTop("nope", 0)) != 0 {
			t.Errorf("%s: unknown ids should give empty results", label)
		}
		for _, s := range v.Search {
			var ids []string
			for _, n := range h.SearchByName(s.Q, s.Limit) {
				ids = append(ids, n.StID)
			}
			if !slices.Equal(ids, s.IDs) {
				t.Errorf("%s search %q limit %d: got %v want %v", label, s.Q, s.Limit, ids, s.IDs)
			}
		}
		for _, e := range v.Expand {
			if got := h.ExpandToMatches(e.M); !slices.Equal(got, e.Open) {
				t.Errorf("%s expand %v: got %v want %v", label, e.M, got, e.Open)
			}
		}
		for n, f := range v.Flatten {
			expanded := map[string]bool{}
			for _, id := range f.Expanded {
				expanded[id] = true
			}
			opt := FlattenOptions{RootStIDs: f.Roots}
			if f.Only != nil {
				opt.OnlyStIDs = map[string]bool{}
				for _, id := range f.Only {
					opt.OnlyStIDs[id] = true
				}
			}
			rows := h.FlattenVisible(expanded, opt)
			if len(rows) != len(f.Rows) {
				t.Errorf("%s flatten %d: %d rows want %d", label, n, len(rows), len(f.Rows))
				continue
			}
			for i, r := range rows {
				w := f.Rows[i]
				if r.Key != w.Key || r.StID != w.StID || r.Name != w.Name || r.Depth != w.Depth || r.HasChildren != w.HasChildren || r.Expanded != w.Expanded {
					t.Errorf("%s flatten %d row %d: %+v want %+v", label, n, i, r, w)
					break
				}
			}
		}
	}
}

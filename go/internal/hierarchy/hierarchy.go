// Package hierarchy builds the pathway graph from Reactome's nested eventsHierarchy: ancestors, descendants, search and tree rows.
package hierarchy

import (
	"regexp"
	"sort"
	"strings"

	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
)

// maxPaths caps the number of root-to-node paths returned for one pathway.
const maxPaths = 20

// pathwayTypes are the event types shown in the pathway tree (everything else, such as Reaction, is not).
var pathwayTypes = map[string]bool{"TopLevelPathway": true, "Pathway": true, "CellLineagePath": true}

// Raw is one node of Reactome's nested eventsHierarchy JSON. TotalEntity is nil when absent.
type Raw struct {
	StID        string   `json:"stId"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Diagram     bool     `json:"diagram"`
	TotalEntity *float64 `json:"totalEntity"`
	Children    []Raw    `json:"children"`
}

// Node is one pathway. A pathway with several parents is ONE node with several parents (a DAG, not a tree).
type Node struct {
	StID        string
	Name        string
	IsLowest    bool // true when it has no sub-pathways
	HasDiagram  bool
	Size        *float64
	ParentStIDs []string
	ChildStIDs  []string
	Type        string
}

// Hierarchy is the whole pathway graph; Order keeps the order nodes were first seen (used for stable search results).
type Hierarchy struct {
	Nodes         map[string]*Node
	Order         []string
	TopLevelStIDs []string
}

type frame struct {
	raw    Raw
	parent *Node
}

// Build builds the hierarchy from the top-level nodes (iteratively, so very deep trees cannot overflow the stack).
func Build(rawTopLevel []Raw) *Hierarchy {
	h := &Hierarchy{Nodes: map[string]*Node{}}
	ensure := func(raw Raw) *Node {
		if n, ok := h.Nodes[raw.StID]; ok {
			return n
		}
		n := &Node{StID: raw.StID, Name: raw.Name, IsLowest: true, HasDiagram: raw.Diagram, Size: raw.TotalEntity, Type: raw.Type}
		h.Nodes[raw.StID] = n
		h.Order = append(h.Order, raw.StID)
		return n
	}
	var stack []frame
	for _, n := range rawTopLevel {
		if pathwayTypes[n.Type] {
			stack = append(stack, frame{n, nil})
		}
	}
	for i, j := 0, len(stack)-1; i < j; i, j = i+1, j-1 { // the stack pops from the end, so reverse to keep Reactome's order
		stack[i], stack[j] = stack[j], stack[i]
	}
	expanded := map[string]bool{}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		node := ensure(f.raw)
		if f.parent != nil {
			if !has(node.ParentStIDs, f.parent.StID) {
				node.ParentStIDs = append(node.ParentStIDs, f.parent.StID)
			}
			if !has(f.parent.ChildStIDs, node.StID) {
				f.parent.ChildStIDs = append(f.parent.ChildStIDs, node.StID)
			}
			f.parent.IsLowest = false
		} else if !has(h.TopLevelStIDs, node.StID) {
			h.TopLevelStIDs = append(h.TopLevelStIDs, node.StID)
		}
		if expanded[f.raw.StID] {
			continue // the same pathway reappears under other parents with identical children
		}
		expanded[f.raw.StID] = true
		var kids []Raw
		for _, c := range f.raw.Children {
			if pathwayTypes[c.Type] {
				kids = append(kids, c)
			}
		}
		for i := len(kids) - 1; i >= 0; i-- {
			stack = append(stack, frame{kids[i], node})
		}
	}
	return h
}

// has reports whether list contains value.
func has(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

// Node returns the pathway with this stId, or nil.
func (h *Hierarchy) Node(stID string) *Node { return h.Nodes[stID] }

// reach collects everything reachable from a start node through parents or children, in discovery order, cycle-safe.
func (h *Hierarchy) reach(stID string, parents bool) []string {
	next := func(id string) []string {
		n := h.Nodes[id]
		if n == nil {
			return nil
		}
		if parents {
			return n.ParentStIDs
		}
		return n.ChildStIDs
	}
	seen := map[string]bool{}
	var out []string
	queue := append([]string(nil), next(stID)...)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] || id == stID {
			continue
		}
		seen[id] = true
		out = append(out, id)
		queue = append(queue, next(id)...)
	}
	return out
}

// Ancestors returns every parent, grandparent, ... up to the top level, in discovery order.
func (h *Hierarchy) Ancestors(stID string) []string { return h.reach(stID, true) }

// Descendants returns every descendant pathway, in discovery order.
func (h *Hierarchy) Descendants(stID string) []string { return h.reach(stID, false) }

// PathsToTop returns every path from a top-level pathway down to this one (breadcrumbs); a multi-parent pathway has several.
func (h *Hierarchy) PathsToTop(stID string, limit int) [][]string {
	if limit <= 0 {
		limit = maxPaths
	}
	var paths [][]string
	var walk func(id string, trail []string, visiting map[string]bool)
	walk = func(id string, trail []string, visiting map[string]bool) {
		if len(paths) >= limit {
			return
		}
		node := h.Nodes[id]
		if node == nil {
			return
		}
		here := append([]string{id}, trail...)
		if len(node.ParentStIDs) == 0 {
			paths = append(paths, here)
			return
		}
		for _, parent := range node.ParentStIDs {
			if !visiting[parent] {
				next := map[string]bool{parent: true}
				for k := range visiting {
					next[k] = true
				}
				walk(parent, here, next)
			}
		}
	}
	walk(stID, nil, map[string]bool{stID: true})
	return paths
}

// TopLevelAncestors returns the top-level pathways a pathway belongs to (itself if it is top-level).
func (h *Hierarchy) TopLevelAncestors(stID string) []string {
	if h.Nodes[stID] == nil {
		return []string{}
	}
	anc := h.Ancestors(stID)
	if has(h.TopLevelStIDs, stID) && len(anc) == 0 {
		return []string{stID}
	}
	out := []string{}
	for _, id := range anc {
		if has(h.TopLevelStIDs, id) {
			out = append(out, id)
		}
	}
	return out
}

var (
	reSpaces = regexp.MustCompile(`[\s\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)
	reNonWrd = regexp.MustCompile(`\W+`)
)

// SearchByName finds pathways whose names contain every query word (case-insensitive); best matches first, then alphabetical.
func (h *Hierarchy) SearchByName(query string, limit int) []*Node {
	var words []string
	for _, w := range reSpaces.Split(strings.ToLower(query), -1) {
		if w != "" {
			words = append(words, w)
		}
	}
	if len(words) == 0 {
		return []*Node{}
	}
	type scored struct {
		node *Node
		rank int
	}
	var found []scored
	joined := strings.Join(words, " ")
	for _, id := range h.Order {
		node := h.Nodes[id]
		name := strings.ToLower(node.Name)
		all := true
		for _, w := range words {
			if !strings.Contains(name, w) {
				all = false
				break
			}
		}
		if !all {
			continue
		}
		rank := 3
		switch {
		case name == joined:
			rank = 0
		case strings.HasPrefix(name, words[0]):
			rank = 1
		case has(reNonWrd.Split(name, -1), words[0]):
			rank = 2
		}
		found = append(found, scored{node, rank})
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].rank != found[j].rank {
			return found[i].rank < found[j].rank
		}
		return jscompat.LocaleCompare(found[i].node.Name, found[j].node.Name) < 0
	})
	out := []*Node{}
	for i := 0; i < len(found) && i < limit; i++ {
		out = append(out, found[i].node)
	}
	return out
}

// ExpandToMatches returns the ids to expand so every match is visible in the tree (all ancestors of every match), in discovery order.
func (h *Hierarchy) ExpandToMatches(matchStIDs []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, id := range matchStIDs {
		for _, a := range h.Ancestors(id) {
			if !seen[a] {
				seen[a] = true
				out = append(out, a)
			}
		}
	}
	return out
}

// Row is one line of the flattened tree.
type Row struct {
	Key         string
	StID        string
	Name        string
	Depth       int
	HasChildren bool
	Expanded    bool
}

// FlattenOptions narrow the tree: RootStIDs (nil = the top level) and OnlyStIDs (nil = show everything).
type FlattenOptions struct {
	RootStIDs []string
	OnlyStIDs map[string]bool
}

// FlattenVisible flattens the tree into display rows honouring the expanded set; a multi-parent pathway shows under each parent.
func (h *Hierarchy) FlattenVisible(expanded map[string]bool, opt FlattenOptions) []Row {
	roots := opt.RootStIDs
	if roots == nil {
		roots = h.TopLevelStIDs
	}
	rows := []Row{}
	memo := map[string]bool{}
	var keeps func(id string) bool
	keeps = func(id string) bool {
		if opt.OnlyStIDs == nil {
			return true
		}
		if v, ok := memo[id]; ok {
			return v
		}
		memo[id] = false
		ok := opt.OnlyStIDs[id]
		if !ok {
			for _, c := range h.Nodes[id].ChildStIDs {
				if keeps(c) {
					ok = true
					break
				}
			}
		}
		memo[id] = ok
		return ok
	}
	var visit func(id string, depth int, pathKey string, trail map[string]bool)
	visit = func(id string, depth int, pathKey string, trail map[string]bool) {
		node := h.Nodes[id]
		if node == nil || trail[id] || !keeps(id) {
			return
		}
		var kids []string
		for _, c := range node.ChildStIDs {
			if keeps(c) {
				kids = append(kids, c)
			}
		}
		key := pathKey + "/" + id
		open := expanded[id]
		rows = append(rows, Row{key, id, node.Name, depth, len(kids) > 0, open && len(kids) > 0})
		if open {
			next := map[string]bool{id: true}
			for k := range trail {
				next[k] = true
			}
			for _, c := range kids {
				visit(c, depth+1, key, next)
			}
		}
	}
	for _, id := range roots {
		visit(id, 0, "", map[string]bool{})
	}
	return rows
}

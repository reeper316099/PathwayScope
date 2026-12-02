// Package network builds the gene <-> pathway bipartite graph (Cytoscape element format) plus a text-table fallback.
package network

import (
	"sort"
	"strings"

	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
	"github.com/reeper316099/PathwayScope/go/internal/model"
	"github.com/reeper316099/PathwayScope/go/internal/stats"
)

// DefaultTopN is how many pathways the graph shows by default.
const DefaultTopN = 10

// PathwayData is the data of a pathway node.
type PathwayData struct {
	ID           string  `json:"id"`
	StID         string  `json:"stId"`
	Label        string  `json:"label"`
	Type         string  `json:"type"`
	Significance string  `json:"significance"`
	Weight       float64 `json:"weight"`
}

// GeneData is the data of a gene node.
type GeneData struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Type   string `json:"type"`
	Degree int    `json:"degree"`
	Shared bool   `json:"shared"`
}

// PathwayNode wraps pathway data the way Cytoscape expects.
type PathwayNode struct {
	Data PathwayData `json:"data"`
}

// GeneNode wraps gene data the way Cytoscape expects.
type GeneNode struct {
	Data GeneData `json:"data"`
}

// EdgeData is one gene-to-pathway link.
type EdgeData struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Target string `json:"target"`
}

// Edge wraps edge data the way Cytoscape expects.
type Edge struct {
	Data EdgeData `json:"data"`
}

// Elements are the graph nodes (PathwayNode or GeneNode values) and edges.
type Elements struct {
	Nodes []any  `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// TableRow is the text fallback for one gene: how many shown pathways it is in, and which.
type TableRow struct {
	Gene         string   `json:"gene"`
	PathwayCount int      `json:"pathwayCount"`
	Pathways     []string `json:"pathways"`
}

// Stats counts what the graph contains.
type Stats struct {
	PathwayNodes int `json:"pathwayNodes"`
	GeneNodes    int `json:"geneNodes"`
	Edges        int `json:"edges"`
	SharedGenes  int `json:"sharedGenes"`
}

// Graph is the full result of Build.
type Graph struct {
	Elements             Elements   `json:"elements"`
	Table                []TableRow `json:"table"`
	PathwaysWithoutGenes []string   `json:"pathwaysWithoutGenes"`
	Stats                Stats      `json:"stats"`
}

type gene struct {
	id       string
	pathways []string
}

// Build makes graph data from the top N pathways. Rows whose found-gene list is not loaded yet are reported, never guessed.
func Build(rows []model.Row, topN int) Graph {
	top := append([]model.Row(nil), rows...)
	stats.SortRows(top)
	top = top[:min(len(top), max(0, topN))]

	var pathwayNodes []any
	var geneOrder []string
	genes := map[string]*gene{}
	edgeSeen := map[string]bool{}
	edges := []Edge{}
	without := []string{}

	for _, row := range top {
		weight, _ := stats.NegLog10(row.FDR)
		pathwayNodes = append(pathwayNodes, PathwayNode{PathwayData{"pw:" + row.StID, row.StID, row.Name, "pathway", row.Significance, weight}})
		if row.FoundIdentifiers == nil {
			without = append(without, row.StID)
			continue
		}
		for _, id := range row.FoundIdentifiers {
			key := strings.ToUpper(id)
			g := genes[key]
			if g == nil {
				g = &gene{id: id}
				genes[key] = g
				geneOrder = append(geneOrder, key)
			}
			if !contains(g.pathways, row.StID) {
				g.pathways = append(g.pathways, row.StID)
			}
			edgeKey := key + "|" + row.StID
			if edgeSeen[edgeKey] {
				continue
			}
			edgeSeen[edgeKey] = true
			edges = append(edges, Edge{EdgeData{"e:" + edgeKey, "gene:" + key, "pw:" + row.StID}})
		}
	}

	nodes := append([]any{}, pathwayNodes...)
	shared := 0
	for _, key := range geneOrder {
		g := genes[key]
		isShared := len(g.pathways) > 1
		if isShared {
			shared++
		}
		nodes = append(nodes, GeneNode{GeneData{"gene:" + key, g.id, "gene", len(g.pathways), isShared}})
	}
	nameByID := map[string]string{}
	for _, r := range top {
		nameByID[r.StID] = r.Name
	}
	table := []TableRow{}
	for _, key := range geneOrder {
		g := genes[key]
		names := make([]string, len(g.pathways))
		for i, id := range g.pathways {
			names[i] = nameByID[id]
		}
		table = append(table, TableRow{g.id, len(g.pathways), names})
	}
	sort.SliceStable(table, func(i, j int) bool {
		if table[i].PathwayCount != table[j].PathwayCount {
			return table[i].PathwayCount > table[j].PathwayCount
		}
		return jscompat.LocaleCompare(table[i].Gene, table[j].Gene) < 0
	})
	return Graph{
		Elements:             Elements{Nodes: nodes, Edges: edges},
		Table:                table,
		PathwaysWithoutGenes: without,
		Stats:                Stats{len(pathwayNodes), len(geneOrder), len(edges), shared},
	}
}

// contains reports whether list has value.
func contains(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

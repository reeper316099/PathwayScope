// Package bench holds the Phase 1 benchmarks: the same operations, on the same inputs, as tools/bench-js.mjs.
// Run:  node go/tools/bench-js.mjs /some/dir && BENCH_DIR=/some/dir go test -bench . -benchmem ./internal/bench
package bench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/export"
	"github.com/reeper316099/PathwayScope/go/internal/genelist"
	"github.com/reeper316099/PathwayScope/go/internal/hierarchy"
	"github.com/reeper316099/PathwayScope/go/internal/library"
	"github.com/reeper316099/PathwayScope/go/internal/model"
	"github.com/reeper316099/PathwayScope/go/internal/network"
	"github.com/reeper316099/PathwayScope/go/internal/stats"
)

type inputs struct {
	GeneText    string          `json:"geneText"`
	MessyText   string          `json:"messyText"`
	HierRaw     []hierarchy.Raw `json:"hierRaw"`
	Rows        []model.Row     `json:"rows"`
	CSVRows     []model.Row     `json:"csvRows"`
	Library     json.RawMessage `json:"library"`
	Entries     []library.Entry `json:"entries"`
	Pvals       []float64       `json:"pvals"`
	SessionText string          `json:"sessionText"`
	Session     model.Session   `json:"session"`
}

var (
	once sync.Once
	in   inputs
)

// load reads the shared inputs once (the benchmarks are skipped when BENCH_DIR is not set).
func load(b *testing.B) *inputs {
	dir := os.Getenv("BENCH_DIR")
	if dir == "" {
		b.Skip("set BENCH_DIR to the folder written by tools/bench-js.mjs")
	}
	once.Do(func() {
		data, err := os.ReadFile(filepath.Join(dir, "inputs.json"))
		if err == nil {
			err = json.Unmarshal(data, &in)
		}
		if err != nil {
			b.Fatal(err)
		}
	})
	b.ResetTimer()
	return &in
}

// BenchmarkParseGeneList5000 parses a 5,000-identifier list.
func BenchmarkParseGeneList5000(b *testing.B) {
	x := load(b)
	for i := 0; i < b.N; i++ {
		genelist.Parse(x.GeneText, genelist.MaxIdentifiers)
	}
}

// BenchmarkParseGeneListMessy20000 parses 20,000 quoted tokens.
func BenchmarkParseGeneListMessy20000(b *testing.B) {
	x := load(b)
	for i := 0; i < b.N; i++ {
		genelist.Parse(x.MessyText, 50000)
	}
}

// BenchmarkBuildHierarchy builds the pathway graph.
func BenchmarkBuildHierarchy(b *testing.B) {
	x := load(b)
	for i := 0; i < b.N; i++ {
		hierarchy.Build(x.HierRaw)
	}
}

// BenchmarkSearchByName searches all pathway names.
func BenchmarkSearchByName(b *testing.B) {
	x := load(b)
	h := hierarchy.Build(x.HierRaw)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.SearchByName("cell cycle", 50)
	}
}

// BenchmarkFlattenVisibleAllOpen flattens the whole tree with every node expanded.
func BenchmarkFlattenVisibleAllOpen(b *testing.B) {
	x := load(b)
	h := hierarchy.Build(x.HierRaw)
	open := map[string]bool{}
	for id := range h.Nodes {
		open[id] = true
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.FlattenVisible(open, hierarchy.FlattenOptions{})
	}
}

// BenchmarkBuildNetworkTop50 builds the gene-pathway graph for the 50 best of 500 rows.
func BenchmarkBuildNetworkTop50(b *testing.B) {
	x := load(b)
	for i := 0; i < b.N; i++ {
		network.Build(x.Rows, 50)
	}
}

// BenchmarkEnrichmentToCSV5000 writes 5,000 rows as CSV.
func BenchmarkEnrichmentToCSV5000(b *testing.B) {
	x := load(b)
	for i := 0; i < b.N; i++ {
		export.EnrichmentToCSV(x.CSVRows)
	}
}

// BenchmarkFormatPValue100000 formats 100,000 p-values (one op = all of them).
func BenchmarkFormatPValue100000(b *testing.B) {
	x := load(b)
	for i := 0; i < b.N; i++ {
		for _, p := range x.Pvals {
			stats.FormatPValue(p)
		}
	}
}

// BenchmarkComputeUsage works out per-item storage for 2,000 items and 30,000 cache entries.
func BenchmarkComputeUsage(b *testing.B) {
	x := load(b)
	lib := library.Parse(x.Library)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		lib.ComputeUsage(x.Entries, nil)
	}
}

// BenchmarkStorageBreakdown splits the same data into the four storage groups.
func BenchmarkStorageBreakdown(b *testing.B) {
	x := load(b)
	lib := library.Parse(x.Library)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		lib.StorageBreakdown(x.Entries, nil)
	}
}

// BenchmarkParseSession20000 parses and validates a 20,000-row session file.
func BenchmarkParseSession20000(b *testing.B) {
	x := load(b)
	for i := 0; i < b.N; i++ {
		if _, err := export.ParseSession(x.SessionText); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkSerializeSession20000 writes a 20,000-row session file.
func BenchmarkSerializeSession20000(b *testing.B) {
	x := load(b)
	for i := 0; i < b.N; i++ {
		if _, err := export.SerializeSession(x.Session, time.Unix(0, 0)); err != nil {
			b.Fatal(err)
		}
	}
}

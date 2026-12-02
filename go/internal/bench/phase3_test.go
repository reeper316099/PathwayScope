package bench

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reeper316099/PathwayScope/go/internal/api"
	"github.com/reeper316099/PathwayScope/go/internal/reactome"
)

// Phase 3 benchmarks: the same client work as tools/bench-p3-js.mjs on the same recorded responses (needs BENCH_P3_DIR).

type bodyGetter struct{ bodies map[string]string }

// Get answers by URL pattern with the recorded body (the network is replaced by this function).
func (g bodyGetter) Get(_ context.Context, r api.Request) (api.Reply, error) {
	u, name := r.URL, ""
	switch {
	case r.Method == "POST":
		name = "submit"
	case strings.Contains(u, "/search/query"):
		name = "search"
	case strings.Contains(u, "/data/query/"):
		name = "details"
	case strings.Contains(u, "/participants/"):
		name = "participants"
	case strings.Contains(u, "/mapping/"):
		name = "mapping"
	case strings.Contains(u, "eventsHierarchy"):
		name = "hierarchy"
	case strings.Contains(u, "database/info"):
		name = "info"
	case strings.Contains(u, "/notFound"):
		name = map[bool]string{true: "nf1", false: "nf2"}[strings.Contains(u, "page=1")]
	case strings.Contains(u, "/token/"):
		name = map[bool]string{true: "page1", false: "page2"}[strings.Contains(u, "page=1")]
		if strings.Contains(u, "page=3") {
			name = "page3"
		}
	}
	return api.Reply{Data: json.RawMessage(g.bodies[name])}, nil
}

// p3client loads the recorded bodies.
func p3client(b *testing.B) *reactome.Client {
	dir := os.Getenv("BENCH_P3_DIR")
	if dir == "" {
		b.Skip("set BENCH_P3_DIR to the folder written by tools/bench-p3-js.mjs")
	}
	data, err := os.ReadFile(filepath.Join(dir, "bodies.json"))
	if err != nil {
		b.Fatal(err)
	}
	var bodies map[string]string
	if err := json.Unmarshal(data, &bodies); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	return &reactome.Client{G: bodyGetter{bodies}}
}

// BenchmarkSearchGene1000 runs 1,000 gene searches on an 8 KB reply.
func BenchmarkSearchGene1000(b *testing.B) {
	c := p3client(b)
	for i := 0; i < b.N; i++ {
		for k := 0; k < 1000; k++ {
			if _, err := c.SearchGene(context.Background(), "TP53", reactome.Options{}); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// BenchmarkPathwayDetails1000 runs 1,000 pathway-detail lookups.
func BenchmarkPathwayDetails1000(b *testing.B) {
	c := p3client(b)
	for i := 0; i < b.N; i++ {
		for k := 0; k < 1000; k++ {
			if _, err := c.GetPathwayDetails(context.Background(), "R-HSA-69541", reactome.Options{}); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// BenchmarkParticipants500 runs 500 participant lookups on a 28 KB reply.
func BenchmarkParticipants500(b *testing.B) {
	c := p3client(b)
	for i := 0; i < b.N; i++ {
		for k := 0; k < 500; k++ {
			if _, err := c.GetParticipants(context.Background(), "R-HSA-69541", reactome.Options{}); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// BenchmarkLowestPathways500 runs 500 gene-to-pathway lookups on a 25 KB reply.
func BenchmarkLowestPathways500(b *testing.B) {
	c := p3client(b)
	for i := 0; i < b.N; i++ {
		for k := 0; k < 500; k++ {
			if _, err := c.GetLowestPathwaysForGene(context.Background(), "P04637", reactome.Options{}); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// BenchmarkGetHierarchy20 downloads (parses) and builds the pathway hierarchy 20 times.
func BenchmarkGetHierarchy20(b *testing.B) {
	c := p3client(b)
	for i := 0; i < b.N; i++ {
		for k := 0; k < 20; k++ {
			if _, err := c.GetHierarchy(context.Background(), reactome.Options{}); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// BenchmarkRunAnalysis50 runs 50 complete analyses (1,120 rows over 3 pages plus 537 unmapped identifiers).
func BenchmarkRunAnalysis50(b *testing.B) {
	c := p3client(b)
	for i := 0; i < b.N; i++ {
		for k := 0; k < 50; k++ {
			if _, err := c.RunAnalysis(context.Background(), []string{"TP53", "KRAS"}, reactome.DefaultParameters(), reactome.RunOptions{SessionID: "bench"}); err != nil {
				b.Fatal(err)
			}
		}
	}
}

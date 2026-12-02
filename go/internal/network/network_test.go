package network

import (
	"testing"

	"github.com/reeper316099/PathwayScope/go/internal/model"
	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

// TestBuildMatchesJavaScript compares the full graph (nodes, edges, table, stats) with the original for many row sets.
func TestBuildMatchesJavaScript(t *testing.T) {
	var cases []struct {
		Rows     []model.Row
		TopN     int
		Expected any
	}
	testutil.Vectors(t, "network", &cases)
	for n, c := range cases {
		got := testutil.Normalize(t, Build(c.Rows, c.TopN))
		if !testutil.Equal(got, c.Expected) {
			t.Errorf("case %d (topN %d, %d rows) differs from the JavaScript graph", n, c.TopN, len(c.Rows))
		}
	}
}

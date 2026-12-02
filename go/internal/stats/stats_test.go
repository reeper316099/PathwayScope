package stats

import (
	"testing"

	"github.com/reeper316099/PathwayScope/go/internal/model"
	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

type statsVectors struct {
	Pvalues []struct {
		P      float64
		Fmt    string
		Neg    *float64
		Bucket *string
	}
	Pairs []struct {
		A, B  float64
		Ratio *float64
		Found string
		Share string
	}
	Legend []struct{ Key, Label, Rule string }
}

// TestStatsMatchJavaScript replays hundreds of inputs through the original JavaScript and requires identical output.
func TestStatsMatchJavaScript(t *testing.T) {
	var v statsVectors
	testutil.Vectors(t, "stats", &v)
	for _, c := range v.Pvalues {
		if got := FormatPValue(c.P); got != c.Fmt {
			t.Errorf("FormatPValue(%v)=%q want %q", c.P, got, c.Fmt)
		}
		neg, ok := NegLog10(c.P)
		if (c.Neg == nil) == ok || (ok && !testutil.Equal(neg, *c.Neg)) {
			t.Errorf("NegLog10(%v)=%v,%v want %v", c.P, neg, ok, c.Neg)
		}
		b, ok := SignificanceBucket(c.P)
		if (c.Bucket == nil) == ok || (ok && b != *c.Bucket) {
			t.Errorf("SignificanceBucket(%v)=%q,%v want %v", c.P, b, ok, c.Bucket)
		}
	}
	for _, c := range v.Pairs {
		r, ok := FoundRatio(c.A, c.B)
		if (c.Ratio == nil) == ok || (ok && r != *c.Ratio) {
			t.Errorf("FoundRatio(%v,%v)=%v,%v want %v", c.A, c.B, r, ok, c.Ratio)
		}
		if got := FormatFoundTotal(c.A, c.B); got != c.Found {
			t.Errorf("FormatFoundTotal(%v,%v)=%q want %q", c.A, c.B, got, c.Found)
		}
		if got := FormatShare(c.A, c.B); got != c.Share {
			t.Errorf("FormatShare(%v,%v)=%q want %q", c.A, c.B, got, c.Share)
		}
	}
	for i, l := range Legend() {
		if l.Key != v.Legend[i].Key || l.Label != v.Legend[i].Label || l.Rule != v.Legend[i].Rule {
			t.Errorf("legend row %d = %+v want %+v", i, l, v.Legend[i])
		}
	}
}

// TestSortRowsMatchJavaScript checks the canonical row order (including locale-aware name ties).
func TestSortRowsMatchJavaScript(t *testing.T) {
	var cases []struct {
		Rows     []model.Row
		Expected []string
	}
	testutil.Vectors(t, "sortrows", &cases)
	for n, c := range cases {
		rows := append([]model.Row(nil), c.Rows...)
		SortRows(rows)
		for i, r := range rows {
			if r.StID != c.Expected[i] {
				t.Errorf("case %d position %d: got %s want %s", n, i, r.StID, c.Expected[i])
				break
			}
		}
	}
}

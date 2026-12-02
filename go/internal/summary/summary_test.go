package summary

import (
	"testing"

	"github.com/reeper316099/PathwayScope/go/internal/model"
	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

// TestInterpretationMatchesJavaScript compares every sentence with the original JavaScript for many sessions and cutoffs.
func TestInterpretationMatchesJavaScript(t *testing.T) {
	var cases []struct {
		Session  model.Session
		Cutoff   float64
		Expected []string
	}
	testutil.Vectors(t, "summary", &cases)
	for n, c := range cases {
		got := BuildInterpretation(c.Session, c.Cutoff)
		if len(got) != len(c.Expected) {
			t.Fatalf("case %d: %d lines, want %d", n, len(got), len(c.Expected))
		}
		for i := range got {
			if got[i] != c.Expected[i] {
				t.Errorf("case %d line %d:\n got  %q\n want %q", n, i, got[i], c.Expected[i])
			}
		}
	}
}

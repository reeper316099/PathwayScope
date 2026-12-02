package genelist

import (
	"slices"
	"testing"

	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

// TestParseMatchesJavaScript runs ~700 pasted lists (hand-made edge cases plus random messy ones) through both versions.
func TestParseMatchesJavaScript(t *testing.T) {
	var cases []struct {
		Text     string
		Max      int
		Expected struct {
			Identifiers       []string
			DuplicatesRemoved int
			Warnings          []string
			DetectedTypes     []TypeCount
			Ignored           []string
			HeaderRemoved     bool
			TooLarge          bool
		}
	}
	testutil.Vectors(t, "genelist", &cases)
	for n, c := range cases {
		got, want := Parse(c.Text, c.Max), c.Expected
		same := slices.Equal(got.Identifiers, want.Identifiers) && got.DuplicatesRemoved == want.DuplicatesRemoved &&
			slices.Equal(got.Warnings, want.Warnings) && slices.Equal(got.DetectedTypes, want.DetectedTypes) &&
			slices.Equal(got.Ignored, want.Ignored) && got.HeaderRemoved == want.HeaderRemoved && got.TooLarge == want.TooLarge
		if !same {
			t.Errorf("case %d (%.60q, max %d):\n got  %+v\n want %+v", n, c.Text, c.Max, got, want)
		}
	}
}

// TestDetectTypesMatchJavaScript checks identifier classification.
func TestDetectTypesMatchJavaScript(t *testing.T) {
	var cases []struct{ ID, Expected string }
	testutil.Vectors(t, "genelist-types", &cases)
	for _, c := range cases {
		if got := DetectIdentifierType(c.ID); got != c.Expected {
			t.Errorf("DetectIdentifierType(%q)=%q want %q", c.ID, got, c.Expected)
		}
	}
}

// TestFriendlyBehaviour spot-checks the documented behaviour without relying on the vectors.
func TestFriendlyBehaviour(t *testing.T) {
	r := Parse("Gene\ntp53\nTP53\nBRCA1", MaxIdentifiers)
	if !slices.Equal(r.Identifiers, []string{"tp53", "BRCA1"}) || r.DuplicatesRemoved != 1 || !r.HeaderRemoved {
		t.Errorf("unexpected result %+v", r)
	}
	if r := Parse("   ", MaxIdentifiers); len(r.Identifiers) != 0 || r.Warnings[0] != "No identifiers found." {
		t.Errorf("blank input: %+v", r)
	}
}

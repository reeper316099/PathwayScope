package reactome

import (
	"testing"

	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
	"github.com/reeper316099/PathwayScope/go/internal/jsonq"
	"github.com/reeper316099/PathwayScope/go/internal/model"
	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

type textVectors struct {
	StripHTML []struct {
		Input, Expected string
	} `json:"stripHtml"`
	Symbols []struct {
		Input    string
		Expected bool
	}
	ProteinName []struct {
		Input    any
		Expected *string
	} `json:"proteinName"`
	Background []struct {
		Input    any
		Expected *int
	}
	Tokens []struct {
		Input    any
		Expected bool
	}
	Mapping []struct {
		Input    model.Session
		Expected Mapping
	}
	Rows []struct {
		Input    map[string]any
		Expected model.Row
	}
	URI []struct {
		Input, Encoded, Form string
	}
	Decode []struct {
		Input    string
		OK       bool
		Expected string
	}
}

// TestTextHelpersMatchJavaScript checks HTML stripping, symbol checks, protein-name parsing, the background-size inference,
// token checks, mapping counts, row conversion and the URL encoders against the original JavaScript.
func TestTextHelpersMatchJavaScript(t *testing.T) {
	var v textVectors
	testutil.Vectors(t, "p3-text", &v)
	for _, c := range v.StripHTML {
		if got := StripHTML(c.Input); got != c.Expected {
			t.Errorf("StripHTML(%q)=%q want %q", c.Input, got, c.Expected)
		}
	}
	for _, c := range v.Symbols {
		if got := IsValidSymbolInput(c.Input); got != c.Expected {
			t.Errorf("IsValidSymbolInput(%q)=%v want %v", c.Input, got, c.Expected)
		}
	}
	for _, c := range v.ProteinName {
		got := ProteinNameFromDescription(jsonq.Of(c.Input))
		if (got == nil) != (c.Expected == nil) || (got != nil && *got != *c.Expected) {
			t.Errorf("ProteinNameFromDescription(%v)=%v want %v", c.Input, got, c.Expected)
		}
	}
	for _, c := range v.Background {
		got := DeriveBackgroundSize(jsonq.Of(c.Input))
		if (got == nil) != (c.Expected == nil) || (got != nil && *got != *c.Expected) {
			t.Errorf("DeriveBackgroundSize(%v)=%v want %v", c.Input, got, c.Expected)
		}
	}
	for _, c := range v.Tokens {
		s, _ := c.Input.(string)
		if got := IsWellFormedToken(s); got != c.Expected {
			t.Errorf("IsWellFormedToken(%v)=%v want %v", c.Input, got, c.Expected)
		}
	}
	for _, c := range v.Mapping {
		if got := SummarizeMapping(c.Input); got != c.Expected {
			t.Errorf("SummarizeMapping=%+v want %+v", got, c.Expected)
		}
	}
	for _, c := range v.Rows {
		got, err := toEnrichmentRow(jsonq.Of(c.Input))
		if err != nil || !testutil.Equal(testutil.Normalize(t, got), testutil.Normalize(t, c.Expected)) {
			t.Errorf("toEnrichmentRow(%v)=%+v (%v) want %+v", c.Input["stId"], got, err, c.Expected)
		}
	}
	for _, c := range v.URI {
		if got := jscompat.EncodeURIComponent(c.Input); got != c.Encoded {
			t.Errorf("EncodeURIComponent(%q)=%q want %q", c.Input, got, c.Encoded)
		}
		if got := jscompat.FormEncode(c.Input); got != c.Form {
			t.Errorf("FormEncode(%q)=%q want %q", c.Input, got, c.Form)
		}
	}
	for _, c := range v.Decode {
		got, ok := jscompat.DecodeURIComponent(c.Input)
		if ok != c.OK || (ok && got != c.Expected) {
			t.Errorf("DecodeURIComponent(%q)=%q,%v want %q,%v", c.Input, got, ok, c.Expected, c.OK)
		}
	}
}

// TestRowWithoutStatisticsIsAnError checks the one deliberate difference: a pathway whose statistics are missing is refused
// instead of being shown with made-up zeros that would look like a strong result.
func TestRowWithoutStatisticsIsAnError(t *testing.T) {
	for _, p := range []map[string]any{
		{"stId": "R-HSA-1", "name": "x"},
		{"stId": "R-HSA-1", "name": "x", "entities": map[string]any{"found": 1.0, "total": 10.0}},
		{"stId": "R-HSA-1", "name": "x", "entities": map[string]any{"found": 1.0, "total": 10.0, "pValue": "0.01", "fdr": 0.02}},
	} {
		if _, err := toEnrichmentRow(jsonq.Of(p)); err == nil {
			t.Errorf("expected an error for %v", p)
		}
	}
}

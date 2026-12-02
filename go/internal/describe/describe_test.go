package describe

import (
	"testing"

	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

// TestRequestMatchesJavaScript checks every label and kind against the original, including malformed URLs.
func TestRequestMatchesJavaScript(t *testing.T) {
	var cases []struct {
		Method, URL, Body string
		Expected          Result
	}
	testutil.Vectors(t, "describe", &cases)
	for _, c := range cases {
		if got := Request(c.Method, c.URL, c.Body); got != c.Expected {
			t.Errorf("Request(%s %q)=%+v want %+v", c.Method, c.URL, got, c.Expected)
		}
	}
	for _, k := range []string{"gene", "pathway", "analysis", "shared", "other"} {
		if !IsKind(k) {
			t.Errorf("%s should be a kind", k)
		}
	}
	if IsKind("nope") {
		t.Error("nope is not a kind")
	}
}

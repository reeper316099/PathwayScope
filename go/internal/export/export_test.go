package export

import (
	"errors"
	"testing"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/model"
	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

// TestCSVMatchesJavaScript checks cell escaping and whole tables against the original.
func TestCSVMatchesJavaScript(t *testing.T) {
	var cells []struct {
		Value    any
		Expected string
	}
	testutil.Vectors(t, "csvcells", &cells)
	for _, c := range cells {
		if got := CSVCell(c.Value); got != c.Expected {
			t.Errorf("CSVCell(%#v)=%q want %q", c.Value, got, c.Expected)
		}
	}
	var tables []struct {
		Rows     []model.Row
		Expected string
	}
	testutil.Vectors(t, "csv", &tables)
	for i, c := range tables {
		if got := EnrichmentToCSV(c.Rows); got != c.Expected {
			t.Errorf("table %d differs:\n got  %q\n want %q", i, got, c.Expected)
		}
	}
}

// TestParseSessionMatchesJavaScript checks that valid files parse to the same data and invalid ones fail with the same message.
func TestParseSessionMatchesJavaScript(t *testing.T) {
	var cases []struct {
		Text     string
		OK       bool
		Expected any
		Error    string
	}
	testutil.Vectors(t, "sessions", &cases)
	for n, c := range cases {
		got, err := ParseSession(c.Text)
		if c.OK {
			if err != nil {
				t.Errorf("case %d: unexpected error %v", n, err)
			} else if !testutil.Equal(testutil.Normalize(t, got), c.Expected) {
				t.Errorf("case %d: parsed data differs from JavaScript", n)
			}
			continue
		}
		var se *SessionError
		if !errors.As(err, &se) || se.Message != c.Error {
			t.Errorf("case %d (%.50q): error %v want %q", n, c.Text, err, c.Error)
		}
	}
}

// TestSerializeSessionMatchesJavaScript requires byte-identical session files.
func TestSerializeSessionMatchesJavaScript(t *testing.T) {
	var cases []struct {
		Session  model.Session
		Expected string
	}
	testutil.Vectors(t, "serialize", &cases)
	now := time.Date(2026, 11, 4, 5, 46, 23, 123_000_000, time.UTC)
	for n, c := range cases {
		got, err := SerializeSession(c.Session, now)
		if err != nil || got != c.Expected {
			t.Errorf("case %d differs (err %v):\n got  %.200q\n want %.200q", n, err, got, c.Expected)
		}
	}
}

// TestSessionRoundTrip saves and reloads a session and gets the same data back.
func TestSessionRoundTrip(t *testing.T) {
	var cases []struct {
		Session  model.Session
		Expected string
	}
	testutil.Vectors(t, "serialize", &cases)
	text, _ := SerializeSession(cases[0].Session, time.Now())
	back, err := ParseSession(text)
	if err != nil || !testutil.Equal(testutil.Normalize(t, back), testutil.Normalize(t, cases[0].Session)) {
		t.Fatalf("round trip failed: %v", err)
	}
}

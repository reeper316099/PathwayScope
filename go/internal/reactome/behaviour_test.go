package reactome

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/api"
	"github.com/reeper316099/PathwayScope/go/internal/model"
)

// recorder is a Getter that records every request and answers from a function.
type recorder struct {
	mu   sync.Mutex
	reqs []api.Request
	fn   func(api.Request) (string, error)
}

// Get records the request and returns the canned answer.
func (r *recorder) Get(_ context.Context, req api.Request) (api.Reply, error) {
	r.mu.Lock()
	r.reqs = append(r.reqs, req)
	r.mu.Unlock()
	body, err := r.fn(req)
	if err != nil {
		return api.Reply{}, err
	}
	return api.Reply{Data: json.RawMessage(body)}, nil
}

// std answers the analysis endpoints with a tiny valid result.
func std(req api.Request) (string, error) {
	switch {
	case req.Method == "POST":
		return `{"summary":{"token":"MjAyNjExMDQwMzQ0MzBfNTM4NQ%3D%3D"},"pathwaysFound":1}`, nil
	case strings.Contains(req.URL, "/notFound"):
		return `[]`, nil
	case strings.Contains(req.URL, "/token/"):
		return `{"pathwaysFound":1,"pathways":[{"stId":"R-HSA-1","name":"P","entities":{"found":1,"total":10,"ratio":0.5,"pValue":0.01,"fdr":0.02}}]}`, nil
	case strings.Contains(req.URL, "database/info"):
		return `{"releaseNumber":98}`, nil
	}
	return "", &api.HTTPError{Kind: "http", Status: 404, Message: "HTTP 404"}
}

// TestAnalysisRequestsCarryTheSessionOwnerAndTimeouts checks that every request of an analysis is tagged with analysis:<id> (merged
// with caller owners, no duplicates), that the submit and result calls get the 60 s timeout, and that progress is reported.
func TestAnalysisRequestsCarryTheSessionOwnerAndTimeouts(t *testing.T) {
	rec := &recorder{fn: std}
	c := &Client{G: rec, Now: func() time.Time { return time.Unix(0, 0) }}
	var progress []string
	s, err := c.RunAnalysis(context.Background(), []string{"TP53", "KRAS"}, DefaultParameters(),
		RunOptions{SessionID: "sess-1", Owners: []string{"gene:TP53", "analysis:sess-1"}, OnProgress: func(m string) { progress = append(progress, m) }})
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "sess-1" || s.CreatedAt != "1970-01-01T00:00:00.000Z" || len(s.Rows) != 1 || s.DataVersion == nil || *s.DataVersion != "98" {
		t.Fatalf("session: %+v", s)
	}
	if len(progress) != 2 || progress[0] != "Submitting 2 identifiers to Reactome…" || progress[1] != "Downloading pathway results…" {
		t.Fatalf("progress: %v", progress)
	}
	for _, r := range rec.reqs {
		if len(r.Owners) != 2 || r.Owners[0] != "gene:TP53" || r.Owners[1] != "analysis:sess-1" {
			t.Errorf("owners for %s: %v", r.URL, r.Owners)
		}
		wantTimeout := strings.Contains(r.URL, "/identifiers/") || strings.Contains(r.URL, "?pageSize=500&page=1&sortBy")
		if wantTimeout && r.Timeout != 60*time.Second {
			t.Errorf("%s should have a 60 s timeout, has %v", r.URL, r.Timeout)
		}
		if r.Method == "POST" {
			if r.Body == nil || !strings.HasPrefix(*r.Body, "#PathwayScope\nTP53\nKRAS") || r.Headers["Content-Type"] != "text/plain" || r.TTLSeconds != api.AnalysisTTL {
				t.Errorf("POST request: %+v", r)
			}
		}
	}

	// Without an explicit session id, the owner tag uses the generated id.
	rec2 := &recorder{fn: std}
	c2 := &Client{G: rec2, NewID: func() string { return "generated" }}
	if _, err := c2.RunAnalysis(context.Background(), []string{"A"}, DefaultParameters(), RunOptions{}); err != nil {
		t.Fatal(err)
	}
	if o := rec2.reqs[0].Owners; len(o) != 1 || o[0] != "analysis:generated" {
		t.Fatalf("owners: %v", o)
	}
}

// TestGeneratedIDsAreUUIDs checks the default id generator.
func TestGeneratedIDsAreUUIDs(t *testing.T) {
	a, b := newID(), newID()
	if a == b || len(a) != 36 || a[14] != '4' || strings.Count(a, "-") != 4 {
		t.Fatalf("ids: %s %s", a, b)
	}
}

// TestPagingStopsAtTheSafetyLimit checks that a server that always returns full pages cannot loop forever.
func TestPagingStopsAtTheSafetyLimit(t *testing.T) {
	page := func() string {
		var rows []string
		for i := 0; i < 500; i++ {
			rows = append(rows, `{"stId":"R-HSA-1","name":"P","entities":{"found":1,"total":10,"ratio":0.5,"pValue":0.01,"fdr":0.02}}`)
		}
		return `{"pathwaysFound":1000000,"pathways":[` + strings.Join(rows, ",") + `]}`
	}()
	rec := &recorder{fn: func(api.Request) (string, error) { return page, nil }}
	c := &Client{G: rec}
	res, err := c.FetchAllResults(context.Background(), "MjAyNjExMDQwMzQ0MzBfNTM4NQ==", DefaultParameters(), Options{})
	if err != nil || len(rec.reqs) != 50 || len(res.Rows) != 25000 {
		t.Fatalf("requests %d rows %d err %v", len(rec.reqs), len(res.Rows), err)
	}
	rec2 := &recorder{fn: func(api.Request) (string, error) {
		return `[` + strings.TrimSuffix(strings.Repeat(`{"id":"x"},`, 500), ",") + `]`, nil
	}}
	ids, err := (&Client{G: rec2}).FetchUnmapped(context.Background(), "tok", Options{})
	if err != nil || len(rec2.reqs) != 50 || len(ids) != 25000 {
		t.Fatalf("unmapped: requests %d ids %d err %v", len(rec2.reqs), len(ids), err)
	}
}

// TestOtherErrorsAreNotTurnedIntoExpiredTokens checks that only a 404 means "expired".
func TestOtherErrorsAreNotTurnedIntoExpiredTokens(t *testing.T) {
	c := &Client{G: &recorder{fn: func(api.Request) (string, error) {
		return "", &api.HTTPError{Kind: "http", Status: 500, Message: "HTTP 500"}
	}}}
	_, err := c.FetchAllResults(context.Background(), "MjAyNjExMDQwMzQ0MzBfNTM4NQ==", DefaultParameters(), Options{})
	var he *api.HTTPError
	if !errors.As(err, &he) || he.Status != 500 {
		t.Fatalf("expected the HTTP 500 to pass through, got %v", err)
	}
	if _, err = c.FetchFoundDetails(context.Background(), "MjAyNjExMDQwMzQ0MzBfNTM4NQ==", "R-HSA-1", Options{}); !errors.As(err, &he) {
		t.Fatalf("got %v", err)
	}
}

// TestDiagramAndHierarchyTimeouts checks the 60 s timeouts for the two large downloads and the overlay TTL.
func TestDiagramAndHierarchyTimeouts(t *testing.T) {
	rec := &recorder{fn: func(r api.Request) (string, error) {
		if strings.Contains(r.URL, ".svg") {
			return `"<svg/>"`, nil
		}
		return `[]`, nil
	}}
	c := &Client{G: rec}
	_, _ = c.GetHierarchy(context.Background(), Options{})
	_, _ = c.GetDiagramSVG(context.Background(), "R-HSA-69541", "", Options{})
	_, _ = c.GetDiagramSVG(context.Background(), "R-HSA-69541", "TOK=", Options{})
	for _, r := range rec.reqs {
		if r.Timeout != 60*time.Second {
			t.Errorf("%s timeout %v", r.URL, r.Timeout)
		}
	}
	if rec.reqs[1].TTLSeconds != api.ContentTTL || rec.reqs[2].TTLSeconds != api.AnalysisTTL {
		t.Errorf("diagram TTLs: %d, %d", rec.reqs[1].TTLSeconds, rec.reqs[2].TTLSeconds)
	}
	if _, err := (&Client{G: &recorder{fn: func(api.Request) (string, error) { return `{"not":"a list"}`, nil }}}).GetHierarchy(context.Background(), Options{}); err == nil {
		t.Error("a hierarchy reply that is not a list must be an error")
	}
}

// TestParallelCancelsSiblingsOnFirstError checks that the first failure cancels the other running calls.
func TestParallelCancelsSiblingsOnFirstError(t *testing.T) {
	boom := errors.New("boom")
	var cancelled bool
	err := parallel(context.Background(),
		func(ctx context.Context) error { return boom },
		func(ctx context.Context) error {
			select {
			case <-ctx.Done():
				cancelled = true
			case <-time.After(2 * time.Second):
			}
			return ctx.Err()
		},
	)
	if err != boom || !cancelled {
		t.Fatalf("err=%v cancelled=%v", err, cancelled)
	}
}

// TestQuerySetReplacesExistingKeys checks the URLSearchParams-like builder.
func TestQuerySetReplacesExistingKeys(t *testing.T) {
	q := api.Query{{"a", "1"}, {"b", "x y"}}.Set("a", "2").Set("c", "&")
	if q.String() != "a=2&b=x+y&c=%26" {
		t.Fatalf("query: %s", q.String())
	}
}

// TestRefreshTreatsTimeoutAsOfflineButOtherErrorsAsErrors checks the offline rule for stored sessions.
func TestRefreshTreatsTimeoutAsOfflineButOtherErrorsAsErrors(t *testing.T) {
	token := "MjAyNjExMDQwMzQ0MzBfNTM4NQ=="
	s := DefaultSessionForTest(token)
	for _, kind := range []string{"timeout", "network"} {
		c := &Client{G: &recorder{fn: func(api.Request) (string, error) { return "", &api.HTTPError{Kind: kind, Message: "x"} }}}
		r, err := c.RefreshSessionIfExpired(context.Background(), s, Options{})
		if err != nil || !r.Offline || r.Rerun {
			t.Errorf("%s: %+v %v", kind, r, err)
		}
	}
	c := &Client{G: &recorder{fn: func(api.Request) (string, error) { return "", &api.HTTPError{Kind: "blocked", Message: "x"} }}}
	if _, err := c.RefreshSessionIfExpired(context.Background(), s, Options{}); err == nil {
		t.Error("a blocked request must be reported, not treated as offline")
	}
}

// DefaultSessionForTest builds a stored session with a token.
func DefaultSessionForTest(token string) model.Session {
	return model.Session{ID: "s", CreatedAt: "2026-01-01T00:00:00.000Z", InputIdentifiers: []string{"A"}, Parameters: DefaultParameters(), ReactomeToken: &token}
}

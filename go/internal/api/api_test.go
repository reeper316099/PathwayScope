package api

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/diskcache"
	"github.com/reeper316099/PathwayScope/go/internal/fetch"
	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

// newGetter builds a Getter on a local TLS server whose handler is given.
func newGetter(t *testing.T, h http.HandlerFunc) (*FetcherGetter, *diskcache.DiskCache) {
	t.Helper()
	srv := testutil.NewTLSServer(t, h, "reactome.org")
	cache := diskcache.New(filepath.Join(t.TempDir(), "c"))
	f := fetch.New(cache)
	f.Client = srv.Client
	noSleep := func(ctx context.Context, d time.Duration) error { return ctx.Err() }
	f.Sleep = noSleep
	f.Limiter = &fetch.Limiter{Intervals: map[string]time.Duration{"reactome.org": 0}, Now: time.Now, Sleep: noSleep}
	return NewGetter(f), cache
}

// TestErrorKinds checks how fetch failures become the kinds the UI switches on.
func TestErrorKinds(t *testing.T) {
	g, _ := newGetter(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/nf":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"reason":"gone"}`))
		case "/slow":
			select {
			case <-r.Context().Done():
			case <-time.After(3 * time.Second):
			}
		}
	})
	ctx := context.Background()
	var he *HTTPError

	_, err := g.Get(ctx, Request{URL: "https://reactome.org/nf"})
	if !errors.As(err, &he) || he.Kind != "http" || he.Status != 404 || he.Message != "HTTP 404" || string(he.Data) != `{"reason":"gone"}` || !he.IsNotFound() {
		t.Fatalf("404: %+v", he)
	}
	_, err = g.Get(ctx, Request{URL: "https://reactome.org/slow", Timeout: 100 * time.Millisecond})
	if !errors.As(err, &he) || he.Kind != "timeout" {
		t.Fatalf("timeout: %v", err)
	}
	_, err = g.Get(ctx, Request{URL: "https://evil.example/x"})
	if !errors.As(err, &he) || he.Kind != "blocked" || he.Message != "Host not allowlisted: evil.example" {
		t.Fatalf("blocked: %v", err)
	}
	_, err = g.Get(ctx, Request{URL: "https://reactome.org/x", Method: "DELETE"})
	if !errors.As(err, &he) || he.Kind != "blocked" || he.Message != "Only GET and POST are supported." {
		t.Fatalf("method: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = g.Get(cancelled, Request{URL: "https://reactome.org/nf"})
	if !errors.As(err, &he) || he.Kind != "aborted" {
		t.Fatalf("aborted: %v", err)
	}
}

// TestLabelsAndOwnersReachTheCache checks that the label and kind come from the request (as the JavaScript adapter did) and that
// owners and TTL are stored with the cached response.
func TestLabelsAndOwnersReachTheCache(t *testing.T) {
	g, cache := newGetter(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	u := "https://reactome.org/ContentService/data/query/R-HSA-69541"
	if _, err := g.Get(context.Background(), Request{URL: u, TTLSeconds: ContentTTL, Owners: []string{"pathway:R-HSA-69541"}}); err != nil {
		t.Fatal(err)
	}
	list := cache.List()
	if len(list) != 1 || list[0].Label != "Pathway details: R-HSA-69541" || list[0].Kind != "pathway" || len(list[0].Owners) != 1 {
		t.Fatalf("cache entry: %+v", list)
	}
	reply, err := g.Get(context.Background(), Request{URL: u, TTLSeconds: ContentTTL})
	if err != nil || !reply.FromCache {
		t.Fatalf("second call: %+v %v", reply, err)
	}
}

// TestJSONOnTextReply checks that a non-JSON reply (SVG) comes back as a JSON string value.
func TestJSONOnTextReply(t *testing.T) {
	g, _ := newGetter(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte("<svg/>"))
	})
	v, _, err := JSON(context.Background(), g, Request{URL: "https://reactome.org/x.svg"})
	if s, ok := v.Str(); err != nil || !ok || s != "<svg/>" {
		t.Fatalf("%v %v", s, err)
	}
}

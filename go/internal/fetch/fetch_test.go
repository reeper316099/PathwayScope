package fetch

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/allowlist"
	"github.com/reeper316099/PathwayScope/go/internal/diskcache"
	"github.com/reeper316099/PathwayScope/go/internal/testutil"
	"github.com/reeper316099/PathwayScope/go/internal/validate"
)

// rig is a Fetcher wired to a local TLS server, a fake clock and a recorder of requested sleeps.
type rig struct {
	f      *Fetcher
	srv    *testutil.TLSServer
	now    atomic.Int64 // milliseconds
	mu     sync.Mutex
	sleeps []time.Duration
	hits   atomic.Int64
}

// newRig builds a rig whose server runs handler; the clock starts at 1,000,000 ms and sleeping only records the request.
func newRig(t *testing.T, handler http.HandlerFunc) *rig {
	t.Helper()
	r := &rig{}
	r.now.Store(1_000_000)
	r.srv = testutil.NewTLSServer(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.hits.Add(1)
		handler(w, req)
	}), "reactome.org", "rest.uniprot.org", "eutils.ncbi.nlm.nih.gov", "evil.example")
	sleep := func(ctx context.Context, d time.Duration) error {
		r.mu.Lock()
		r.sleeps = append(r.sleeps, d)
		r.mu.Unlock()
		return ctx.Err()
	}
	lim := &Limiter{Intervals: map[string]time.Duration{"reactome.org": 0, "rest.uniprot.org": 0, "eutils.ncbi.nlm.nih.gov": 0}, Now: func() time.Time { return time.UnixMilli(r.now.Load()) }, Sleep: sleep}
	r.f = &Fetcher{
		Client: r.srv.Client, Cache: diskcache.New(filepath.Join(t.TempDir(), "cache")), Limiter: lim, Limits: allowlist.DefaultLimits,
		Hosts: allowlist.FetchHosts, Now: func() time.Time { return time.UnixMilli(r.now.Load()) }, Sleep: sleep, UserAgent: "test-agent",
	}
	return r
}

// req validates a request like the real app does before fetching.
func req(t *testing.T, url string, opts map[string]any) *validate.Request {
	t.Helper()
	r, err := validate.FetchRequest(url, opts, allowlist.DefaultLimits)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	return r
}

// jsonReply writes a JSON body.
func jsonReply(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

const base = "https://reactome.org/ContentService/data/database/info"

// TestFreshNetworkThenCacheHit checks the basic pipeline: network, write to cache with label/kind/owners, then served from cache.
func TestFreshNetworkThenCacheHit(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, q *http.Request) {
		if q.Header.Get("User-Agent") != "test-agent" || q.Header.Get("Accept") != "application/json" || q.Host != "reactome.org" {
			t.Errorf("unexpected request: host=%s ua=%s accept=%s", q.Host, q.Header.Get("User-Agent"), q.Header.Get("Accept"))
		}
		jsonReply(w, 200, `{"version": 96,  "name":"Reactome"}`)
	})
	opts := map[string]any{"cacheTtlSeconds": 60.0, "label": "Release info", "kind": "shared", "owners": []any{"gene:TP53"}, "headers": map[string]any{"accept": "application/json"}}
	res := r.f.Do(context.Background(), req(t, base, opts))
	if !res.OK || res.FromCache || res.Status != 200 || string(res.Data) != `{"version":96,"name":"Reactome"}` || res.CachedAt != nil {
		t.Fatalf("first call: %+v data=%s", res, res.Data)
	}
	res2 := r.f.Do(context.Background(), req(t, base, opts))
	if !res2.OK || !res2.FromCache || res2.Stale || res.CachedAt != nil && false || r.hits.Load() != 1 {
		t.Fatalf("second call must come from the cache: %+v hits=%d", res2, r.hits.Load())
	}
	list := r.f.Cache.List()
	if len(list) != 1 || list[0].Label != "Release info" || list[0].Kind != "shared" || list[0].Owners[0] != "gene:TP53" {
		t.Fatalf("cache listing: %+v", list)
	}
	js, _ := json.Marshal(res2)
	var m map[string]any
	_ = json.Unmarshal(js, &m)
	if m["ok"] != true || m["fromCache"] != true || m["stale"] != false || m["cachedAt"] != float64(1_000_000) {
		t.Fatalf("JSON shape for the page: %s", js)
	}
}

// TestTTLExpiryRefetchesAndPinKeepsSnapshot checks that an expired entry is refetched, but a pinned one is served however old.
func TestTTLExpiryRefetchesAndPinKeepsSnapshot(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request) { jsonReply(w, 200, `{"n":1}`) })
	opts := map[string]any{"cacheTtlSeconds": 10.0, "owners": []any{"gene:TP53"}}
	r.f.Do(context.Background(), req(t, base, opts))
	r.now.Add(5_000)
	if res := r.f.Do(context.Background(), req(t, base, opts)); !res.FromCache {
		t.Fatal("5 s old entry with 10 s TTL must be fresh")
	}
	r.now.Add(60_000)
	if res := r.f.Do(context.Background(), req(t, base, opts)); res.FromCache || r.hits.Load() != 2 {
		t.Fatalf("expired entry must be refetched: %+v hits=%d", res, r.hits.Load())
	}
	if err := r.f.Cache.SetPinned("gene:TP53", true); err != nil {
		t.Fatal(err)
	}
	r.now.Add(400 * 24 * 3600 * 1000)
	res := r.f.Do(context.Background(), req(t, base, opts))
	if !res.OK || !res.FromCache || res.Stale || r.hits.Load() != 2 {
		t.Fatalf("pinned entry must be served from the cache 400 days later without a request: %+v hits=%d", res, r.hits.Load())
	}
}

// TestStaleFallbackWhenOffline checks that an expired copy is served (marked stale) when the network fails.
func TestStaleFallbackWhenOffline(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request) { jsonReply(w, 200, `{"n":1}`) })
	opts := map[string]any{"cacheTtlSeconds": 10.0}
	r.f.Do(context.Background(), req(t, base, opts))
	r.srv.Server.Close()
	r.now.Add(3_600_000)
	res := r.f.Do(context.Background(), req(t, base, opts))
	if !res.OK || !res.FromCache || !res.Stale || res.Status != 200 {
		t.Fatalf("expected stale fallback: %+v", res)
	}
	other := r.f.Do(context.Background(), req(t, "https://reactome.org/ContentService/other", map[string]any{"cacheTtlSeconds": 10.0}))
	if other.OK || other.Code != "network" || other.Err == "" {
		t.Fatalf("no cached copy: expected a network error, got %+v", other)
	}
	js, _ := json.Marshal(other)
	if !strings.Contains(string(js), `"code":"network"`) || strings.Contains(string(js), `"status"`) {
		t.Fatalf("error JSON shape: %s", js)
	}
}

// TestHTTPErrorsAreNotCachedAndKeepBody checks 404 handling.
func TestHTTPErrorsAreNotCachedAndKeepBody(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request) { jsonReply(w, 404, `{"reason":"not found"}`) })
	res := r.f.Do(context.Background(), req(t, base, map[string]any{"cacheTtlSeconds": 60.0}))
	if res.OK || res.Status != 404 || res.Err != "HTTP 404" || string(res.Data) != `{"reason":"not found"}` || len(r.f.Cache.List()) != 0 {
		t.Fatalf("%+v list=%v", res, r.f.Cache.List())
	}
}

// TestRetryRules checks: GET retries once on 429 (2.5 s) and 5xx (0.8 s) and on a dropped connection; POST is never repeated.
func TestRetryRules(t *testing.T) {
	var n atomic.Int64
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request) {
		if n.Add(1) == 1 {
			jsonReply(w, 429, `{}`)
			return
		}
		jsonReply(w, 200, `{"ok":true}`)
	})
	res := r.f.Do(context.Background(), req(t, base, nil))
	if !res.OK || r.hits.Load() != 2 || len(r.sleeps) != 1 || r.sleeps[0] != 2500*time.Millisecond {
		t.Fatalf("429 retry: %+v hits=%d sleeps=%v", res, r.hits.Load(), r.sleeps)
	}

	r2 := newRig(t, func(w http.ResponseWriter, _ *http.Request) { jsonReply(w, 503, `{}`) })
	res = r2.f.Do(context.Background(), req(t, base, nil))
	if res.OK || res.Status != 503 || r2.hits.Load() != 2 || r2.sleeps[0] != 800*time.Millisecond {
		t.Fatalf("5xx retry then give up: %+v hits=%d sleeps=%v", res, r2.hits.Load(), r2.sleeps)
	}

	r3 := newRig(t, func(w http.ResponseWriter, _ *http.Request) { jsonReply(w, 429, `{}`) })
	post := req(t, "https://reactome.org/AnalysisService/identifiers/projection", map[string]any{"method": "POST", "body": "TP53"})
	res = r3.f.Do(context.Background(), post)
	if res.OK || res.Status != 429 || r3.hits.Load() != 1 || len(r3.sleeps) != 0 {
		t.Fatalf("POST must not be retried: %+v hits=%d", res, r3.hits.Load())
	}

	var drops atomic.Int64
	r4 := newRig(t, func(w http.ResponseWriter, _ *http.Request) {
		if drops.Add(1) == 1 {
			hj, _ := w.(http.Hijacker)
			c, _, _ := hj.Hijack()
			_ = c.Close()
			return
		}
		jsonReply(w, 200, `{"fine":1}`)
	})
	if res = r4.f.Do(context.Background(), req(t, base, nil)); !res.OK || r4.hits.Load() != 2 {
		t.Fatalf("dropped connection must be retried once for GET: %+v hits=%d", res, r4.hits.Load())
	}
}

// TestPostSendsBodyAndHeaders checks the Analysis Service submission path.
func TestPostSendsBodyAndHeaders(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, q *http.Request) {
		b, _ := io.ReadAll(q.Body)
		if q.Method != "POST" || (string(b) != "TP53\nBRCA1" && string(b) != "OTHER") || q.Header.Get("Content-Type") != "text/plain" || q.URL.Path != "/AnalysisService/identifiers/projection" {
			t.Errorf("bad POST: %s %s %q %s", q.Method, q.URL.Path, b, q.Header.Get("Content-Type"))
		}
		jsonReply(w, 200, `{"summary":{"token":"abc"}}`)
	})
	res := r.f.Do(context.Background(), req(t, "https://reactome.org/AnalysisService/identifiers/projection",
		map[string]any{"method": "POST", "body": "TP53\nBRCA1", "headers": map[string]any{"content-type": "text/plain"}, "cacheTtlSeconds": 3600.0}))
	if !res.OK || string(res.Data) != `{"summary":{"token":"abc"}}` {
		t.Fatalf("%+v", res)
	}
	again := r.f.Do(context.Background(), req(t, "https://reactome.org/AnalysisService/identifiers/projection",
		map[string]any{"method": "POST", "body": "TP53\nBRCA1", "headers": map[string]any{"content-type": "text/plain"}, "cacheTtlSeconds": 3600.0}))
	other := r.f.Do(context.Background(), req(t, "https://reactome.org/AnalysisService/identifiers/projection",
		map[string]any{"method": "POST", "body": "OTHER", "headers": map[string]any{"content-type": "text/plain"}, "cacheTtlSeconds": 3600.0}))
	if !again.FromCache || other.FromCache {
		t.Fatalf("identical POSTs share a cache entry, different bodies do not: again=%v other=%v", again.FromCache, other.FromCache)
	}
}

// TestRedirects checks relative and absolute redirects, the allowlist check on every hop, and the hop limit.
func TestRedirects(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/a":
			http.Redirect(w, q, "/b", 302)
		case "/b":
			http.Redirect(w, q, "https://rest.uniprot.org/c", 301)
		case "/c":
			jsonReply(w, 200, `{"arrived":"`+q.Host+`"}`)
		case "/evil":
			http.Redirect(w, q, "https://evil.example/steal", 302)
		case "/plain":
			http.Redirect(w, q, "http://reactome.org/x", 302)
		case "/multi":
			w.Header().Set("Location", "/c-local")
			w.WriteHeader(300)
		case "/c-local":
			jsonReply(w, 200, `{"followed":true}`)
		case "/loop":
			http.Redirect(w, q, "/loop", 302)
		case "/steal":
			t.Error("the blocked host must never be contacted")
		}
	})
	res := r.f.Do(context.Background(), req(t, "https://reactome.org/a", nil))
	if !res.OK || string(res.Data) != `{"arrived":"rest.uniprot.org"}` {
		t.Fatalf("redirect chain: %+v %s", res, res.Data)
	}
	if multi := r.f.Do(context.Background(), req(t, "https://reactome.org/multi", nil)); !multi.OK || string(multi.Data) != `{"followed":true}` {
		t.Fatalf("a 300 response with a Location must be followed: %+v", multi)
	}
	for path, want := range map[string]string{"/evil": "host-not-allowed", "/plain": "host-not-allowed", "/loop": "too-many-redirects"} {
		r.hits.Store(0)
		res = r.f.Do(context.Background(), req(t, "https://reactome.org"+path, nil))
		if res.OK || res.Code != want {
			t.Errorf("%s: %+v want code %s", path, res, want)
		}
	}
}

// TestResponseTooLargeIsNotRetried checks the size cap.
func TestResponseTooLargeIsNotRetried(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request) { jsonReply(w, 200, `"`+strings.Repeat("x", 3000)+`"`) })
	r.f.Limits.MaxResponseBytes = 1000
	res := r.f.Do(context.Background(), req(t, base, nil))
	if res.OK || res.Code != "response-too-large" || r.hits.Load() != 1 {
		t.Fatalf("%+v hits=%d", res, r.hits.Load())
	}
	r.f.Limits.MaxResponseBytes = 4000
	if res = r.f.Do(context.Background(), req(t, base, nil)); !res.OK {
		t.Fatalf("a response under the cap must pass: %+v", res)
	}
}

// TestTimeout checks that a slow server ends in the timeout code (and a GET is retried once).
func TestTimeout(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, q *http.Request) {
		select {
		case <-q.Context().Done():
		case <-time.After(3 * time.Second):
		}
	})
	start := time.Now()
	res := r.f.Do(context.Background(), req(t, base, map[string]any{"timeoutMs": 150.0}))
	if res.OK || res.Code != "timeout" || res.Err != "Request timed out." || r.hits.Load() != 2 {
		t.Fatalf("%+v hits=%d", res, r.hits.Load())
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("the timeout did not cut the request short")
	}
}

// TestContentHandling checks JSON, invalid JSON with a JSON type, and plain text.
func TestContentHandling(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/json":
			jsonReply(w, 200, "{ \"a\" : [1, 2] }")
		case "/bad":
			jsonReply(w, 200, "{not json")
		case "/text":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, "hello \"world\"\n<svg/>")
		case "/utf8":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte{'o', 'k', 0xff, 0xfe})
		}
	})
	for path, want := range map[string]string{"/json": `{"a":[1,2]}`, "/bad": `"{not json"`, "/text": `"hello \"world\"\n<svg/>"`, "/utf8": "\"ok��\""} {
		res := r.f.Do(context.Background(), req(t, "https://reactome.org"+path, map[string]any{"cacheTtlSeconds": 60.0}))
		if !res.OK || string(res.Data) != want {
			t.Errorf("%s: got %s want %s", path, res.Data, want)
		}
		if again := r.f.Do(context.Background(), req(t, "https://reactome.org"+path, map[string]any{"cacheTtlSeconds": 60.0})); string(again.Data) != want || !again.FromCache {
			t.Errorf("%s from cache: %s", path, again.Data)
		}
	}
}

// TestOwnersAddedOnCacheHit checks that a second item reusing a cached response becomes one of its owners.
func TestOwnersAddedOnCacheHit(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request) { jsonReply(w, 200, `{}`) })
	r.f.Do(context.Background(), req(t, base, map[string]any{"cacheTtlSeconds": 60.0, "owners": []any{"gene:TP53"}}))
	r.f.Do(context.Background(), req(t, base, map[string]any{"cacheTtlSeconds": 60.0, "owners": []any{"pathway:R-HSA-1"}}))
	if o := r.f.Cache.List()[0].Owners; len(o) != 2 || o[0] != "gene:TP53" || o[1] != "pathway:R-HSA-1" {
		t.Fatalf("owners: %v", o)
	}
	if r.hits.Load() != 1 {
		t.Fatal("the second call must not hit the network")
	}
}

// TestNoCacheWhenTTLZero checks that requests without a TTL are never stored.
func TestNoCacheWhenTTLZero(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, _ *http.Request) { jsonReply(w, 200, `{}`) })
	r.f.Do(context.Background(), req(t, base, nil))
	r.f.Do(context.Background(), req(t, base, nil))
	if len(r.f.Cache.List()) != 0 || r.hits.Load() != 2 {
		t.Fatalf("list=%v hits=%d", r.f.Cache.List(), r.hits.Load())
	}
}

// TestConcurrentRequests runs many requests at once (use -race): results must be right and the cache consistent.
func TestConcurrentRequests(t *testing.T) {
	r := newRig(t, func(w http.ResponseWriter, q *http.Request) { jsonReply(w, 200, `{"path":"`+q.URL.Path+`"}`) })
	var wg sync.WaitGroup
	for i := 0; i < 60; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			path := "/p" + string(rune('a'+i%6))
			res := r.f.Do(context.Background(), req(t, "https://reactome.org"+path, map[string]any{"cacheTtlSeconds": 60.0, "owners": []any{"gene:G" + string(rune('A'+i%4))}}))
			if !res.OK || string(res.Data) != `{"path":"`+path+`"}` {
				t.Errorf("%s: %+v %s", path, res, res.Data)
			}
		}(i)
	}
	wg.Wait()
	if n := len(r.f.Cache.List()); n != 6 {
		t.Fatalf("expected 6 cached entries, got %d", n)
	}
}

// TestLimiterSpacesCallsPerHost checks the per-host gaps with a fake clock.
func TestLimiterSpacesCallsPerHost(t *testing.T) {
	var now atomic.Int64
	now.Store(1_000_000)
	var mu sync.Mutex
	var slept []time.Duration
	l := &Limiter{
		Intervals: map[string]time.Duration{"reactome.org": 150 * time.Millisecond, "eutils.ncbi.nlm.nih.gov": 350 * time.Millisecond},
		Now:       func() time.Time { return time.UnixMilli(now.Load()) },
		Sleep: func(_ context.Context, d time.Duration) error {
			mu.Lock()
			slept = append(slept, d)
			mu.Unlock()
			return nil
		},
	}
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		_ = l.Wait(ctx, "reactome.org")
	}
	if len(slept) != 2 || slept[0] != 150*time.Millisecond || slept[1] != 300*time.Millisecond {
		t.Fatalf("same host calls must be spaced: %v", slept)
	}
	slept = nil
	_ = l.Wait(ctx, "eutils.ncbi.nlm.nih.gov")
	_ = l.Wait(ctx, "unknown.example")
	_ = l.Wait(ctx, "unknown.example")
	if len(slept) != 1 || slept[0] != allowlist.DefaultInterval {
		t.Fatalf("other hosts are independent and unknown hosts use the default gap: %v", slept)
	}
	now.Add(10_000)
	slept = nil
	_ = l.Wait(ctx, "reactome.org")
	if len(slept) != 0 {
		t.Fatalf("no wait after the gap has passed: %v", slept)
	}

	// Many goroutines at once must each get a distinct slot.
	slept = nil
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = l.Wait(ctx, "rest.uniprot.org") }()
	}
	wg.Wait()
	seen := map[time.Duration]bool{}
	for _, d := range slept {
		if seen[d] {
			t.Fatalf("two goroutines were given the same slot: %v", d)
		}
		seen[d] = true
	}
	if len(slept) != 19 {
		t.Fatalf("19 of 20 callers should wait, got %d", len(slept))
	}
}

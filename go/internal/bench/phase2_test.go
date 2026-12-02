package bench

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/allowlist"
	"github.com/reeper316099/PathwayScope/go/internal/diskcache"
	"github.com/reeper316099/PathwayScope/go/internal/fetch"
	"github.com/reeper316099/PathwayScope/go/internal/testutil"
	"github.com/reeper316099/PathwayScope/go/internal/validate"
)

// Phase 2 benchmarks: the same work as tools/bench-p2-js.mjs (no BENCH_DIR needed; everything runs against a local server).

var body5k = `{"id":1,"pad":"` + strings.Repeat("x", 5000) + `"}`

// BenchmarkValidateFetchRequest120x100 validates 120 URL/option combinations 100 times (12,000 calls).
func BenchmarkValidateFetchRequest120x100(b *testing.B) {
	var cases []struct {
		URL     string
		Options any
	}
	testutil.Vectors(b, "p2-options", &cases)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for r := 0; r < 100; r++ {
			for _, c := range cases {
				_, _ = validate.FetchRequest(c.URL, c.Options, allowlist.DefaultLimits)
			}
		}
	}
}

// BenchmarkCacheKey10000 computes 10,000 cache keys for a 5 KB POST body.
func BenchmarkCacheKey10000(b *testing.B) {
	post := strings.Repeat("TP53\nBRCA1\n", 450)
	for i := 0; i < b.N; i++ {
		for k := 0; k < 10000; k++ {
			diskcache.CacheKey("POST", "https://reactome.org/AnalysisService/identifiers/projection?x="+strconv.Itoa(k), post)
		}
	}
}

// diskKeys returns n cache keys.
func diskKeys(n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = diskcache.CacheKey("GET", "https://reactome.org/x"+strconv.Itoa(i), "")
	}
	return keys
}

// fill writes n 5 KB entries with descriptions.
func fill(b *testing.B, c *diskcache.DiskCache, keys []string) {
	for i, k := range keys {
		lbl := "L" + strconv.Itoa(i)
		d := json.RawMessage(`{"id":` + strconv.Itoa(i) + `,"pad":"` + strings.Repeat("x", 5000) + `"}`)
		if err := c.Write(k, diskcache.Entry{CachedAt: float64(1000 + i), Status: 200, Data: d}, &diskcache.WriteMeta{Label: &lbl, Kind: "gene", Owners: []string{"gene:G" + strconv.Itoa(i%50)}}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkDiskWrite2000 writes 2,000 entries of about 5 KB with their description files.
func BenchmarkDiskWrite2000(b *testing.B) {
	keys := diskKeys(2000)
	for i := 0; i < b.N; i++ {
		c := diskcache.New(filepath.Join(b.TempDir(), "c"))
		fill(b, c, keys)
	}
}

// BenchmarkDiskRead2000 reads 2,000 entries.
func BenchmarkDiskRead2000(b *testing.B) {
	keys := diskKeys(2000)
	c := diskcache.New(filepath.Join(b.TempDir(), "c"))
	fill(b, c, keys)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, k := range keys {
			if c.Read(k) == nil {
				b.Fatal("missing")
			}
		}
	}
}

// BenchmarkDiskReadWarm2000 reads 2,000 entries after one untimed pass (what the JavaScript benchmark measures, because it
// warms up first). The cold first pass of freshly written files is much slower on macOS; see the Phase 2 report.
func BenchmarkDiskReadWarm2000(b *testing.B) {
	keys := diskKeys(2000)
	c := diskcache.New(filepath.Join(b.TempDir(), "c"))
	fill(b, c, keys)
	for _, k := range keys {
		c.Read(k)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, k := range keys {
			if c.Read(k) == nil {
				b.Fatal("missing")
			}
		}
	}
}

// BenchmarkDiskList2000 lists 2,000 entries from their description files.
func BenchmarkDiskList2000(b *testing.B) {
	c := diskcache.New(filepath.Join(b.TempDir(), "c"))
	fill(b, c, diskKeys(2000))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(c.List()) != 2000 {
			b.Fatal("count")
		}
	}
}

// BenchmarkDiskRemoveOwner removes one owner (40 of 2,000 entries) and writes them back.
func BenchmarkDiskRemoveOwner(b *testing.B) {
	keys := diskKeys(2000)
	c := diskcache.New(filepath.Join(b.TempDir(), "c"))
	fill(b, c, keys)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c2 := diskcache.New(c.Dir)
		if _, _, err := c2.RemoveOwner("gene:G7"); err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		for j := 7; j < 2000; j += 50 {
			lbl := "L" + strconv.Itoa(j)
			_ = c.Write(keys[j], diskcache.Entry{CachedAt: float64(1000 + j), Status: 200, Data: json.RawMessage(`{"id":` + strconv.Itoa(j) + `,"pad":"` + strings.Repeat("x", 5000) + `"}`)}, &diskcache.WriteMeta{Label: &lbl, Kind: "gene", Owners: []string{"gene:G7"}})
		}
		b.StartTimer()
	}
}

// fetchRig builds a fetcher on a local TLS server with keep-alive connections (like Node's fetch) and no rate-limit waits.
func fetchRig(b *testing.B) *fetch.Fetcher {
	srv := testutil.NewTLSServer(b, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body5k))
	}), "reactome.org")
	tr := srv.Client.Transport.(*http.Transport)
	tr.DisableKeepAlives = false
	tr.MaxIdleConnsPerHost = 32
	f := fetch.New(diskcache.New(filepath.Join(b.TempDir(), "c")))
	f.Client = srv.Client
	f.Limiter = &fetch.Limiter{Intervals: map[string]time.Duration{"reactome.org": 0}, Now: time.Now, Sleep: func(context.Context, time.Duration) error { return nil }}
	return f
}

// mkReq validates a request for URL number i.
func mkReq(b *testing.B, i, ttl int) *validate.Request {
	r, err := validate.FetchRequest("https://reactome.org/ContentService/data/x"+strconv.Itoa(i), map[string]any{"cacheTtlSeconds": float64(ttl), "label": "L", "kind": "gene", "owners": []any{"gene:TP53"}}, allowlist.DefaultLimits)
	if err != nil {
		b.Fatal(err)
	}
	return r
}

// BenchmarkFetchNetwork300Sequential makes 300 uncached requests one after another.
func BenchmarkFetchNetwork300Sequential(b *testing.B) {
	f := fetchRig(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for k := 0; k < 300; k++ {
			if r := f.Do(context.Background(), mkReq(b, k, 0)); !r.OK {
				b.Fatal(r.Err)
			}
		}
	}
}

// BenchmarkFetchNetwork300Batches20 makes 300 uncached requests in batches of 20 at once.
func BenchmarkFetchNetwork300Batches20(b *testing.B) {
	f := fetchRig(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for batch := 0; batch < 300; batch += 20 {
			var wg sync.WaitGroup
			for k := 0; k < 20; k++ {
				wg.Add(1)
				go func(k int) {
					defer wg.Done()
					if r := f.Do(context.Background(), mkReq(b, batch+k, 0)); !r.OK {
						b.Error(r.Err)
					}
				}(k)
			}
			wg.Wait()
		}
	}
}

// BenchmarkFetchCacheHits300 serves 300 fresh cache hits.
func BenchmarkFetchCacheHits300(b *testing.B) {
	f := fetchRig(b)
	for k := 0; k < 300; k++ {
		f.Do(context.Background(), mkReq(b, k, 3600))
	}
	_ = os.Getpid()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for k := 0; k < 300; k++ {
			if r := f.Do(context.Background(), mkReq(b, k, 3600)); !r.FromCache {
				b.Fatal("not from cache")
			}
		}
	}
}

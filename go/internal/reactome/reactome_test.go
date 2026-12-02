package reactome

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/allowlist"
	"github.com/reeper316099/PathwayScope/go/internal/api"
	"github.com/reeper316099/PathwayScope/go/internal/diskcache"
	"github.com/reeper316099/PathwayScope/go/internal/fetch"
	"github.com/reeper316099/PathwayScope/go/internal/geneinfo"
	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
	"github.com/reeper316099/PathwayScope/go/internal/model"
	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

type route struct {
	Method string `json:"method"`
	URL    string `json:"url"`
	Body   string `json:"body"`
	Status int    `json:"status"`
	Type   string `json:"type"`
}

type observed struct {
	Method string  `json:"method"`
	URL    string  `json:"url"`
	Body   *string `json:"body"`
}

type scenario struct {
	Name    string  `json:"name"`
	Routes  []route `json:"routes"`
	Results []struct {
		Call  []any `json:"call"`
		OK    bool  `json:"ok"`
		Value any   `json:"value"`
		Error *struct {
			Name    string  `json:"name"`
			Message string  `json:"message"`
			Kind    *string `json:"kind"`
			Status  *int    `json:"status"`
		} `json:"error"`
	} `json:"results"`
	Requests []observed `json:"requests"`
}

type vectorFile struct {
	Bodies    map[string]string        `json:"bodies"`
	Sessions  map[string]model.Session `json:"sessions"`
	Scenarios []scenario               `json:"scenarios"`
	FixedNow  string                   `json:"fixedNow"`
}

// errView converts a Go error to the (name, message, kind, status) the JavaScript vectors record.
func errView(err error) map[string]any {
	v := map[string]any{"name": "Error", "message": err.Error(), "kind": nil, "status": nil}
	switch e := err.(type) {
	case *api.HTTPError:
		v["name"], v["kind"] = "HttpError", e.Kind
		if e.Status != 0 {
			v["status"] = float64(e.Status)
		}
	case *api.ArgError:
		v["name"] = "RangeError"
	case TokenExpiredError:
		v["name"] = "TokenExpiredError"
	}
	return v
}

// str reads a string argument.
func str(a []any, i int) string {
	if i >= len(a) {
		return ""
	}
	s, _ := a[i].(string)
	return s
}

// params builds analysis parameters from a JSON object, on top of the defaults.
func params(a any) model.Parameters {
	p := DefaultParameters()
	m, _ := a.(map[string]any)
	if v, ok := m["projectToHuman"].(bool); ok {
		p.ProjectToHuman = v
	}
	if v, ok := m["includeInteractors"].(bool); ok {
		p.IncludeInteractors = v
	}
	if v, ok := m["includeDisease"].(bool); ok {
		p.IncludeDisease = v
	}
	if v, ok := m["minSize"].(float64); ok {
		n := int(v)
		p.MinSize = &n
	}
	if v, ok := m["maxSize"].(float64); ok {
		n := int(v)
		p.MaxSize = &n
	}
	return p
}

// strList converts a JSON array of strings.
func strList(a any) []string {
	out := []string{}
	for _, x := range a.([]any) {
		out = append(out, x.(string))
	}
	return out
}

// TestClientsMatchJavaScript replays 20 scenarios (about 70 calls) through the original JavaScript clients and pipeline and through
// the Go ones, against real recorded responses on a local TLS server, and requires the same results, the same errors and the same
// requests (URLs, methods and bodies) in both.
func TestClientsMatchJavaScript(t *testing.T) {
	var vf vectorFile
	testutil.Vectors(t, "p3-scenarios", &vf)
	fixed, _ := time.Parse(time.RFC3339Nano, vf.FixedNow)
	for _, sc := range vf.Scenarios {
		sc := sc
		t.Run(sc.Name, func(t *testing.T) {
			table := map[string]route{}
			for _, r := range sc.Routes {
				table[r.Method+" "+r.URL] = r
			}
			var mu sync.Mutex
			var seen []observed
			srv := testutil.NewTLSServer(t, http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				b, _ := io.ReadAll(q.Body)
				o := observed{Method: q.Method, URL: "https://" + q.Host + q.RequestURI}
				if len(b) > 0 || q.Method == "POST" {
					s := string(b)
					o.Body = &s
				}
				mu.Lock()
				seen = append(seen, o)
				mu.Unlock()
				r, ok := table[o.Method+" "+o.URL]
				if !ok { // the JavaScript stub threw "fetch failed": drop the connection
					hj, _ := w.(http.Hijacker)
					c, _, _ := hj.Hijack()
					_ = c.Close()
					return
				}
				body := r.Body
				if b, ok := vf.Bodies[r.Body]; ok {
					body = b
				}
				w.Header().Set("Content-Type", r.Type)
				w.WriteHeader(r.Status)
				_, _ = io.WriteString(w, body)
			}), "reactome.org", "rest.uniprot.org", "eutils.ncbi.nlm.nih.gov")
			noSleep := func(ctx context.Context, d time.Duration) error { return ctx.Err() }
			f := fetch.New(diskcache.New(filepath.Join(t.TempDir(), "cache")))
			f.Client = srv.Client
			f.Sleep = noSleep
			f.Limiter = &fetch.Limiter{Intervals: map[string]time.Duration{"reactome.org": 0, "rest.uniprot.org": 0, "eutils.ncbi.nlm.nih.gov": 0}, Now: time.Now, Sleep: noSleep}
			g := api.NewGetter(f)
			c := &Client{G: g, Now: func() time.Time { return fixed }, NewID: func() string { return "unused" }}
			ctx := context.Background()
			o := Options{}

			for _, want := range sc.Results {
				call := want.Call
				name := call[0].(string)
				var value any
				var err error
				switch name {
				case "searchGene":
					value, err = c.SearchGene(ctx, str(call, 1), o)
				case "getLowestPathwaysForGene":
					value, err = c.GetLowestPathwaysForGene(ctx, str(call, 1), o)
				case "getPathwayDetails":
					value, err = c.GetPathwayDetails(ctx, str(call, 1), o)
				case "getParticipants":
					value, err = c.GetParticipants(ctx, str(call, 1), o)
				case "getHierarchy":
					h, e := c.GetHierarchy(ctx, o)
					err = e
					if e == nil {
						nodes := []any{}
						for _, id := range h.Order {
							n := h.Nodes[id]
							nodes = append(nodes, map[string]any{"stId": n.StID, "name": n.Name, "summary": nil, "isLowestLevel": n.IsLowest, "hasDiagram": n.HasDiagram, "size": n.Size, "parentStIds": nonNil(n.ParentStIDs), "childStIds": nonNil(n.ChildStIDs), "type": n.Type})
						}
						value = map[string]any{"nodes": nodes, "topLevelStIds": nonNil(h.TopLevelStIDs)}
					}
				case "getDiagramSvg":
					token := ""
					if len(call) > 2 {
						token, _ = call[2].(map[string]any)["token"].(string)
					}
					value, err = c.GetDiagramSVG(ctx, str(call, 1), token, o)
				case "getInteractors":
					size := 0
					if len(call) > 2 {
						if m, ok := call[2].(map[string]any); ok {
							if v, ok := m["pageSize"].(float64); ok {
								size = int(v)
							}
						}
					}
					value, err = c.GetInteractors(ctx, str(call, 1), size, o)
				case "getDatabaseInfo":
					value, err = c.GetDatabaseInfo(ctx, o)
				case "getExampleGeneList":
					value, err = c.GetExampleGeneList(ctx, str(call, 1), o)
				case "getProteinInfo":
					value, err = geneinfo.GetProteinInfo(ctx, g, str(call, 1), nil)
				case "getClinvarPathogenicCount":
					value, err = geneinfo.GetClinvarPathogenicCount(ctx, g, str(call, 1), nil)
				case "submitAnalysis":
					s, e := c.SubmitAnalysis(ctx, strList(call[1]), params(call[2]), o)
					err = e
					if e == nil {
						value = map[string]any{"token": s.Token, "pathwaysFound": s.PathwaysFound}
					}
				case "fetchAllResults":
					r, e := c.FetchAllResults(ctx, str(call, 1), params(call[2]), o)
					err = e
					if e == nil {
						value = map[string]any{"rows": r.Rows, "pathwaysFound": r.PathwaysFound, "sample": r.Sample.OrNull()}
					}
				case "fetchUnmapped":
					value, err = c.FetchUnmapped(ctx, str(call, 1), o)
				case "fetchFoundDetails":
					value, err = c.FetchFoundDetails(ctx, str(call, 1), str(call, 2), o)
				case "fetchFoundIdentifiers":
					value, err = c.FetchFoundIdentifiers(ctx, str(call, 1), str(call, 2), o)
				case "runAnalysis":
					value, err = c.RunAnalysis(ctx, strList(call[1]), params(call[2]), RunOptions{SessionID: "fixed-session-id"})
				case "refreshSessionIfExpired":
					value, err = c.RefreshSessionIfExpired(ctx, vf.Sessions[str(call, 1)], o)
				default:
					t.Fatalf("unknown call %s", name)
				}
				label := name + " " + strings.TrimSpace(strings.Join(argText(call[1:]), " "))
				if want.OK {
					if err != nil {
						t.Errorf("%s: unexpected error %v", label, err)
						continue
					}
					if !testutil.Equal(testutil.Normalize(t, value), want.Value) {
						gj, _ := json.Marshal(testutil.Normalize(t, value))
						wj, _ := json.Marshal(want.Value)
						t.Errorf("%s: result differs\n got  %.500s\n want %.500s", label, gj, wj)
					}
					continue
				}
				if err == nil {
					t.Errorf("%s: expected error %q, got success", label, want.Error.Message)
					continue
				}
				got := errView(err)
				wantKind := any(nil)
				if want.Error.Kind != nil {
					wantKind = *want.Error.Kind
				}
				wantStatus := any(nil)
				if want.Error.Status != nil {
					wantStatus = float64(*want.Error.Status)
				}
				if got["name"] != want.Error.Name || got["message"] != want.Error.Message || got["kind"] != wantKind || got["status"] != wantStatus {
					t.Errorf("%s: error %v, want %+v", label, got, *want.Error)
				}
			}

			// The same requests must have been made (order may differ because some calls run in parallel).
			sortReq := func(r []observed) {
				sort.SliceStable(r, func(i, j int) bool {
					return jscompat.LocaleCompare(r[i].Method+r[i].URL, r[j].Method+r[j].URL) < 0
				})
			}
			mu.Lock()
			defer mu.Unlock()
			sortReq(seen)
			sortReq(sc.Requests)
			anyFailed := false
			for _, r := range sc.Results {
				anyFailed = anyFailed || !r.OK
			}
			if anyFailed && len(seen) > len(sc.Requests) {
				// When a call fails, requests that were already in flight in parallel may or may not have started (timing); every
				// request the JavaScript made must still have been made by Go.
				seen = subsetOf(seen, sc.Requests)
			}
			if len(seen) != len(sc.Requests) {
				t.Fatalf("%d requests made, JavaScript made %d:\n got  %v\n want %v", len(seen), len(sc.Requests), seen, sc.Requests)
			}
			for i := range seen {
				gb, wb := "", ""
				if seen[i].Body != nil {
					gb = *seen[i].Body
				}
				if sc.Requests[i].Body != nil {
					wb = *sc.Requests[i].Body
				}
				if seen[i].Method != sc.Requests[i].Method || seen[i].URL != sc.Requests[i].URL || gb != wb {
					t.Errorf("request %d differs:\n got  %s %s %q\n want %s %s %q", i, seen[i].Method, seen[i].URL, gb, sc.Requests[i].Method, sc.Requests[i].URL, wb)
				}
			}
			_ = allowlist.DefaultLimits
		})
	}
}

// subsetOf keeps from got only the requests that also appear in want (as many times as they appear there).
func subsetOf(got, want []observed) []observed {
	left := append([]observed{}, want...)
	var out []observed
	for _, g := range got {
		for i, w := range left {
			if g.Method == w.Method && g.URL == w.URL {
				out = append(out, g)
				left = append(left[:i], left[i+1:]...)
				break
			}
		}
	}
	return out
}

// nonNil returns an empty slice instead of nil so JSON shows [] and not null.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// argText renders call arguments for failure messages.
func argText(a []any) []string {
	out := make([]string, len(a))
	for i, x := range a {
		b, _ := json.Marshal(x)
		out[i] = string(b)
		if len(out[i]) > 40 {
			out[i] = out[i][:40] + "…"
		}
	}
	return out
}

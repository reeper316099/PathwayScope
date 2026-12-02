// Package api is the thin layer between the API clients (Reactome, UniProt, NCBI) and the fetcher. A client asks a Getter for a
// URL; the Getter validates the request, runs it through the cache, rate limiter and allowlist, and returns the data or a typed error.
package api

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/allowlist"
	"github.com/reeper316099/PathwayScope/go/internal/describe"
	"github.com/reeper316099/PathwayScope/go/internal/fetch"
	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
	"github.com/reeper316099/PathwayScope/go/internal/jsonq"
	"github.com/reeper316099/PathwayScope/go/internal/validate"
)

// Cache lifetimes in seconds: Reactome content changes only at quarterly releases; analyses and the release number are shorter-lived.
const (
	ContentTTL  = 7 * 24 * 3600
	AnalysisTTL = 24 * 3600
	VersionTTL  = 24 * 3600
)

// Request describes one call a client wants made.
type Request struct {
	Method     string // "GET" (default) or "POST"
	URL        string
	Headers    map[string]string
	Body       *string
	TTLSeconds int           // 0 = do not cache
	Timeout    time.Duration // 0 = the default for the URL
	Owners     []string      // library items this response belongs to
}

// Reply is a successful answer with the metadata the UI shows ("cached 2 days ago").
type Reply struct {
	Data      json.RawMessage
	CachedAt  *float64
	FromCache bool
	Stale     bool
}

// HTTPError is a failed request. Kind is "http" (the server answered with a bad status), "network", "timeout", "blocked" or "aborted".
type HTTPError struct {
	Kind    string
	Status  int
	Message string
	Data    json.RawMessage
}

// Error returns the message.
func (e *HTTPError) Error() string { return e.Message }

// IsNotFound reports whether the error is an HTTP 404.
func (e *HTTPError) IsNotFound() bool { return e != nil && e.Kind == "http" && e.Status == 404 }

// Getter performs requests. The production implementation is FetcherGetter; tests may supply their own.
type Getter interface {
	Get(ctx context.Context, req Request) (Reply, error)
}

// FetcherGetter sends requests through the validated, cached, rate-limited fetcher.
type FetcherGetter struct {
	Fetcher *fetch.Fetcher
	Limits  allowlist.Limits
}

// NewGetter wraps a fetcher with the production limits.
func NewGetter(f *fetch.Fetcher) *FetcherGetter {
	return &FetcherGetter{Fetcher: f, Limits: allowlist.DefaultLimits}
}

// Get validates the request like a request from the web page, runs it, and converts the outcome into a Reply or an *HTTPError.
func (g *FetcherGetter) Get(ctx context.Context, r Request) (Reply, error) {
	if err := ctx.Err(); err != nil {
		return Reply{}, &HTTPError{Kind: "aborted", Message: "Request cancelled."}
	}
	method := r.Method
	if method == "" {
		method = "GET"
	}
	if method != "GET" && method != "POST" {
		return Reply{}, &HTTPError{Kind: "blocked", Message: "Only GET and POST are supported."}
	}
	body := ""
	if r.Body != nil {
		body = *r.Body
	}
	d := describe.Request(method, r.URL, body)
	opts := map[string]any{"method": method, "cacheTtlSeconds": float64(r.TTLSeconds), "label": d.Label, "kind": d.Kind}
	if len(r.Headers) > 0 {
		h := map[string]any{}
		for k, v := range r.Headers {
			h[k] = v
		}
		opts["headers"] = h
	}
	if r.Body != nil {
		opts["body"] = *r.Body
	}
	if r.Timeout > 0 {
		opts["timeoutMs"] = float64(r.Timeout / time.Millisecond)
	}
	if len(r.Owners) > 0 {
		o := make([]any, len(r.Owners))
		for i, s := range r.Owners {
			o[i] = s
		}
		opts["owners"] = o
	}
	req, verr := validate.FetchRequest(r.URL, opts, g.Limits)
	if verr != nil {
		return Reply{}, &HTTPError{Kind: "blocked", Message: verr.Message}
	}
	res := g.Fetcher.Do(ctx, req)
	switch {
	case res.OK:
		return Reply{Data: res.Data, CachedAt: res.CachedAt, FromCache: res.FromCache, Stale: res.Stale}, nil
	case res.IsHTTPError():
		return Reply{}, &HTTPError{Kind: "http", Status: res.Status, Message: res.Message(), Data: res.Data}
	}
	kind := "blocked"
	switch res.ErrorCode() {
	case "timeout":
		kind = "timeout"
	case "network":
		kind = "network"
	case "aborted":
		kind = "aborted"
	}
	return Reply{}, &HTTPError{Kind: kind, Message: res.Message()}
}

// JSON fetches a URL and parses the reply as loosely typed JSON (text replies, such as SVG, come back as a JSON string).
func JSON(ctx context.Context, g Getter, r Request) (jsonq.V, Reply, error) {
	reply, err := g.Get(ctx, r)
	if err != nil {
		return jsonq.V{}, reply, err
	}
	v, ok := jsonq.Parse(reply.Data)
	if !ok {
		return jsonq.V{}, reply, &HTTPError{Kind: "network", Message: "The reply was not valid data."}
	}
	return v, reply, nil
}

// Query builds a query string like URLSearchParams: pairs keep the order given and values are form-encoded.
type Query [][2]string

// Set adds a pair, or replaces the value of an existing key (like URLSearchParams.set).
func (q Query) Set(key, value string) Query {
	for i := range q {
		if q[i][0] == key {
			q[i][1] = value
			return q
		}
	}
	return append(q, [2]string{key, value})
}

// String renders key=value pairs joined by &.
func (q Query) String() string {
	parts := make([]string, len(q))
	for i, p := range q {
		parts[i] = jscompat.FormEncode(p[0]) + "=" + jscompat.FormEncode(p[1])
	}
	return strings.Join(parts, "&")
}

// ArgError is an invalid argument (the JavaScript threw a RangeError); the message is safe to show.
type ArgError struct{ Message string }

// Error returns the message.
func (e *ArgError) Error() string { return e.Message }

// Package fetch is the main network client: rate limiting, timeout, size cap, manual redirects with an allowlist check on every
// hop, one retry for GET only, and the disk cache (fresh hit -> network -> stale copy when the network fails).
package fetch

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/allowlist"
	"github.com/reeper316099/PathwayScope/go/internal/diskcache"
	"github.com/reeper316099/PathwayScope/go/internal/validate"
)

// maxRedirects is how many redirects one request may follow.
const maxRedirects = 3

// UserAgent identifies the app to the services it calls.
const UserAgent = "PathwayScope-Go (+https://github.com/reeper316099/PathwayScope)"

// Error is a failure with a machine-readable code ("timeout", "host-not-allowed", "response-too-large", "too-many-redirects", "network").
type Error struct{ Code, Message string }

// Error returns the message.
func (e *Error) Error() string { return e.Message }

// Result is what the web page receives; it marshals to the same JSON shape the JavaScript version returned.
type Result struct {
	OK        bool
	Status    int
	Data      json.RawMessage
	CachedAt  *float64
	FromCache bool
	Stale     bool
	Err       string
	Code      string
	hasStatus bool
}

// MarshalJSON writes {ok,status,data,cachedAt,fromCache,stale} for a success, {ok,status,data,error} for an HTTP error and
// {ok,error,code} for a failure without a response.
func (r Result) MarshalJSON() ([]byte, error) {
	switch {
	case r.OK:
		return json.Marshal(struct {
			OK        bool            `json:"ok"`
			Status    int             `json:"status"`
			Data      json.RawMessage `json:"data"`
			CachedAt  *float64        `json:"cachedAt"`
			FromCache bool            `json:"fromCache"`
			Stale     bool            `json:"stale"`
		}{true, r.Status, r.Data, r.CachedAt, r.FromCache, r.Stale})
	case r.hasStatus:
		return json.Marshal(struct {
			OK     bool            `json:"ok"`
			Status int             `json:"status"`
			Data   json.RawMessage `json:"data"`
			Error  string          `json:"error"`
		}{false, r.Status, r.Data, r.Err})
	}
	return json.Marshal(struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
		Code  string `json:"code"`
	}{false, r.Err, r.Code})
}

// IsHTTPError reports whether the server answered with a non-success status (Status and Data are then set).
func (r Result) IsHTTPError() bool { return !r.OK && r.hasStatus }

// Message returns the error text of a failed result.
func (r Result) Message() string { return r.Err }

// ErrorCode returns the machine-readable code of a failed result ("timeout", "network", "host-not-allowed", ...).
func (r Result) ErrorCode() string { return r.Code }

// Fetcher runs validated requests. Every field has a production default except Cache.
type Fetcher struct {
	Client    *http.Client
	Cache     *diskcache.DiskCache
	Limiter   *Limiter
	Limits    allowlist.Limits
	Hosts     map[string]bool
	Now       func() time.Time
	Sleep     func(ctx context.Context, d time.Duration) error
	UserAgent string
}

// NewClient returns an HTTP client that verifies certificates, never follows redirects by itself (the fetcher checks every hop)
// and has no overall timeout (each request carries its own).
func NewClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	tr.MaxIdleConnsPerHost = 32 // the default of 2 would reconnect (a new TLS handshake) after every burst of parallel requests
	return &http.Client{
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// New returns a Fetcher with production defaults around a cache.
func New(cache *diskcache.DiskCache) *Fetcher {
	return &Fetcher{Client: NewClient(), Cache: cache, Limiter: NewLimiter(), Limits: allowlist.DefaultLimits, Hosts: allowlist.FetchHosts,
		Now: time.Now, Sleep: sleepContext, UserAgent: UserAgent}
}

// outcome is one network attempt's answer.
type outcome struct {
	status int
	data   json.RawMessage
}

// attempt makes one network attempt: follows redirects manually and re-checks every hop against the host allowlist.
func (f *Fetcher) attempt(parent context.Context, req *validate.Request) (outcome, error) {
	ctx, cancel := context.WithTimeout(parent, req.Timeout)
	defer cancel()
	cur := req.URL
	for hop := 0; hop <= maxRedirects; hop++ {
		if cur == nil || cur.Scheme != "https" || !f.Hosts[cur.Hostname] {
			return outcome{}, &Error{"host-not-allowed", "Redirect to a non-allowlisted host blocked."}
		}
		if err := f.Limiter.Wait(ctx, cur.Hostname); err != nil {
			return outcome{}, f.wrap(ctx, err)
		}
		var body io.Reader
		if req.Body != nil {
			body = strings.NewReader(*req.Body)
		}
		hr, err := http.NewRequestWithContext(ctx, req.Method, cur.Href, body)
		if err != nil {
			return outcome{}, &Error{"network", "fetch failed"}
		}
		for k, v := range req.Headers {
			hr.Header.Set(k, v)
		}
		hr.Header.Set("User-Agent", f.UserAgent)
		res, err := f.Client.Do(hr)
		if err != nil {
			return outcome{}, f.wrap(ctx, err)
		}
		if loc := res.Header.Get("Location"); res.StatusCode >= 300 && res.StatusCode < 400 && loc != "" {
			_ = res.Body.Close()
			cur = validate.Resolve(cur.Href, loc)
			continue
		}
		text, err := io.ReadAll(io.LimitReader(res.Body, int64(f.Limits.MaxResponseBytes)+1))
		_ = res.Body.Close()
		if err != nil {
			return outcome{}, f.wrap(ctx, err)
		}
		if len(text) > f.Limits.MaxResponseBytes {
			return outcome{}, &Error{"response-too-large", "Response too large."}
		}
		return outcome{res.StatusCode, toData(res.Header.Get("Content-Type"), text)}, nil
	}
	return outcome{}, &Error{"too-many-redirects", "Too many redirects."}
}

// wrap turns a transport error into our error type (a deadline becomes "timeout").
func (f *Fetcher) wrap(ctx context.Context, err error) error {
	var fe *Error
	if errors.As(err, &fe) {
		return fe
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return &Error{"timeout", "Request timed out."}
	}
	if errors.Is(err, context.Canceled) {
		return &Error{"aborted", "Request cancelled."}
	}
	return &Error{"network", "fetch failed"}
}

// toData returns the response as JSON data: parsed JSON when the type says json and the text parses, otherwise the text.
func toData(contentType string, text []byte) json.RawMessage {
	if strings.Contains(contentType, "json") && json.Valid(text) {
		var buf bytes.Buffer
		if json.Compact(&buf, text) == nil {
			return json.RawMessage(buf.Bytes())
		}
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false) // keep <, > and & as they are, like JavaScript's JSON.stringify
	_ = enc.Encode(string(text))
	return json.RawMessage(bytes.TrimSuffix(out.Bytes(), []byte("\n")))
}

// withRetry fetches with one backoff retry for GET only (a POST is never blindly repeated).
func (f *Fetcher) withRetry(ctx context.Context, req *validate.Request) (outcome, error) {
	out, err := f.attempt(ctx, req)
	if err != nil {
		var fe *Error
		if req.Method != "GET" || (errors.As(err, &fe) && (fe.Code == "host-not-allowed" || fe.Code == "response-too-large")) {
			return outcome{}, err
		}
		if serr := f.Sleep(ctx, 800*time.Millisecond); serr != nil {
			return outcome{}, f.wrap(ctx, serr)
		}
		return f.attempt(ctx, req)
	}
	if req.Method == "GET" && (out.status == 429 || out.status >= 500) {
		d := 800 * time.Millisecond
		if out.status == 429 {
			d = 2500 * time.Millisecond
		}
		if serr := f.Sleep(ctx, d); serr != nil {
			return outcome{}, f.wrap(ctx, serr)
		}
		return f.attempt(ctx, req)
	}
	return out, nil
}

// Do runs the full pipeline for a validated request: fresh cache -> network -> (on network failure) stale cache.
func (f *Fetcher) Do(ctx context.Context, req *validate.Request) Result {
	key := diskcache.CacheKey(req.Method, req.URL.Href, derefBody(req.Body))
	owners := req.Owners
	var cached *diskcache.Entry
	if req.CacheTTLSeconds > 0 {
		cached = f.Cache.Read(key)
	}
	if cached != nil {
		var metaOwners []string
		if m := f.Cache.ReadMeta(key); m != nil {
			metaOwners = m.Owners
		}
		age := float64(f.Now().UnixMilli()) - cached.CachedAt
		if f.Cache.IsPinned(metaOwners) || age < float64(req.CacheTTLSeconds)*1000 {
			if len(owners) > 0 {
				_ = f.Cache.AddOwners(key, owners)
			}
			return Result{OK: true, Status: cached.Status, Data: cached.Data, CachedAt: &cached.CachedAt, FromCache: true}
		}
	}
	out, err := f.withRetry(ctx, req)
	if err == nil {
		if out.status >= 200 && out.status < 300 {
			if req.CacheTTLSeconds > 0 {
				_ = f.Cache.Write(key, diskcache.Entry{CachedAt: float64(f.Now().UnixMilli()), Status: out.status, Data: out.data},
					&diskcache.WriteMeta{Label: req.Label, Kind: req.Kind, Owners: owners})
			}
			return Result{OK: true, Status: out.status, Data: out.data}
		}
		return Result{Status: out.status, Data: out.data, Err: "HTTP " + strconv.Itoa(out.status), hasStatus: true}
	}
	// Offline or blocked: fall back to ANY cached copy (even expired) and say so honestly.
	if old := f.Cache.Read(key); old != nil && req.CacheTTLSeconds > 0 {
		if len(owners) > 0 {
			_ = f.Cache.AddOwners(key, owners)
		}
		return Result{OK: true, Status: old.Status, Data: old.Data, CachedAt: &old.CachedAt, FromCache: true, Stale: true}
	}
	var fe *Error
	if errors.As(err, &fe) {
		return Result{Err: fe.Message, Code: fe.Code}
	}
	return Result{Err: "Network error", Code: "network"}
}

// derefBody returns the body text or "".
func derefBody(b *string) string {
	if b == nil {
		return ""
	}
	return *b
}

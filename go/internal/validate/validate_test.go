package validate

import (
	"slices"
	"testing"

	"github.com/reeper316099/PathwayScope/go/internal/allowlist"
	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

type outcome struct {
	OK      bool           `json:"ok"`
	Value   map[string]any `json:"value"`
	Code    *string        `json:"code"`
	Message string         `json:"message"`
}

// same compares a Go result with the JavaScript outcome (an error with the same code and message, or the same value).
func same(t *testing.T, what string, want outcome, gotErr *Error, gotVal map[string]any) {
	t.Helper()
	if !want.OK {
		if gotErr == nil {
			t.Errorf("%s: expected error %v %q, got success %v", what, want.Code, want.Message, gotVal)
			return
		}
		wc := ""
		if want.Code != nil {
			wc = *want.Code
		}
		if gotErr.Code != wc || gotErr.Message != want.Message {
			t.Errorf("%s: error (%s, %q), want (%s, %q)", what, gotErr.Code, gotErr.Message, wc, want.Message)
		}
		return
	}
	if gotErr != nil {
		t.Errorf("%s: unexpected error (%s) %q; want %v", what, gotErr.Code, gotErr.Message, want.Value)
		return
	}
	if !testutil.Equal(gotVal, want.Value) {
		t.Errorf("%s:\n got  %v\n want %v", what, gotVal, want.Value)
	}
}

// view converts a validated request to the plain map the JavaScript vectors use.
func view(r *Request) map[string]any {
	var label, body any
	if r.Label != nil {
		label = *r.Label
	}
	if r.Body != nil {
		body = *r.Body
	}
	headers := map[string]any{}
	for k, v := range r.Headers {
		headers[k] = v
	}
	owners := []any{}
	for _, o := range r.Owners {
		owners = append(owners, o)
	}
	return map[string]any{
		"href": r.URL.Href, "hostname": r.URL.Hostname, "pathname": r.URL.Pathname, "search": r.URL.Search, "method": r.Method,
		"label": label, "kind": r.Kind, "owners": owners, "headers": headers, "body": body,
		"cacheTtlSeconds": float64(r.CacheTTLSeconds), "timeoutMs": float64(r.Timeout.Microseconds()) / 1000,
	}
}

// TestURLsMatchJavaScript checks ~100 URLs (hosts, ports, credentials, encoding, dot-segments, odd schemes) against the original.
func TestURLsMatchJavaScript(t *testing.T) {
	var cases []struct {
		URL      string
		Fetch    outcome
		External struct {
			OK      bool    `json:"ok"`
			Value   string  `json:"value"`
			Code    *string `json:"code"`
			Message string  `json:"message"`
		}
	}
	testutil.Vectors(t, "p2-urls", &cases)
	for _, c := range cases {
		r, err := FetchRequest(c.URL, map[string]any{}, allowlist.DefaultLimits)
		var v map[string]any
		if err == nil {
			v = view(r)
		}
		same(t, "fetch "+c.URL, c.Fetch, err, v)
		href, eerr := ExternalURL(c.URL, allowlist.DefaultLimits)
		if c.External.OK != (eerr == nil) || (eerr == nil && href != c.External.Value) || (eerr != nil && (eerr.Message != c.External.Message || eerr.Code != *c.External.Code)) {
			t.Errorf("external %q: got %q %v, want %+v", c.URL, href, eerr, c.External)
		}
	}
}

// TestNonStringURLs checks that non-text URLs are refused with the same message.
func TestNonStringURLs(t *testing.T) {
	var cases []struct {
		URL   any
		Fetch outcome
	}
	testutil.Vectors(t, "p2-nonstring-urls", &cases)
	for _, c := range cases {
		_, err := FetchRequest(c.URL, nil, allowlist.DefaultLimits)
		same(t, "non-string url", c.Fetch, err, nil)
	}
}

// TestOptionsMatchJavaScript checks methods, headers, bodies, TTLs, timeouts, labels, owners and kinds (~120 combinations).
func TestOptionsMatchJavaScript(t *testing.T) {
	var cases []struct {
		URL     string
		Options any
		Fetch   outcome
	}
	testutil.Vectors(t, "p2-options", &cases)
	for i, c := range cases {
		r, err := FetchRequest(c.URL, c.Options, allowlist.DefaultLimits)
		var v map[string]any
		if err == nil {
			v = view(r)
		}
		same(t, "options case "+string(rune('0'+i%10)), c.Fetch, err, v)
		if t.Failed() {
			t.Logf("case %d: url=%q options=%v", i, c.URL, c.Options)
			return
		}
	}
}

// TestSaveCacheKeyOwnerMatchJavaScript checks the three small validators.
func TestSaveCacheKeyOwnerMatchJavaScript(t *testing.T) {
	var saves []struct {
		Req    any
		Result struct {
			OK      bool           `json:"ok"`
			Value   map[string]any `json:"value"`
			Code    *string        `json:"code"`
			Message string         `json:"message"`
		}
	}
	testutil.Vectors(t, "p2-save", &saves)
	for i, c := range saves {
		s, err := Save(c.Req, allowlist.DefaultLimits)
		var v map[string]any
		if err == nil {
			v = map[string]any{"defaultName": s.DefaultName, "content": s.Content, "encoding": s.Encoding}
		}
		same(t, "save "+string(rune('a'+i%26)), outcome{OK: c.Result.OK, Value: c.Result.Value, Code: c.Result.Code, Message: c.Result.Message}, err, v)
	}
	var keys []struct {
		Key    any
		Result struct {
			OK      bool    `json:"ok"`
			Value   string  `json:"value"`
			Code    *string `json:"code"`
			Message string  `json:"message"`
		}
	}
	testutil.Vectors(t, "p2-cachekeys", &keys)
	for _, c := range keys {
		got, err := CacheKey(c.Key)
		if c.Result.OK != (err == nil) || (err == nil && got != c.Result.Value) || (err != nil && (err.Code != *c.Result.Code || err.Message != c.Result.Message)) {
			t.Errorf("cache key %v: got %q %v want %+v", c.Key, got, err, c.Result)
		}
	}
	var owners []struct {
		Owner  any
		Result struct {
			OK      bool    `json:"ok"`
			Value   string  `json:"value"`
			Code    *string `json:"code"`
			Message string  `json:"message"`
		}
	}
	testutil.Vectors(t, "p2-owners", &owners)
	for _, c := range owners {
		got, err := Owner(c.Owner)
		if c.Result.OK != (err == nil) || (err == nil && got != c.Result.Value) || (err != nil && (err.Code != *c.Result.Code || err.Message != c.Result.Message)) {
			t.Errorf("owner %v: got %q %v want %+v", c.Owner, got, err, c.Result)
		}
	}
}

// TestResolve checks redirect resolution (relative and absolute Locations).
func TestResolve(t *testing.T) {
	cases := []struct{ base, loc, want string }{
		{"https://reactome.org/a/b?x=1", "/c", "https://reactome.org/c"},
		{"https://reactome.org/a/b", "c", "https://reactome.org/a/c"},
		{"https://reactome.org/a/b", "https://rest.uniprot.org/x", "https://rest.uniprot.org/x"},
		{"https://reactome.org/a", "//evil.com/x", "https://evil.com/x"},
		{"https://reactome.org/a", "http://reactome.org/x", "http://reactome.org/x"},
	}
	for _, c := range cases {
		p := Resolve(c.base, c.loc)
		if p == nil || p.Href != c.want {
			t.Errorf("Resolve(%q,%q)=%v want %q", c.base, c.loc, p, c.want)
		}
	}
	if slices.Contains([]string{"x"}, "y") {
		t.Fatal("unreachable")
	}
}

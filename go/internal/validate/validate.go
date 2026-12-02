// Package validate checks every request that comes from the web page before the app acts on it. The page is never trusted:
// URLs, methods, headers, bodies, timeouts and owner ids are all re-checked here, in the same order and with the same
// error codes and messages as the JavaScript version.
package validate

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/allowlist"
	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
)

// OwnerPattern matches owner ids such as gene:TP53, pathway:R-HSA-69541 or analysis:<session id>.
var OwnerPattern = regexp.MustCompile(`^(gene|pathway|analysis):[A-Za-z0-9._:-]{1,64}$`)

var (
	allowedHeaders      = map[string]bool{"accept": true, "content-type": true}
	allowedContentTypes = map[string]bool{"text/plain": true, "application/json": true}
	kinds               = map[string]bool{"gene": true, "pathway": true, "analysis": true, "shared": true, "other": true}
	reFileName          = regexp.MustCompile(`^[A-Za-z0-9_ .()-]{1,100}$`)
	reCacheKey          = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

// Request is a validated, normalised fetch request (nothing in it comes straight from the page).
type Request struct {
	URL             *Parsed
	Method          string
	Label           *string
	Kind            string
	Owners          []string
	Headers         map[string]string
	Body            *string
	CacheTTLSeconds int
	Timeout         time.Duration
}

// parseHTTPS parses and checks a URL string: https only, no credentials, default port, bounded length.
func parseHTTPS(raw any, lim allowlist.Limits) (*Parsed, *Error) {
	s, ok := raw.(string)
	if !ok || s == "" || jscompat.UTF16Len(s) > lim.MaxURLLength {
		return nil, fail("bad-url", "URL must be a non-empty string of reasonable length.")
	}
	p, err := ParseURL(s)
	if err != nil {
		return nil, err
	}
	if p.Scheme != "https" {
		return nil, fail("not-https", "Only https URLs are allowed.")
	}
	if p.HasCredentials {
		return nil, fail("bad-url", "Credentials in URLs are not allowed.")
	}
	if p.Port != "" {
		return nil, fail("bad-url", "Custom ports are not allowed.")
	}
	return p, nil
}

// str converts a decoded JSON value to a string like JavaScript's String(value).
func str(v any) string { return jscompat.String(v) }

// FetchRequest validates a fetch request from the page and returns a normalised copy (the input is never trusted).
func FetchRequest(rawURL any, rawOptions any, lim allowlist.Limits) (*Request, *Error) {
	u, err := parseHTTPS(rawURL, lim)
	if err != nil {
		return nil, err
	}
	if !allowlist.FetchHosts[u.Hostname] {
		return nil, fail("host-not-allowed", "Host not allowlisted: %s", u.Hostname)
	}
	opts, _ := rawOptions.(map[string]any)
	if opts == nil {
		opts = map[string]any{}
	}
	method := "GET"
	if v := opts["method"]; v != nil {
		method = str(v)
	}
	method = strings.ToUpper(method)
	if method != "GET" && method != "POST" {
		return nil, fail("method-not-allowed", "Only GET and POST are allowed.")
	}

	headers := map[string]string{}
	var headerKeys []string
	switch h := opts["headers"].(type) {
	case map[string]any:
		for k := range h {
			headerKeys = append(headerKeys, k)
		}
		sort.Strings(headerKeys)
		for _, name := range headerKeys {
			key := strings.ToLower(name)
			if !allowedHeaders[key] {
				return nil, fail("header-not-allowed", "Header not allowed: %s", name)
			}
			value, ok := h[name].(string)
			if !ok || jscompat.UTF16Len(value) > 200 {
				return nil, fail("bad-header", "Bad header value: %s", name)
			}
			if key == "content-type" {
				base := strings.ToLower(jscompat.Trim(strings.SplitN(value, ";", 2)[0]))
				if !allowedContentTypes[base] {
					return nil, fail("header-not-allowed", "Content-Type not allowed.")
				}
			}
			headers[key] = value
		}
	case string:
		if h != "" { // Object.entries("text") yields index keys, which are never allowed headers
			return nil, fail("header-not-allowed", "Header not allowed: 0")
		}
	case []any:
		if len(h) > 0 {
			return nil, fail("header-not-allowed", "Header not allowed: 0")
		}
	}

	var body *string
	if b := opts["body"]; b != nil {
		if method != "POST" {
			return nil, fail("bad-body", "Only POST requests may have a body.")
		}
		text, ok := b.(string)
		if !ok {
			return nil, fail("bad-body", "Body must be a string.")
		}
		if len(text) > lim.MaxBodyBytes {
			return nil, fail("body-too-large", "Request body is too large.")
		}
		body = &text
	}
	if method == "POST" {
		allowed := false
		for _, p := range allowlist.PostAllowedPrefixes {
			if strings.HasPrefix(u.Href, p) {
				allowed = true
			}
		}
		if !allowed {
			return nil, fail("post-not-allowed", "POST is only allowed to the Analysis Service.")
		}
	}

	ttl := 0.0
	if v := opts["cacheTtlSeconds"]; v != nil {
		ttl = jscompat.ToNumber(v)
	}
	if !finite(ttl) || ttl < 0 {
		return nil, fail("bad-option", "Bad cache TTL.")
	}
	defaultTimeout := lim.DefaultTimeout
	if strings.HasPrefix(u.Pathname, "/AnalysisService") {
		defaultTimeout = lim.AnalysisTimeout
	}
	timeoutMs := float64(defaultTimeout / time.Millisecond)
	if v := opts["timeoutMs"]; v != nil {
		timeoutMs = jscompat.ToNumber(v)
	}
	if !finite(timeoutMs) || timeoutMs <= 0 {
		return nil, fail("bad-option", "Bad timeout.")
	}

	var label *string
	if l, ok := opts["label"].(string); ok {
		var b strings.Builder
		for _, r := range l {
			if r >= ' ' {
				b.WriteRune(r)
			}
		}
		t := jscompat.TruncateUTF16(b.String(), 160)
		label = &t
	}
	owners := []string{}
	if list, ok := opts["owners"].([]any); ok {
		seen := map[string]bool{}
		for _, o := range list {
			if s, ok := o.(string); ok && OwnerPattern.MatchString(s) && !seen[s] && len(owners) < 8 {
				seen[s] = true
				owners = append(owners, s)
			}
		}
	}
	kind := "other"
	if k, ok := opts["kind"].(string); ok && kinds[k] {
		kind = k
	}
	ttlSeconds := int(minFloat(floor(ttl), float64(lim.MaxCacheTTLSeconds)))
	return &Request{
		URL: u, Method: method, Label: label, Kind: kind, Owners: owners, Headers: headers, Body: body,
		CacheTTLSeconds: ttlSeconds,
		Timeout:         time.Duration(minFloat(timeoutMs, float64(lim.MaxTimeout/time.Millisecond)) * float64(time.Millisecond)),
	}, nil
}

// ExternalURL returns the URL if it is an allowlisted https link-out, otherwise an Error.
func ExternalURL(raw any, lim allowlist.Limits) (string, *Error) {
	u, err := parseHTTPS(raw, lim)
	if err != nil {
		return "", err
	}
	if !allowlist.LinkHosts[u.Hostname] {
		return "", fail("host-not-allowed", "Link host not allowlisted: %s", u.Hostname)
	}
	return u.Href, nil
}

// SaveRequest is a validated "save file" request.
type SaveRequest struct{ DefaultName, Content, Encoding string }

// Save validates a "save file" request (name, content, encoding) coming from the page.
func Save(req any, lim allowlist.Limits) (*SaveRequest, *Error) {
	m, ok := req.(map[string]any)
	if _, isArray := req.([]any); isArray {
		m, ok = map[string]any{}, true // like JavaScript, an array counts as an object but has none of the fields
	}
	if !ok {
		return nil, fail("bad-save", "Save request must be an object.")
	}
	name, ok := m["defaultName"].(string)
	if !ok || !reFileName.MatchString(name) {
		return nil, fail("bad-save", "Invalid file name.")
	}
	content, ok := m["content"].(string)
	if !ok {
		return nil, fail("bad-save", "Content must be a string.")
	}
	encoding := "utf8"
	if e, present := m["encoding"]; present {
		s, isStr := e.(string)
		if !isStr {
			return nil, fail("bad-save", "Invalid encoding.")
		}
		encoding = s
	}
	if encoding != "utf8" && encoding != "base64" {
		return nil, fail("bad-save", "Invalid encoding.")
	}
	if jscompat.UTF16Len(content) > lim.MaxSaveBytes {
		return nil, fail("bad-save", "File is too large.")
	}
	return &SaveRequest{name, content, encoding}, nil
}

// CacheKey accepts a cache entry key (64 hex characters, as produced by our own cache) or the word "all".
func CacheKey(key any) (string, *Error) {
	if s, ok := key.(string); ok && (s == "all" || reCacheKey.MatchString(s)) {
		return s, nil
	}
	return "", fail("bad-key", "Invalid cache entry key.")
}

// Owner accepts one owner id or returns an Error.
func Owner(owner any) (string, *Error) {
	if s, ok := owner.(string); ok && OwnerPattern.MatchString(s) {
		return s, nil
	}
	return "", fail("bad-owner", "Invalid owner id.")
}

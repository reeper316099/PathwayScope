package validate

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Parsed is a URL after the same normalisation JavaScript's URL class applies (lower-case host, default port removed,
// dot-segments resolved, percent-encoding of unsafe characters). Href is what the cache key is built from.
type Parsed struct {
	Href     string
	Scheme   string // lower case, without the colon
	Hostname string
	Port     string // "" when absent or the default port
	Pathname string
	Search   string // with the leading "?", or ""

	HasCredentials bool // the URL contained a user name or password (always rejected)
}

// Error carries a short machine-readable code the UI can show nicely, and a message safe to display.
type Error struct{ Code, Message string }

// Error returns the message.
func (e *Error) Error() string { return e.Message }

// fail builds an Error.
func fail(code, format string, args ...any) *Error {
	return &Error{code, fmt.Sprintf(format, args...)}
}

// hexUpper is the digit set for percent-encoding.
const hexUpper = "0123456789ABCDEF"

// encodeSet percent-encodes the bytes of s that the given predicate selects (and every non-ASCII byte); existing % escapes stay.
func encodeSet(s string, in func(c byte) bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c > 0x7e || in(c) {
			b.WriteByte('%')
			b.WriteByte(hexUpper[c>>4])
			b.WriteByte(hexUpper[c&15])
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// pathSet is the characters percent-encoded in a path (space " # < > ? ` { }).
func pathSet(c byte) bool { return strings.IndexByte(" \"#<>?`{}", c) >= 0 }

// querySet is the characters percent-encoded in the query of an https URL (space " # < > ').
func querySet(c byte) bool { return strings.IndexByte(" \"#<>'", c) >= 0 }

// fragmentSet is the characters percent-encoded in a fragment (space " < > `).
func fragmentSet(c byte) bool { return strings.IndexByte(" \"<>`", c) >= 0 }

// isDot reports whether a path segment means "." (including %2e spellings).
func isDot(seg string) bool {
	l := strings.ToLower(seg)
	return l == "." || l == "%2e"
}

// isDotDot reports whether a path segment means "..".
func isDotDot(seg string) bool {
	switch strings.ToLower(seg) {
	case "..", ".%2e", "%2e.", "%2e%2e":
		return true
	}
	return false
}

// normalizePath resolves dot-segments and encodes unsafe characters; the result always starts with "/".
func normalizePath(raw string) string {
	raw = strings.ReplaceAll(raw, "\\", "/")
	segs := strings.Split(raw, "/")
	if len(segs) > 0 && segs[0] == "" {
		segs = segs[1:]
	}
	var out []string
	for i, seg := range segs {
		last := i == len(segs)-1
		switch {
		case isDotDot(seg):
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
			if last {
				out = append(out, "")
			}
		case isDot(seg):
			if last {
				out = append(out, "")
			}
		default:
			out = append(out, encodeSet(seg, pathSet))
		}
	}
	return "/" + strings.Join(out, "/")
}

// ParseURL parses text the way JavaScript's new URL(text) does for the subset the app uses, returning an Error with code
// "bad-url" when JavaScript would throw. Only http-like URLs with an authority are supported; anything else is "bad-url"
// (or, for a non-https scheme, still returns the scheme so callers can reject it with a clearer code).
func ParseURL(raw string) (*Parsed, *Error) {
	bad := fail("bad-url", "URL could not be parsed.")
	raw = strings.TrimFunc(raw, func(r rune) bool { return r <= 0x20 })
	raw = strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(raw)
	colon := strings.IndexByte(raw, ':')
	if colon <= 0 {
		return nil, bad
	}
	scheme := strings.ToLower(raw[:colon])
	for i, c := range scheme {
		ok := c >= 'a' && c <= 'z' || i > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.')
		if !ok {
			return nil, bad
		}
	}
	rest := raw[colon+1:]
	if scheme != "https" && scheme != "http" {
		return &Parsed{Scheme: scheme}, nil // callers reject other schemes; no need to parse further
	}
	rest = strings.TrimLeft(rest, "/\\")
	end := strings.IndexAny(rest, "/\\?#")
	authority, tail := rest, ""
	if end >= 0 {
		authority, tail = rest[:end], rest[end:]
	}
	var userinfo string
	hasUserinfo := false
	if at := strings.LastIndexByte(authority, '@'); at >= 0 {
		userinfo, authority, hasUserinfo = authority[:at], authority[at+1:], true
	}
	host, port := authority, ""
	if !strings.HasPrefix(host, "[") {
		if c := strings.LastIndexByte(host, ':'); c >= 0 {
			host, port = host[:c], host[c+1:]
		}
	}
	if strings.Contains(host, "%") {
		decoded, derr := url.PathUnescape(host)
		if derr != nil || !utf8.ValidString(decoded) {
			return nil, bad
		}
		host = decoded
	}
	if host == "" {
		return nil, bad
	}
	if strings.ContainsAny(host, " #%/<>?@\\^|") || strings.ContainsAny(host, "\x00\x09\x0a\x0d") {
		return nil, bad
	}
	if strings.HasPrefix(host, "[") && !strings.HasSuffix(host, "]") {
		return nil, bad
	}
	if strings.Contains(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]"), "[") {
		return nil, bad
	}
	host = strings.ToLower(host)
	defaultPort := map[string]string{"https": "443", "http": "80"}[scheme]
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 0 || n > 65535 || strings.ContainsAny(port, "+- ") {
			return nil, bad
		}
		if strconv.Itoa(n) == defaultPort {
			port = ""
		} else {
			port = strconv.Itoa(n)
		}
	}
	var frag, query string
	hasFrag, hasQuery := false, false
	if i := strings.IndexByte(tail, '#'); i >= 0 {
		frag, tail, hasFrag = tail[i+1:], tail[:i], true
	}
	if i := strings.IndexByte(tail, '?'); i >= 0 {
		query, tail, hasQuery = tail[i+1:], tail[:i], true
	}
	p := &Parsed{Scheme: scheme, Hostname: host, Port: port, Pathname: normalizePath(tail)}
	var hrefQuery string
	if hasQuery {
		hrefQuery = "?" + encodeSet(query, querySet)
		if query != "" {
			p.Search = hrefQuery // like JavaScript, search is "" for a bare "?" although the href keeps it
		}
	}
	if hasUserinfo && userinfo != "" && userinfo != ":" {
		p.HasCredentials = true
		return p, nil
	}
	p.Href = scheme + "://" + host
	if port != "" {
		p.Href += ":" + port
	}
	p.Href += p.Pathname + hrefQuery
	if hasFrag {
		p.Href += "#" + encodeSet(frag, fragmentSet)
	}
	return p, nil
}

// Resolve resolves a redirect Location against a base URL and returns the normalised result (nil if it cannot be parsed).
func Resolve(baseHref, location string) *Parsed {
	base, err := url.Parse(baseHref)
	if err != nil {
		return nil
	}
	ref, err := url.Parse(strings.TrimSpace(location))
	if err != nil {
		return nil
	}
	p, perr := ParseURL(base.ResolveReference(ref).String())
	if perr != nil {
		return nil
	}
	return p
}

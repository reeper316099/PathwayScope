// Package jsonq reads loosely shaped JSON the way JavaScript code with optional chaining does: a missing key, a wrong type or
// an index out of range gives an "absent" value instead of an error, so one odd field never breaks a whole response.
//
// A value is a window onto the original JSON text: nothing is copied or turned into maps until a value is actually read, which
// makes reading a few fields of a large reply much cheaper than decoding all of it.
package jsonq

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
)

// V is one JSON value that may be absent (JavaScript's undefined), null, or any JSON value. b holds the value's text.
type V struct {
	b       []byte
	present bool
}

// Parse checks that raw is valid JSON and wraps it (an invalid text gives an absent value and false). Like JavaScript's
// JSON.parse, a repeated key keeps its last value.
func Parse(raw []byte) (V, bool) {
	if !json.Valid(raw) {
		return V{}, false
	}
	return V{bytes.TrimSpace(raw), true}, true
}

// Of wraps an already decoded Go value (used by tests and for building values by hand).
func Of(x any) V {
	b, err := json.Marshal(x)
	if err != nil {
		return V{}
	}
	return V{b, true}
}

// isSpace reports whether c is JSON whitespace.
func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// skipSpace returns the index of the first non-space byte at or after i.
func skipSpace(b []byte, i int) int {
	for i < len(b) && isSpace(b[i]) {
		i++
	}
	return i
}

// skipString returns the index just after the string that starts at i (b[i] is the opening quote).
func skipString(b []byte, i int) int {
	for i++; i < len(b); i++ {
		switch b[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(b)
}

// skipValue returns the index just after the value that starts at i (the text is already known to be valid JSON).
func skipValue(b []byte, i int) int {
	switch b[i] {
	case '"':
		return skipString(b, i)
	case '{', '[':
		depth := 0
		for ; i < len(b); i++ {
			switch b[i] {
			case '"':
				i = skipString(b, i) - 1
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					return i + 1
				}
			}
		}
		return len(b)
	}
	for i < len(b) && b[i] != ',' && b[i] != '}' && b[i] != ']' && !isSpace(b[i]) {
		i++
	}
	return i
}

// keyEquals reports whether the raw (still escaped) key text, without its quotes, equals key.
func keyEquals(raw []byte, key string) bool {
	if bytes.IndexByte(raw, '\\') < 0 {
		return string(raw) == key
	}
	var s string
	if json.Unmarshal(append(append([]byte{'"'}, raw...), '"'), &s) != nil {
		return false
	}
	return s == key
}

// Get returns an object member (absent if this is not an object or has no such key); the last of repeated keys wins.
func (j V) Get(key string) V {
	if !j.present || len(j.b) == 0 || j.b[0] != '{' {
		return V{}
	}
	b := j.b
	var found V
	i := 1
	for {
		i = skipSpace(b, i)
		if i >= len(b) || b[i] == '}' {
			return found
		}
		ks := i + 1
		i = skipString(b, i)
		k := b[ks : i-1]
		i = skipSpace(b, i) + 1 // the colon
		i = skipSpace(b, i)
		end := skipValue(b, i)
		if keyEquals(k, key) {
			found = V{b[i:end], true}
		}
		i = skipSpace(b, end)
		if i < len(b) && b[i] == ',' {
			i++
		}
	}
}

// Idx returns an array element (absent if this is not an array or the index is out of range).
func (j V) Idx(n int) V {
	if !j.present || len(j.b) == 0 || j.b[0] != '[' || n < 0 {
		return V{}
	}
	b := j.b
	i := 1
	for k := 0; ; k++ {
		i = skipSpace(b, i)
		if i >= len(b) || b[i] == ']' {
			return V{}
		}
		end := skipValue(b, i)
		if k == n {
			return V{b[i:end], true}
		}
		i = skipSpace(b, end)
		if i < len(b) && b[i] == ',' {
			i++
		}
	}
}

// Present reports whether the value exists (it may still be null).
func (j V) Present() bool { return j.present }

// IsNull reports whether the value is absent or JSON null (what `?? default` tests in JavaScript).
func (j V) IsNull() bool { return !j.present || string(j.b) == "null" }

// Str returns the value if it is a string.
func (j V) Str() (string, bool) {
	if !j.present || len(j.b) < 2 || j.b[0] != '"' {
		return "", false
	}
	inner := j.b[1 : len(j.b)-1]
	if bytes.IndexByte(inner, '\\') < 0 {
		s := string(inner)
		if !utf8.ValidString(s) {
			s = strings.ToValidUTF8(s, "�")
		}
		return s, true
	}
	var s string
	if json.Unmarshal(j.b, &s) != nil {
		return "", false
	}
	return s, true
}

// StrOr returns the string value, or def when the value is not a string.
func (j V) StrOr(def string) string {
	if s, ok := j.Str(); ok {
		return s
	}
	return def
}

// isNumber reports whether the value is a JSON number.
func (j V) isNumber() bool {
	return j.present && len(j.b) > 0 && (j.b[0] == '-' || j.b[0] >= '0' && j.b[0] <= '9')
}

// Num returns the value if it is a number.
func (j V) Num() (float64, bool) {
	if !j.isNumber() {
		return 0, false
	}
	f, err := strconv.ParseFloat(string(j.b), 64)
	if err != nil && !math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

// Int returns the value if it is a whole number (JavaScript's Number.isInteger).
func (j V) Int() (int, bool) {
	f, ok := j.Num()
	if !ok || f != math.Trunc(f) || math.Abs(f) > 1<<53 {
		return 0, false
	}
	return int(f), true
}

// Bool returns the value if it is a boolean.
func (j V) Bool() (bool, bool) {
	switch string(j.b) {
	case "true":
		return true, j.present
	case "false":
		return false, j.present
	}
	return false, false
}

// IsTrue reports whether the value is exactly true.
func (j V) IsTrue() bool { b, ok := j.Bool(); return ok && b }

// IsArray reports whether the value is an array.
func (j V) IsArray() bool { return j.present && len(j.b) > 0 && j.b[0] == '[' }

// Arr returns the elements if the value is an array (nil otherwise).
func (j V) Arr() []V {
	if !j.IsArray() {
		return nil
	}
	out := []V{}
	b := j.b
	i := 1
	for {
		i = skipSpace(b, i)
		if i >= len(b) || b[i] == ']' {
			return out
		}
		end := skipValue(b, i)
		out = append(out, V{b[i:end], true})
		i = skipSpace(b, end)
		if i < len(b) && b[i] == ',' {
			i++
		}
	}
}

// Raw returns the value as ordinary Go data (nil for absent or null; maps, slices, strings, float64 or bool otherwise).
func (j V) Raw() any {
	if !j.present {
		return nil
	}
	var x any
	if json.Unmarshal(j.b, &x) != nil {
		return nil
	}
	return x
}

// Number converts like JavaScript's Number(value).
func (j V) Number() float64 {
	if !j.present {
		return math.NaN()
	}
	if f, ok := j.Num(); ok {
		return f
	}
	return jscompat.ToNumber(j.Raw())
}

// Template converts like `${value}` in a JavaScript template string ("undefined" for an absent value).
func (j V) Template() string {
	if !j.present {
		return "undefined"
	}
	if s, ok := j.Str(); ok {
		return s
	}
	if f, ok := j.Num(); ok {
		return jscompat.Number(f)
	}
	return jscompat.String(j.Raw())
}

// OrNull returns the raw value, or nil when absent (so it marshals as JSON null).
func (j V) OrNull() any {
	if !j.present {
		return nil
	}
	return j.Raw()
}

// Truthy reports whether JavaScript would treat the value as true in an if (not absent, null, false, 0, NaN or "").
func (j V) Truthy() bool {
	if !j.present || len(j.b) == 0 {
		return false
	}
	switch j.b[0] {
	case 'n':
		return false
	case 't':
		return true
	case 'f':
		return false
	case '"':
		s, _ := j.Str()
		return s != ""
	case '{', '[':
		return true
	}
	f, ok := j.Num()
	return ok && f != 0 && !math.IsNaN(f)
}

// Pick returns several object members in one pass over the object (result i is the member named keys[i], absent if missing).
// It is the fast way to read many fields of one object; repeated keys keep the last value.
func (j V) Pick(keys ...string) []V {
	out := make([]V, len(keys))
	if !j.present || len(j.b) == 0 || j.b[0] != '{' {
		return out
	}
	b := j.b
	i := 1
	for {
		i = skipSpace(b, i)
		if i >= len(b) || b[i] == '}' {
			return out
		}
		ks := i + 1
		i = skipString(b, i)
		k := b[ks : i-1]
		i = skipSpace(b, i) + 1
		i = skipSpace(b, i)
		end := skipValue(b, i)
		for n, key := range keys {
			if keyEquals(k, key) {
				out[n] = V{b[i:end], true}
			}
		}
		i = skipSpace(b, end)
		if i < len(b) && b[i] == ',' {
			i++
		}
	}
}

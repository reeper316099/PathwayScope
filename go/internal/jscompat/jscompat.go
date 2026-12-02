// Package jscompat reproduces the few JavaScript behaviours the app's output depends on (number formatting, whitespace,
// string length in UTF-16 units, locale-aware sorting) so the Go port prints exactly what the JavaScript version printed.
package jscompat

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

var collator = collate.New(language.AmericanEnglish)

// LocaleCompare orders two strings like JavaScript's a.localeCompare(b) in an en-US environment (negative, zero or positive).
// (A version using precomputed collation keys was tried and was slower for the short comparisons the app makes.)
func LocaleCompare(a, b string) int { return collator.CompareString(a, b) }

// IsSpace reports whether r is whitespace in JavaScript (the set matched by \s and removed by trim()).
func IsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00a0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// Trim removes leading and trailing JavaScript whitespace (same as String.prototype.trim).
func Trim(s string) string { return strings.TrimFunc(s, IsSpace) }

// UTF16Len returns the string length JavaScript would report (UTF-16 code units, so emoji count as 2).
func UTF16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// TruncateUTF16 keeps at most max UTF-16 units of s, dropping a character instead of splitting it.
func TruncateUTF16(s string, max int) string {
	n := 0
	for i, r := range s {
		w := 1
		if r >= 0x10000 {
			w = 2
		}
		if n+w > max {
			return s[:i]
		}
		n += w
	}
	return s
}

// LowerASCII lower-cases only A-Z (JavaScript's /i flag folds ASCII letters only, unlike Go's Unicode case folding).
func LowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// GroupThousands formats an integer like (n).toLocaleString('en-US'), for example 2,000,000.
func GroupThousands(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		return "-" + s
	}
	return s
}

// pow10 returns 10^n as a big integer (n >= 0).
func pow10(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

// roundHalfUp returns the integer nearest to the exact value of r, picking the larger one on a tie (as the JS spec says).
func roundHalfUp(r *big.Rat) *big.Int {
	num, den := r.Num(), r.Denom()
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	if new(big.Int).Mul(rem, big.NewInt(2)).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}

// ratOf converts a finite float64 to its exact rational value.
func ratOf(x float64) *big.Rat { return new(big.Rat).SetFloat64(x) }

// possibleTie reports whether rounding x to the given number of fractional digits
// could be an exact half-way case, in which case JavaScript rounds up but Go's formatter rounds to even. It looks at the
// shortest decimal text of x: an exact tie must end in a 5 exactly one digit past the rounding position.
func possibleTie(x float64, fractionDigits int) bool {
	t := strconv.FormatFloat(math.Abs(x), 'f', -1, 64)
	dot := strings.IndexByte(t, '.')
	if dot < 0 {
		return false
	}
	return len(t)-dot-1 == fractionDigits+1 && t[len(t)-1] == '5'
}

// ToFixed reproduces Number.prototype.toFixed(digits) for finite numbers below 1e21.
func ToFixed(x float64, digits int) string {
	if x == 0 {
		x = 0 // turns -0 into 0, as JavaScript does
	}
	if !possibleTie(x, digits) {
		return strconv.FormatFloat(x, 'f', digits, 64)
	}
	neg := x < 0
	if neg {
		x = -x
	}
	r := new(big.Rat).Mul(ratOf(x), new(big.Rat).SetInt(pow10(digits)))
	s := roundHalfUp(r).String()
	if digits > 0 {
		for len(s) <= digits {
			s = "0" + s
		}
		s = s[:len(s)-digits] + "." + s[len(s)-digits:]
	}
	if neg {
		return "-" + s
	}
	return s
}

// digitsFast returns p significant digits of x (> 0) and the exponent of the first digit, using the standard formatter when
// no rounding tie is possible and the exact big-number path otherwise.
func digitsFast(x float64, p int) (string, int) {
	// A tie at p significant digits means p+1 significant digits in the shortest text, ending in 5.
	sh := strconv.FormatFloat(x, 'e', -1, 64)
	mant, _, _ := strings.Cut(sh, "e")
	digits := strings.Replace(mant, ".", "", 1)
	if len(digits) == p+1 && digits[len(digits)-1] == '5' {
		return sigDigits(x, p)
	}
	f := strconv.FormatFloat(x, 'e', p-1, 64)
	m, ex, _ := strings.Cut(f, "e")
	exp, _ := strconv.Atoi(ex)
	return strings.Replace(m, ".", "", 1), exp
}

// ToPrecision reproduces Number.prototype.toPrecision(p) for finite non-negative numbers.
func ToPrecision(x float64, p int) string {
	if x == 0 {
		if p > 1 {
			return "0." + strings.Repeat("0", p-1)
		}
		return "0"
	}
	digits, e := digitsFast(x, p)
	if e < -6 || e >= p {
		out := digits[:1]
		if p > 1 {
			out += "." + digits[1:]
		}
		return out + "e" + expSign(e)
	}
	if e == p-1 {
		return digits
	}
	if e >= 0 {
		return digits[:e+1] + "." + digits[e+1:]
	}
	return "0." + strings.Repeat("0", -(e+1)) + digits
}

// ToExponential reproduces Number.prototype.toExponential(fractionDigits) for finite non-negative numbers.
func ToExponential(x float64, fractionDigits int) string {
	if x == 0 {
		out := "0"
		if fractionDigits > 0 {
			out += "." + strings.Repeat("0", fractionDigits)
		}
		return out + "e+0"
	}
	digits, e := digitsFast(x, fractionDigits+1)
	out := digits[:1]
	if fractionDigits > 0 {
		out += "." + digits[1:]
	}
	return out + "e" + expSign(e)
}

// expSign formats an exponent the JavaScript way: always signed, no zero padding (e+5, e-15).
func expSign(e int) string {
	if e < 0 {
		return "-" + strconv.Itoa(-e)
	}
	return "+" + strconv.Itoa(e)
}

// sigDigits returns exactly p significant decimal digits of x (x > 0) and the decimal exponent e of the first digit.
func sigDigits(x float64, p int) (string, int) {
	r := ratOf(x)
	ratPow := func(n int) *big.Rat {
		if n >= 0 {
			return new(big.Rat).SetInt(pow10(n))
		}
		return new(big.Rat).SetFrac(big.NewInt(1), pow10(-n))
	}
	e := int(math.Floor(math.Log10(x)))
	for r.Cmp(ratPow(e)) < 0 {
		e--
	}
	for r.Cmp(ratPow(e+1)) >= 0 {
		e++
	}
	scaled := new(big.Rat).Quo(r, ratPow(e-p+1))
	n := roundHalfUp(scaled)
	if n.Cmp(pow10(p)) >= 0 {
		n.Quo(n, big.NewInt(10))
		e++
	}
	return n.String(), e
}

// Number formats a float64 like JavaScript's String(number): shortest digits, plain decimals between 1e-6 and 1e21.
func Number(x float64) string {
	switch {
	case math.IsNaN(x):
		return "NaN"
	case math.IsInf(x, 1):
		return "Infinity"
	case math.IsInf(x, -1):
		return "-Infinity"
	case x == 0:
		return "0"
	}
	neg := x < 0
	if neg {
		x = -x
	}
	e := strconv.FormatFloat(x, 'e', -1, 64) // d.ddde±xx
	mant, expStr, _ := strings.Cut(e, "e")
	digits := strings.Replace(mant, ".", "", 1)
	exp, _ := strconv.Atoi(expStr)
	k, n := len(digits), exp+1
	var out string
	switch {
	case k <= n && n <= 21:
		out = digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		out = digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		out = "0." + strings.Repeat("0", -n) + digits
	default:
		out = digits[:1]
		if k > 1 {
			out += "." + digits[1:]
		}
		out += "e" + expSign(n-1)
	}
	if neg {
		return "-" + out
	}
	return out
}

// RuneLen16 returns how many UTF-16 units one rune takes (used when slicing by JavaScript string length).
func RuneLen16(r rune) int {
	if r >= 0x10000 {
		return 2
	}
	return 1
}

// ValidUTF8 reports whether s is valid UTF-8 (input from files is checked before being treated as text).
func ValidUTF8(s string) bool { return utf8.ValidString(s) }

// String converts a decoded JSON value to text like JavaScript's String(value) (used in messages and for loosely typed fields).
func String(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return t
	case float64:
		return Number(t)
	case bool:
		return strconv.FormatBool(t)
	case []any:
		parts := make([]string, len(t))
		for i, e := range t {
			if e != nil {
				parts[i] = String(e)
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}

var (
	reDecimal = regexp.MustCompile(`^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?$`)
	reHex     = regexp.MustCompile(`^0[xX][0-9a-fA-F]+$`)
	reOct     = regexp.MustCompile(`^0[oO][0-7]+$`)
	reBin     = regexp.MustCompile(`^0[bB][01]+$`)
)

// ToNumber converts a decoded JSON value like JavaScript's Number(value): numeric strings parse, "" is 0, junk is NaN.
func ToNumber(v any) float64 {
	switch t := v.(type) {
	case nil:
		return 0
	case bool:
		if t {
			return 1
		}
		return 0
	case float64:
		return t
	case string:
		return stringToNumber(t)
	case []any:
		return stringToNumber(String(t))
	}
	return math.NaN()
}

// stringToNumber parses text like JavaScript's StringToNumber (whitespace trimmed; hex, octal, binary and Infinity accepted).
func stringToNumber(s string) float64 {
	s = Trim(s)
	switch {
	case s == "":
		return 0
	case s == "Infinity" || s == "+Infinity":
		return math.Inf(1)
	case s == "-Infinity":
		return math.Inf(-1)
	case reHex.MatchString(s):
		return parseBase(s[2:], 16)
	case reOct.MatchString(s):
		return parseBase(s[2:], 8)
	case reBin.MatchString(s):
		return parseBase(s[2:], 2)
	case reDecimal.MatchString(s):
		f, _ := strconv.ParseFloat(s, 64)
		return f
	}
	return math.NaN()
}

// parseBase parses digits in the given base into a float64 (large values lose precision, like JavaScript).
func parseBase(digits string, base int) float64 {
	n := 0.0
	for _, c := range digits {
		d := float64(strings.IndexRune("0123456789abcdef", c|0x20))
		n = n*float64(base) + d
	}
	return n
}

// EncodeURIComponent reproduces JavaScript's encodeURIComponent: everything except A-Z a-z 0-9 - _ . ! ~ * ' ( ) is %XX-encoded.
func EncodeURIComponent(s string) string {
	const unreserved = "-_.!~*'()"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte(unreserved, c) >= 0 {
			b.WriteByte(c)
		} else {
			b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(c)+256, 16)[1:]))
		}
	}
	return b.String()
}

// DecodeURIComponent reproduces decodeURIComponent; it reports false for malformed escapes or invalid UTF-8 (JavaScript throws).
func DecodeURIComponent(s string) (string, bool) {
	if !strings.Contains(s, "%") {
		return s, true
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			out = append(out, s[i])
			continue
		}
		if i+2 >= len(s) {
			return "", false
		}
		n, err := strconv.ParseUint(s[i+1:i+3], 16, 8)
		if err != nil {
			return "", false
		}
		out = append(out, byte(n))
		i += 2
	}
	if !utf8.Valid(out) {
		return "", false
	}
	return string(out), true
}

// FormEncode reproduces URLSearchParams serialisation of one value: A-Z a-z 0-9 * - . _ stay, space becomes +, the rest is %XX.
func FormEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("*-._", c) >= 0:
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(c)+256, 16)[1:]))
		}
	}
	return b.String()
}

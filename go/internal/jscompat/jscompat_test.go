package jscompat

import "testing"

// TestNumberFormatting checks the JavaScript number formats against values printed by Node (v22).
func TestNumberFormatting(t *testing.T) {
	fixed := []struct {
		x      float64
		digits int
		want   string
	}{{0.125, 2, "0.13"}, {1.005, 2, "1.00"}, {0.5, 0, "1"}, {2.5, 0, "3"}, {1.45, 1, "1.4"}, {99.95, 1, "100.0"}, {0.0005, 3, "0.001"}, {1e-7, 2, "0.00"}, {-1.5, 0, "-2"}}
	for _, c := range fixed {
		if got := ToFixed(c.x, c.digits); got != c.want {
			t.Errorf("ToFixed(%v,%d)=%q want %q", c.x, c.digits, got, c.want)
		}
	}
	prec := []struct {
		x    float64
		p    int
		want string
	}{{0.0996, 2, "0.10"}, {0.09995, 2, "0.10"}, {0.00125, 2, "0.0013"}, {0.001, 2, "0.0010"}, {0.5, 2, "0.50"}, {123456, 2, "1.2e+5"}, {1.5, 1, "2"}, {0, 3, "0.00"}, {1e-10, 2, "1.0e-10"}}
	for _, c := range prec {
		if got := ToPrecision(c.x, c.p); got != c.want {
			t.Errorf("ToPrecision(%v,%d)=%q want %q", c.x, c.p, got, c.want)
		}
	}
	exp := []struct {
		x    float64
		f    int
		want string
	}{{1.25e-5, 1, "1.3e-5"}, {9.96e-16, 1, "1.0e-15"}, {1e-15, 1, "1.0e-15"}, {0, 2, "0.00e+0"}, {123456, 3, "1.235e+5"}}
	for _, c := range exp {
		if got := ToExponential(c.x, c.f); got != c.want {
			t.Errorf("ToExponential(%v,%d)=%q want %q", c.x, c.f, got, c.want)
		}
	}
	a, b := 0.1, 0.2 // variables, so Go adds them at run time like JavaScript (constants would be exact)
	nums := map[float64]string{1e21: "1e+21", 1e-7: "1e-7", 123456789012345680000: "123456789012345680000", 0.000001: "0.000001", 1.5e-10: "1.5e-10", 100: "100", a + b: "0.30000000000000004", -0.5: "-0.5", 5e-324: "5e-324", 1.7976931348623157e308: "1.7976931348623157e+308"}
	for x, want := range nums {
		if got := Number(x); got != want {
			t.Errorf("Number(%v)=%q want %q", x, got, want)
		}
	}
}

// TestStrings checks whitespace, length and grouping helpers.
func TestStrings(t *testing.T) {
	if Trim("\u00a0\ufeff x \u2003\n") != "x" {
		t.Error("Trim should remove JavaScript whitespace including NBSP and BOM")
	}
	if UTF16Len("a😀b") != 4 {
		t.Error("emoji count as two UTF-16 units")
	}
	if TruncateUTF16("a😀b", 2) != "a" || TruncateUTF16("ab", 5) != "ab" {
		t.Error("TruncateUTF16 must not split a character")
	}
	if GroupThousands(2000000) != "2,000,000" || GroupThousands(999) != "999" || GroupThousands(-1234) != "-1,234" {
		t.Error("GroupThousands")
	}
	if LowerASCII("AbÇ") != "abÇ" {
		t.Error("LowerASCII must leave non-ASCII alone")
	}
	if LocaleCompare("a", "B") >= 0 || LocaleCompare("B", "a") <= 0 || LocaleCompare("x", "x") != 0 {
		t.Error("LocaleCompare should order letters ignoring case first")
	}
}

// Package stats holds the display helpers for enrichment statistics: significance buckets, ratios and number formatting.
package stats

import (
	"fmt"
	"math"
	"sort"

	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
	"github.com/reeper316099/PathwayScope/go/internal/model"
)

// Significance thresholds on the FDR (shown in the UI legend).
const (
	Strong   = 0.001
	Moderate = 0.01
	Weak     = 0.05
)

// Labels for the table columns. Reactome documents its multiple-testing correction as Benjamini-Hochberg.
const (
	FDRLabel    = "FDR (Benjamini-Hochberg)"
	PValueLabel = "p-value (hypergeometric, uncorrected)"
)

// PValueFloor is where Reactome's p-values bottom out (floating-point precision); smaller values are shown as a bound.
const PValueFloor = 1e-15

// NegLog10Cap caps -log10(p) so a floor-level value does not become infinite on a chart.
const NegLog10Cap = 15

// LegendRow is one line of the significance legend (the label never relies on colour alone).
type LegendRow struct{ Key, Label, Rule string }

// Legend returns the legend rows with the thresholds filled in.
func Legend() []LegendRow {
	return []LegendRow{
		{"strong", "Strong", "FDR < " + jscompat.Number(Strong)},
		{"moderate", "Moderate", "FDR < " + jscompat.Number(Moderate)},
		{"weak", "Weak", "FDR < " + jscompat.Number(Weak)},
		{"none", "Not significant", "FDR ≥ " + jscompat.Number(Weak)},
	}
}

// finite reports whether x is a real number (not NaN or infinite).
func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// SignificanceBucket maps an FDR to a bucket; ok is false (never "none") when the FDR is missing or invalid.
func SignificanceBucket(fdr float64) (bucket string, ok bool) {
	if !finite(fdr) || fdr < 0 || fdr > 1.0000001 {
		return "", false
	}
	switch {
	case fdr < Strong:
		return "strong", true
	case fdr < Moderate:
		return "moderate", true
	case fdr < Weak:
		return "weak", true
	}
	return "none", true
}

// FoundRatio is found/total; ok is false if total is not a positive number or found is negative.
func FoundRatio(found, total float64) (ratio float64, ok bool) {
	if !finite(found) || !finite(total) || total <= 0 || found < 0 {
		return 0, false
	}
	return found / total, true
}

// FormatPValue formats a p-value or FDR: a bound below the precision floor, plain decimals from 0.001, else scientific.
func FormatPValue(p float64) string {
	if !finite(p) || p < 0 {
		return "not available"
	}
	if p < PValueFloor {
		return "< 1e-15"
	}
	if p >= 0.001 {
		if p >= 0.1 {
			return jscompat.ToFixed(p, 2)
		}
		return jscompat.ToPrecision(p, 2)
	}
	return jscompat.ToExponential(p, 1)
}

// NegLog10 is -log10 of a p-value or FDR for charts, capped at NegLog10Cap; ok is false for invalid input.
func NegLog10(p float64) (value float64, ok bool) {
	if !finite(p) || p < 0 {
		return 0, false
	}
	return math.Min(NegLog10Cap, 0-math.Log10(math.Max(p, math.Pow(10, -NegLog10Cap)))), true
}

// FormatFoundTotal formats "found / total" with the ratio as a percentage, e.g. "7 / 86 (8.1%)".
func FormatFoundTotal(found, total float64) string {
	r, ok := FoundRatio(found, total)
	if !ok {
		return "not available"
	}
	return fmt.Sprintf("%s / %s (%s%%)", jscompat.Number(found), jscompat.Number(total), jscompat.ToFixed(r*100, 1))
}

// FormatShare formats a count and percentage like "48 of 50 (96.0%)" for mapped/unmapped summaries.
func FormatShare(part, whole float64) string {
	if !finite(part) || !finite(whole) || whole <= 0 {
		return "not available"
	}
	return fmt.Sprintf("%s of %s (%s%%)", jscompat.Number(part), jscompat.Number(whole), jscompat.ToFixed(part/whole*100, 1))
}

// CompareRows is the canonical row order (best FDR first; ties by more entities found, then by name); negative if a sorts first.
func CompareRows(a, b model.Row) int {
	if d := a.FDR - b.FDR; d != 0 && !math.IsNaN(d) {
		if d < 0 {
			return -1
		}
		return 1
	}
	if d := b.EntitiesFound - a.EntitiesFound; d != 0 {
		return d
	}
	return jscompat.LocaleCompare(a.Name, b.Name)
}

// SortRows sorts rows in place in the canonical order (stable, like JavaScript's Array.sort).
func SortRows(rows []model.Row) {
	sort.SliceStable(rows, func(i, j int) bool { return CompareRows(rows[i], rows[j]) < 0 })
}

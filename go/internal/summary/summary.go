// Package summary builds the "what this means" sentences from computed numbers only (no biological claims).
package summary

import (
	"fmt"

	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
	"github.com/reeper316099/PathwayScope/go/internal/model"
	"github.com/reeper316099/PathwayScope/go/internal/stats"
)

// UnmappedWarningFraction is the share of unmapped identifiers above which a warning is added.
const UnmappedWarningFraction = 0.2

// pct formats n/d as a percentage with one decimal, "0.0" when d is zero.
func pct(n, d int) string {
	if d > 0 {
		return jscompat.ToFixed(float64(n)/float64(d)*100, 1)
	}
	return "0.0"
}

// BuildInterpretation returns plain-text sentences describing an analysis session at an FDR cutoff (use stats.Weak by default).
func BuildInterpretation(s model.Session, fdrCutoff float64) []string {
	var lines []string
	submitted, unmapped := len(s.InputIdentifiers), len(s.UnmappedIdentifiers)
	mapped := max(0, submitted-unmapped)
	lines = append(lines, fmt.Sprintf("%d of %d submitted identifiers (%s%%) were mapped to Reactome entities; %d were not.", mapped, submitted, pct(mapped, submitted), unmapped))
	if submitted > 0 && float64(unmapped)/float64(submitted) > UnmappedWarningFraction {
		lines = append(lines, fmt.Sprintf("More than %s%% of the list could not be mapped, so the results describe only the mapped part of your list.", jscompat.Number(UnmappedWarningFraction*100)))
	}
	if len(s.Rows) == 0 {
		lines = append(lines, "Reactome returned no pathways with at least one matching entity, so there is nothing to test.")
	} else {
		var hits []model.Row
		for _, r := range s.Rows {
			if r.FDR < fdrCutoff {
				hits = append(hits, r)
			}
		}
		count := func(bucket string) int {
			n := 0
			for _, r := range hits {
				if r.Significance == bucket {
					n++
				}
			}
			return n
		}
		tested := fmt.Sprintf("%d listed", len(s.Rows))
		if s.PathwaysTested != nil {
			tested = fmt.Sprintf("%d", *s.PathwaysTested)
		}
		lines = append(lines, fmt.Sprintf("Reactome tested %s pathways that contain at least one of your entities. %d pass the FDR < %s cutoff you selected (strong %d, moderate %d, weak %d).", tested, len(hits), jscompat.Number(fdrCutoff), count("strong"), count("moderate"), count("weak")))
		if len(hits) > 0 {
			best := hits[0]
			lines = append(lines, fmt.Sprintf("The first pathway in the results (best FDR, ties broken by more entities found) is \"%s\": %d of its %d entities were found in your list (FDR %s, uncorrected p %s).", best.Name, best.EntitiesFound, best.EntitiesTotal, stats.FormatPValue(best.FDR), stats.FormatPValue(best.PValue)))
		}
		floored := 0
		for _, r := range s.Rows {
			if r.PValue < stats.PValueFloor {
				floored++
			}
		}
		if floored > 0 {
			lines = append(lines, fmt.Sprintf("%d pathways sit at Reactome's numerical precision floor (p < 1e-15). Their order relative to each other is not a meaningful ranking.", floored))
		}
	}
	lines = append(lines, fmt.Sprintf("Significance labels: strong FDR < %s, moderate FDR < %s, weak FDR < %s. FDR (Benjamini-Hochberg) controls the expected share of false hits among the pathways called significant.", jscompat.Number(stats.Strong), jscompat.Number(stats.Moderate), jscompat.Number(stats.Weak)))
	lines = append(lines, "Over-representation results are hypothesis-generating, not proof. They depend on the background set and on how your identifiers were mapped.")
	return lines
}

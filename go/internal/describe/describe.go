// Package describe turns an API request into a short human-readable label and a kind used to group stored data.
package describe

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
)

// Kinds a request can belong to.
var kinds = map[string]bool{"gene": true, "pathway": true, "analysis": true, "shared": true, "other": true}

// IsKind reports whether value is a known kind.
func IsKind(value string) bool { return kinds[value] }

// Result is the label shown in "Manage stored data" and the kind used for grouping.
type Result struct{ Label, Kind string }

var (
	reMapping      = regexp.MustCompile(`/data/mapping/UniProt/([^/]+)/pathways$`)
	reInteractors  = regexp.MustCompile(`/interactors/static/molecule/([^/]+)/(summary|details)$`)
	reQuery        = regexp.MustCompile(`/data/query/(R-[A-Z]{3}-[0-9]+)$`)
	reParticipants = regexp.MustCompile(`/data/participants/(R-[A-Z]{3}-[0-9]+)/`)
	reDiagram      = regexp.MustCompile(`/exporter/diagram/(R-[A-Z]{3}-[0-9]+)\.svg$`)
	reFound        = regexp.MustCompile(`/AnalysisService/token/[^/]+/found/entities/(R-[A-Z]{3}-[0-9]+)$`)
	reNotFound     = regexp.MustCompile(`/AnalysisService/token/[^/]+/notFound$`)
	reToken        = regexp.MustCompile(`/AnalysisService/token/[^/]+$`)
	reUniprot      = regexp.MustCompile(`/uniprotkb/([^/]+)$`)
	reTerm         = regexp.MustCompile(`^([^\[\s]+)\[gene\]`)
)

// tidy removes control characters and shortens a label to 120 characters.
func tidy(text string) string {
	var b strings.Builder
	for _, r := range text {
		if r >= ' ' {
			b.WriteRune(r)
		}
	}
	return jscompat.TruncateUTF16(b.String(), 120)
}

// normalizeURL applies the URL parser's input clean-up that JavaScript does: surrounding control characters and spaces are
// stripped, tabs and newlines are removed, and other control characters are percent-encoded.
func normalizeURL(raw string) string {
	raw = strings.TrimFunc(raw, func(r rune) bool { return r <= 0x20 })
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, "%%%02X", r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Request returns the label and kind for a request; unknown requests get a generic label (never an empty one).
func Request(method, rawURL, body string) Result {
	u, err := url.Parse(normalizeURL(rawURL))
	if err != nil || u.Host == "" {
		return Result{"Cached response", "other"}
	}
	host, p, q := u.Hostname(), u.Path, u.Query()
	make := func(label, kind string) Result { return Result{tidy(label), kind} }

	if host == "reactome.org" {
		if strings.HasSuffix(p, "/search/query") {
			term := "?"
			if q.Has("query") {
				term = q.Get("query")
			}
			return make("Gene search: "+term, "gene")
		}
		if m := reMapping.FindStringSubmatch(p); m != nil {
			return make("Pathways of protein "+m[1], "gene")
		}
		if m := reInteractors.FindStringSubmatch(p); m != nil {
			return make(fmt.Sprintf("Interactors of protein %s (%s)", m[1], m[2]), "gene")
		}
		if m := reQuery.FindStringSubmatch(p); m != nil {
			return make("Pathway details: "+m[1], "pathway")
		}
		if m := reParticipants.FindStringSubmatch(p); m != nil {
			return make("Pathway participants: "+m[1], "pathway")
		}
		if strings.Contains(p, "/data/eventsHierarchy/") {
			return make("Pathway hierarchy (all human pathways)", "shared")
		}
		if m := reDiagram.FindStringSubmatch(p); m != nil {
			suffix := ""
			if q.Has("token") {
				suffix = " (with analysis highlighting)"
			}
			return make("Pathway diagram: "+m[1]+suffix, "pathway")
		}
		if strings.HasSuffix(p, "/data/database/info") {
			return make("Reactome release information", "shared")
		}
		if strings.Contains(p, "/AnalysisService/identifiers/") {
			count := 0
			for _, line := range regexp.MustCompile(`\r\n|\r|\n`).Split(body, -1) {
				if jscompat.Trim(line) != "" && !strings.HasPrefix(line, "#") {
					count++
				}
			}
			plural := "s"
			if count == 1 {
				plural = ""
			}
			return make(fmt.Sprintf("Enrichment analysis (%d identifier%s)", count, plural), "analysis")
		}
		if m := reFound.FindStringSubmatch(p); m != nil {
			return make("Your genes found in pathway "+m[1], "analysis")
		}
		if reNotFound.MatchString(p) {
			return make("Unmapped identifiers of an analysis", "analysis")
		}
		if reToken.MatchString(p) {
			return make("Enrichment analysis results", "analysis")
		}
	}
	if host == "rest.uniprot.org" {
		if m := reUniprot.FindStringSubmatch(p); m != nil {
			return make("Protein name: "+m[1], "gene")
		}
	}
	if host == "eutils.ncbi.nlm.nih.gov" {
		if m := reTerm.FindStringSubmatch(q.Get("term")); m != nil {
			return make("ClinVar record count: "+m[1], "gene")
		}
	}
	return make(fmt.Sprintf("Cached %s response from %s", method, host), "other")
}

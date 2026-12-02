// Package genelist parses and cleans a pasted gene list: delimiters, Excel columns, header row, quotes, duplicates, identifier types.
package genelist

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
)

// Limits: our own identifier cap (Reactome accepted 20,000 in testing; 5,000 keeps the UI responsive) and a pre-parse size guard.
const (
	MaxIdentifiers = 5000
	MaxInputChars  = 2_000_000
)

// Patterns are written in lower case and applied to ASCII-lower-cased input, which is what JavaScript's /i flag does here.
var (
	reEnsembl  = regexp.MustCompile(`^ens[a-z]{0,6}[gtp][0-9]{11}(\.[0-9]+)?$`)
	reUniprot  = regexp.MustCompile(`^([opq][0-9][a-z0-9]{3}[0-9]|[a-nr-z][0-9]([a-z][a-z0-9]{2}[0-9]){1,2})(-[0-9]+)?$`)
	reEntrez   = regexp.MustCompile(`^[0-9]{1,9}$`)
	reSymbol   = regexp.MustCompile(`^[a-z][a-z0-9._@-]*$`)
	reHistone  = regexp.MustCompile(`^h[1-4][a-z]{1,2}[a-z0-9]*[0-9]{1,2}$`)
	reHeader   = regexp.MustCompile(`^(genes?|symbols?|gene[ _-]?(symbols?|names?|ids?)|hgnc([ _-]?symbols?)?|ids?|identifiers?|names?|uniprot(_?ids?|[ _-]?accessions?)?|accessions?|ensembl([ _-]?(gene)?([ _-]?ids?)?)?|entrez([ _-]?(gene)?([ _-]?ids?)?)?)$`)
	reNumeric  = regexp.MustCompile(`^[-+]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][-+]?[0-9]+)?$`)
	reNewlines = regexp.MustCompile(`\r\n|\r|\n`)
)

// looksLikeIdentifier is ^[A-Za-z0-9][A-Za-z0-9._:@/-]*$ without the regular-expression overhead.
func looksLikeIdentifier(t string) bool {
	if t == "" {
		return false
	}
	for i := 0; i < len(t); i++ {
		c := t[i]
		alnum := c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if alnum {
			continue
		}
		if i == 0 {
			return false
		}
		switch c {
		case '.', '_', ':', '@', '/', '-':
		default:
			return false
		}
	}
	return true
}

// isQuote reports whether r is one of the quote characters trimmed from the ends of a token.
func isQuote(r rune) bool {
	switch r {
	case '"', '\'', '`', '‘', '’', '“', '”':
		return true
	}
	return false
}

// Result is everything the UI needs after a gene list was parsed. DetectedTypes keeps the order types were first seen.
type Result struct {
	Identifiers       []string
	DuplicatesRemoved int
	Warnings          []string
	DetectedTypes     []TypeCount
	Ignored           []string
	HeaderRemoved     bool
	TooLarge          bool
}

// TypeCount is how many identifiers of one detected type were found.
type TypeCount struct {
	Type  string
	Count int
}

// count returns the number of identifiers detected for a type (0 if none).
func (r *Result) count(t string) int {
	for _, tc := range r.DetectedTypes {
		if tc.Type == t {
			return tc.Count
		}
	}
	return 0
}

// DetectIdentifierType classifies one identifier as ensembl, uniprot, entrez, symbol or unknown.
// Histone gene symbols (H2BC21, H2AC6, H4C3...) collide with the UniProt accession pattern; real lists use them as symbols.
func DetectIdentifierType(id string) string {
	l := jscompat.LowerASCII(id)
	if reHistone.MatchString(l) {
		return "symbol"
	}
	switch {
	case reEnsembl.MatchString(l):
		return "ensembl"
	case reUniprot.MatchString(l):
		return "uniprot"
	case reEntrez.MatchString(l):
		return "entrez"
	case reSymbol.MatchString(l):
		return "symbol"
	}
	return "unknown"
}

// stripBom removes a leading byte-order mark (Excel/Notepad exports add one; Reactome would not recognise the first gene).
func stripBom(text string) string { return strings.TrimPrefix(text, string(rune(0xfeff))) }

// cleanToken trims whitespace, the BOM and surrounding quotes from one raw token.
func cleanToken(raw string) string {
	s := jscompat.Trim(stripBom(raw))
	s = strings.TrimLeftFunc(s, isQuote)
	s = strings.TrimRightFunc(s, isQuote)
	return jscompat.Trim(s)
}

// splitCells splits a line on tabs (or on , and ; when the line has no tabs), keeping empty cells.
func splitCells(line string) []string {
	if strings.Contains(line, "\t") {
		return strings.Split(line, "\t")
	}
	var cells []string
	start := 0
	for i := 0; i < len(line); i++ {
		if line[i] == ',' || line[i] == ';' {
			cells = append(cells, line[start:i])
			start = i + 1
		}
	}
	return append(cells, line[start:])
}

// firstColumnIfTable detects a pasted table (a header or numeric data columns) and returns its first column, else nil.
func firstColumnIfTable(lines []string) []string {
	if len(lines) < 2 {
		return nil
	}
	rows := make([][]string, len(lines))
	for i, l := range lines {
		rows[i] = splitCells(l)
	}
	width := len(rows[0])
	if width < 2 {
		return nil
	}
	for _, r := range rows {
		if len(r) != width {
			return nil
		}
	}
	header := reHeader.MatchString(jscompat.LowerASCII(cleanToken(rows[0][0])))
	data := rows
	if header {
		data = rows[1:]
	}
	var other []string
	for _, r := range data {
		for _, c := range r[1:] {
			if jscompat.Trim(c) != "" {
				other = append(other, c)
			}
		}
	}
	numeric := 0
	for _, c := range other {
		if reNumeric.MatchString(jscompat.Trim(c)) {
			numeric++
		}
	}
	if header || (len(other) > 0 && float64(numeric)/float64(len(other)) >= 0.8) {
		col := make([]string, len(rows))
		for i, r := range rows {
			col[i] = r[0]
		}
		return col
	}
	return nil
}

// splitTokens splits text on JavaScript whitespace, commas and semicolons, dropping empty pieces.
func splitTokens(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return jscompat.IsSpace(r) || r == ',' || r == ';' })
}

// Parse turns pasted text into a clean identifier list plus everything the UI should tell the user.
func Parse(text string, maxIdentifiers int) Result {
	var res Result
	if jscompat.Trim(text) == "" {
		res.Warnings = append(res.Warnings, "No identifiers found.")
		return res
	}
	if jscompat.UTF16Len(text) > MaxInputChars {
		res.TooLarge = true
		res.Warnings = append(res.Warnings, fmt.Sprintf("The pasted text is too large (over %s characters).", jscompat.GroupThousands(MaxInputChars)))
		return res
	}

	var body []string
	for _, l := range reNewlines.Split(stripBom(text), -1) {
		if jscompat.Trim(l) == "" {
			continue
		}
		if strings.HasPrefix(jscompat.Trim(l), "#") {
			res.HeaderRemoved = true
			continue
		}
		body = append(body, l)
	}

	var raw []string
	if column := firstColumnIfTable(body); column != nil {
		raw = column
		res.Warnings = append(res.Warnings, "Multiple columns detected: using the first column as identifiers and ignoring the rest.")
	} else {
		raw = splitTokens(strings.Join(body, "\n"))
	}
	var tokens []string
	for _, t := range raw {
		if c := cleanToken(t); c != "" {
			tokens = append(tokens, c)
		}
	}
	if len(tokens) > 0 && reHeader.MatchString(jscompat.LowerASCII(tokens[0])) {
		tokens = tokens[1:]
		res.HeaderRemoved = true
	}

	seen := map[string]bool{}
	for _, token := range tokens {
		if !looksLikeIdentifier(token) {
			res.Ignored = append(res.Ignored, token)
			continue
		}
		key := strings.ToUpper(token)
		if seen[key] {
			res.DuplicatesRemoved++
			continue
		}
		seen[key] = true
		res.Identifiers = append(res.Identifiers, token)
		t := DetectIdentifierType(token)
		found := false
		for i := range res.DetectedTypes {
			if res.DetectedTypes[i].Type == t {
				res.DetectedTypes[i].Count++
				found = true
			}
		}
		if !found {
			res.DetectedTypes = append(res.DetectedTypes, TypeCount{t, 1})
		}
	}

	if n := len(res.Ignored); n > 0 {
		sample := strings.Join(res.Ignored[:min(5, n)], ", ")
		more := ""
		if n > 5 {
			more = ", …"
		}
		noun := "entries"
		if n == 1 {
			noun = "entry"
		}
		res.Warnings = append(res.Warnings, fmt.Sprintf("Ignored %d %s that do not look like identifiers (%s%s).", n, noun, sample, more))
	}
	if len(res.DetectedTypes) > 1 {
		parts := make([]string, len(res.DetectedTypes))
		for i, tc := range res.DetectedTypes {
			parts[i] = fmt.Sprintf("%d %s", tc.Count, tc.Type)
		}
		res.Warnings = append(res.Warnings, fmt.Sprintf("Mixed identifier types detected (%s). Reactome can map mixed lists, but results are easier to interpret with one type.", strings.Join(parts, ", ")))
	}
	if res.count("entrez") > 0 {
		res.Warnings = append(res.Warnings, "Entrez IDs map less reliably in Reactome (for example, 7157 for TP53 was not recognised in our testing). Gene symbols or UniProt accessions are recommended.")
	}
	if n := res.count("unknown"); n > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%d identifier(s) have an unrecognised format and may be reported as unmapped.", n))
	}
	if len(res.Identifiers) > maxIdentifiers {
		res.TooLarge = true
		res.Warnings = append(res.Warnings, fmt.Sprintf("This list has %s identifiers, which is over the limit of %s. Please shorten it.", jscompat.GroupThousands(len(res.Identifiers)), jscompat.GroupThousands(maxIdentifiers)))
	}
	if len(res.Identifiers) == 0 {
		res.Warnings = append(res.Warnings, "No identifiers found.")
	}
	return res
}

// ValidText reports whether the text is valid UTF-8 (invalid bytes would otherwise be silently altered).
func ValidText(text string) bool { return utf8.ValidString(text) }

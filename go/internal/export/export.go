// Package export writes CSV (RFC 4180 escaping, spreadsheet-formula safe) and reads/writes validated session files.
package export

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
	"github.com/reeper316099/PathwayScope/go/internal/model"
	"github.com/reeper316099/PathwayScope/go/internal/stats"
)

// Session file identity and size limits.
const (
	SessionFormat  = "pathwayscope-session"
	SessionVersion = 1
	maxRows        = 20_000
	maxIdentifiers = 50_000
	maxFieldLength = 2_000_000
)

var (
	reStID  = regexp.MustCompile(`^R-[A-Z]{3}-[0-9]+(\.[0-9]+)?$`)
	reToken = regexp.MustCompile(`^[A-Za-z0-9+/]{8,100}={0,2}$`)
)

// SessionError is an error for malformed session files, with a message that is safe to show the user.
type SessionError struct{ Message string }

// Error returns the user-safe message.
func (e *SessionError) Error() string { return e.Message }

// needsQuotes reports whether text contains a comma, quote or line break.
func needsQuotes(text string) bool { return strings.ContainsAny(text, "\",\r\n") }

// looksLikeFormula reports whether text starts with a character spreadsheets treat as a formula (= + - @ tab CR).
func looksLikeFormula(text string) bool {
	return text != "" && strings.IndexByte("=+-@\t\r", text[0]) >= 0
}

// CSVCell escapes one CSV cell: nil becomes empty, text is quoted when needed, and formula-looking text is defused.
func CSVCell(value any) string {
	var text string
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		text = v
		if looksLikeFormula(text) {
			text = "'" + text
		}
	case float64:
		text = jscompat.Number(v)
	case int:
		text = fmt.Sprint(v)
	default:
		text = fmt.Sprint(v)
	}
	if needsQuotes(text) {
		return `"` + strings.ReplaceAll(text, `"`, `""`) + `"`
	}
	return text
}

// Column defines one CSV column: its header and how to read the value from a row.
type Column struct {
	Header string
	Value  func(model.Row) any
}

// ToCSV builds a CSV string; lines end in CRLF per RFC 4180.
func ToCSV(columns []Column, rows []model.Row) string {
	cells := make([]string, len(columns))
	for i, c := range columns {
		cells[i] = CSVCell(c.Header)
	}
	lines := []string{strings.Join(cells, ",")}
	for _, row := range rows {
		cells = make([]string, len(columns))
		for i, c := range columns {
			cells[i] = CSVCell(c.Value(row))
		}
		lines = append(lines, strings.Join(cells, ","))
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}

// EnrichmentColumns are the columns of the enrichment results export (numbers stay numbers; missing values are "not available").
var EnrichmentColumns = []Column{
	{"Pathway ID", func(r model.Row) any { return r.StID }},
	{"Pathway name", func(r model.Row) any { return r.Name }},
	{"Entities found", func(r model.Row) any { return r.EntitiesFound }},
	{"Entities total", func(r model.Row) any { return r.EntitiesTotal }},
	{"Ratio (found/total)", func(r model.Row) any { return r.Ratio }},
	{stats.PValueLabel, func(r model.Row) any { return r.PValue }},
	{stats.FDRLabel, func(r model.Row) any { return r.FDR }},
	{"Significance", func(r model.Row) any { return r.Significance }},
	{"Found identifiers", func(r model.Row) any {
		if r.FoundIdentifiers == nil {
			return "not available"
		}
		return strings.Join(r.FoundIdentifiers, ";")
	}},
}

// EnrichmentToCSV converts enrichment rows to CSV text.
func EnrichmentToCSV(rows []model.Row) string { return ToCSV(EnrichmentColumns, rows) }

// ISOTime formats a time like JavaScript's Date.toISOString (UTC, milliseconds, trailing Z).
func ISOTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// nonNil returns an empty slice instead of nil so JSON shows [] and not null.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// SerializeSession writes a session to the JSON text saved to disk (two-space indent, like the JavaScript version).
func SerializeSession(s model.Session, now time.Time) (string, error) {
	s.InputIdentifiers = nonNil(s.InputIdentifiers)
	s.UnmappedIdentifiers = nonNil(s.UnmappedIdentifiers)
	if s.Rows == nil {
		s.Rows = []model.Row{}
	}
	file := struct {
		Format  string        `json:"format"`
		Version int           `json:"version"`
		SavedAt string        `json:"savedAt"`
		Session model.Session `json:"session"`
	}{SessionFormat, SessionVersion, ISOTime(now), s}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(file); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

type obj = map[string]any

// must returns a SessionError unless the condition holds.
func must(ok bool, message string) {
	if !ok {
		panic(&SessionError{message})
	}
}

// isObj reports whether v is a JSON object.
func isObj(v any) bool { _, ok := v.(obj); return ok }

// isNum reports whether v is a JSON number.
func isNum(v any) bool {
	f, ok := v.(float64)
	return ok && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// isNonNegInt reports whether v is a whole, non-negative JSON number (5 and 5.0 both count, as in JavaScript).
func isNonNegInt(v any) bool {
	f, ok := v.(float64)
	return ok && f >= 0 && f == math.Trunc(f) && f <= 1<<53
}

// isStrArray reports whether v is an array of at most max short strings (under 500 UTF-16 units each).
func isStrArray(v any, max int) bool {
	a, ok := v.([]any)
	if !ok || len(a) > max {
		return false
	}
	for _, e := range a {
		s, ok := e.(string)
		if !ok || jscompat.UTF16Len(s) >= 500 {
			return false
		}
	}
	return true
}

// strs converts a validated array of strings to a slice.
func strs(v any) []string {
	a := v.([]any)
	out := make([]string, len(a))
	for i, e := range a {
		out[i] = e.(string)
	}
	return out
}

// intPtr converts a validated whole number (or nil) to a pointer.
func intPtr(v any) *int {
	if f, ok := v.(float64); ok {
		n := int(f)
		return &n
	}
	return nil
}

// strPtr converts a validated string (or nil) to a pointer.
func strPtr(v any) *string {
	if s, ok := v.(string); ok {
		return &s
	}
	return nil
}

// validDate reports whether a string is a date the app understands (ISO 8601 / RFC 3339, with or without time zone).
func validDate(s string) bool {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02"} {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}

// cleanRow validates one row and returns a clean copy (the significance bucket is recomputed, never trusted).
func cleanRow(v any, index int) model.Row {
	n := index + 1
	r, ok := v.(obj)
	must(ok, fmt.Sprintf("Row %d is not an object.", n))
	stID, ok := r["stId"].(string)
	must(ok && reStID.MatchString(stID), fmt.Sprintf("Row %d has an invalid pathway ID.", n))
	name, ok := r["name"].(string)
	must(ok && jscompat.UTF16Len(name) < 1000, fmt.Sprintf("Row %d has an invalid name.", n))
	must(isNonNegInt(r["entitiesFound"]) && isNonNegInt(r["entitiesTotal"]), fmt.Sprintf("Row %d has invalid entity counts.", n))
	must(isNum(r["ratio"]) && isNum(r["pValue"]) && isNum(r["fdr"]), fmt.Sprintf("Row %d has invalid statistics.", n))
	sig, _ := r["significance"].(string)
	must(sig == "strong" || sig == "moderate" || sig == "weak" || sig == "none", fmt.Sprintf("Row %d has an invalid significance label.", n))
	found := r["foundIdentifiers"]
	must(found == nil && hasKey(r, "foundIdentifiers") || isStrArray(found, 100_000), fmt.Sprintf("Row %d has invalid found identifiers.", n))
	fdr := r["fdr"].(float64)
	bucket, ok := stats.SignificanceBucket(fdr)
	if !ok {
		bucket = "none"
	}
	row := model.Row{StID: stID, Name: name, EntitiesFound: int(r["entitiesFound"].(float64)), EntitiesTotal: int(r["entitiesTotal"].(float64)),
		Ratio: r["ratio"].(float64), PValue: r["pValue"].(float64), FDR: fdr, Significance: bucket}
	if found != nil {
		row.FoundIdentifiers = strs(found)
	}
	return row
}

// hasKey reports whether a JSON object has the key (so a missing value differs from an explicit null).
func hasKey(o obj, key string) bool { _, ok := o[key]; return ok }

// ParseSession parses and strictly validates session file text; it returns a *SessionError for anything malformed.
func ParseSession(text string) (session model.Session, err error) {
	defer func() {
		if r := recover(); r != nil {
			se, ok := r.(*SessionError)
			if !ok {
				panic(r)
			}
			err = se
		}
	}()
	must(text != "" && jscompat.UTF16Len(text) <= maxFieldLength*10, "The file is empty or too large.")
	var file any
	if json.Unmarshal([]byte(text), &file) != nil {
		panic(&SessionError{"This file is not valid JSON."})
	}
	f, ok := file.(obj)
	must(ok && f["format"] == SessionFormat, "This is not a PathwayScope session file.")
	must(f["version"] == float64(SessionVersion), fmt.Sprintf("Unsupported session version: %s.", jsStringOrUndefined(f, "version")))
	s, ok := f["session"].(obj)
	must(ok, "The session data is missing.")
	id, ok := s["id"].(string)
	must(ok && len(id) > 0 && jscompat.UTF16Len(id) < 100, "Invalid session id.")
	createdAt, ok := s["createdAt"].(string)
	must(ok && validDate(createdAt), "Invalid creation date.")
	must(isStrArray(s["inputIdentifiers"], maxIdentifiers), "Invalid input identifiers.")
	must(isStrArray(s["unmappedIdentifiers"], maxIdentifiers), "Invalid unmapped identifiers.")
	p, ok := s["parameters"].(obj)
	must(ok, "Invalid parameters.")
	for _, k := range []string{"projectToHuman", "includeInteractors", "includeDisease"} {
		_, isBool := p[k].(bool)
		must(isBool, "Invalid analysis options.")
	}
	for _, k := range []string{"minSize", "maxSize"} {
		must(hasKey(p, k) && (p[k] == nil || isNonNegInt(p[k])), "Invalid pathway size limits.")
	}
	token := s["reactomeToken"]
	tokenStr, isStr := token.(string)
	must((hasKey(s, "reactomeToken") && token == nil) || (isStr && reToken.MatchString(tokenStr)), "Invalid Reactome token.")
	version := s["dataVersion"]
	versionStr, isStr2 := version.(string)
	must((hasKey(s, "dataVersion") && version == nil) || (isStr2 && jscompat.UTF16Len(versionStr) < 100), "Invalid data version.")
	rows, isArr := s["rows"].([]any)
	must(isArr && len(rows) <= maxRows, "Invalid results table.")
	must(s["backgroundEntities"] == nil || isNonNegInt(s["backgroundEntities"]), "Invalid background size.")
	must(s["pathwaysTested"] == nil || isNonNegInt(s["pathwaysTested"]), "Invalid pathway count.")

	out := model.Session{
		ID: id, CreatedAt: createdAt,
		InputIdentifiers: strs(s["inputIdentifiers"]), UnmappedIdentifiers: strs(s["unmappedIdentifiers"]),
		Parameters: model.Parameters{
			ProjectToHuman: p["projectToHuman"].(bool), IncludeInteractors: p["includeInteractors"].(bool), IncludeDisease: p["includeDisease"].(bool),
			MinSize: intPtr(p["minSize"]), MaxSize: intPtr(p["maxSize"]),
		},
		ReactomeToken: strPtr(token), DataVersion: strPtr(version),
		BackgroundEntities: intPtr(s["backgroundEntities"]), PathwaysTested: intPtr(s["pathwaysTested"]),
		Rows: make([]model.Row, len(rows)),
	}
	for i, r := range rows {
		out.Rows[i] = cleanRow(r, i)
	}
	return out, nil
}

// jsStringOrUndefined renders a possibly missing field like JavaScript's String(value) ("undefined" when absent).
func jsStringOrUndefined(o obj, key string) string {
	v, ok := o[key]
	if !ok {
		return "undefined"
	}
	return jscompat.String(v)
}

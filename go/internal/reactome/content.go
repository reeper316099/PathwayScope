package reactome

import (
	"context"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/api"
	"github.com/reeper316099/PathwayScope/go/internal/hierarchy"
	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
	"github.com/reeper316099/PathwayScope/go/internal/jsonq"
)

// Service addresses and identifiers.
const (
	ContentBase = "https://reactome.org/ContentService"
	HumanTaxID  = "9606"
)

// ExamplePathwayIDs are real Reactome pathways whose participants become the example gene lists (names are fetched, never hard-coded).
var ExamplePathwayIDs = []string{"R-HSA-6804757", "R-HSA-69473", "R-HSA-109581"}

var (
	stIDRe      = regexp.MustCompile(`^R-[A-Z]{3}-[0-9]+$`)
	accessionRe = regexp.MustCompile(`^[A-Za-z0-9-]{4,15}$`)
	reRecName   = regexp.MustCompile(`(?i)recommendedName:` + jsSpace + `*([^\n\r\x{2028}\x{2029}]+?)(?:` + jsSpace + `+ecNumber|` + jsSpace + `+alternativeName:|` + jsSpace + `+shortName:|` + jsSpace + `+includes:|` + jsSpace + `+contains:|$)`)
)

// Client talks to Reactome through a Getter.
type Client struct {
	G     api.Getter
	Now   func() time.Time // replaceable in tests (defaults to the real clock)
	NewID func() string    // replaceable in tests (defaults to a random UUID)
}

// Options carry per-call settings shared by every request of one user action.
type Options struct {
	Owners []string // library items the cached responses belong to
}

// req builds a GET request with the content cache lifetime.
func req(url string, ttl int, o Options) api.Request {
	return api.Request{URL: url, TTLSeconds: ttl, Owners: o.Owners}
}

// orNull makes a 404 mean "nothing found" (absent) instead of an error; other errors still fail.
func orNull(v jsonq.V, _ api.Reply, err error) (jsonq.V, error) {
	var he *api.HTTPError
	if errors.As(err, &he) && he.IsNotFound() {
		return jsonq.V{}, nil
	}
	return v, err
}

// checkStID rejects a malformed stable ID (it goes into a URL path).
func checkStID(stID string) error {
	if !stIDRe.MatchString(stID) {
		return &api.ArgError{Message: "Invalid Reactome stable ID: " + stID}
	}
	return nil
}

// Pathway is the app's shape of a Reactome pathway.
type Pathway struct {
	StID          string   `json:"stId"`
	Name          string   `json:"name"`
	Summary       *string  `json:"summary"`
	IsLowestLevel bool     `json:"isLowestLevel"`
	HasDiagram    bool     `json:"hasDiagram"`
	ParentStIDs   []string `json:"parentStIds"`
	ChildStIDs    []string `json:"childStIds"`
}

// toPathway converts a raw Content Service pathway object into the app's Pathway shape.
func toPathway(raw jsonq.V, lowest bool, summary *string, children []string) Pathway {
	f := raw.Pick("displayName", "name", "stId", "hasDiagram")
	src := f[0]
	if src.IsNull() {
		src = f[1].Idx(0)
	}
	if children == nil {
		children = []string{}
	}
	return Pathway{
		StID: f[2].StrOr(""), Name: StripHTML(src.StrOr("")), Summary: summary, IsLowestLevel: lowest,
		HasDiagram: f[3].IsTrue(), ParentStIDs: []string{}, ChildStIDs: children,
	}
}

// GeneMatch is the human gene a search term refers to.
type GeneMatch struct {
	Symbol           string `json:"symbol"`
	UniprotAccession any    `json:"uniprotAccession"`
	EntityStIDs      []any  `json:"entityStIds"`
	IsAlias          bool   `json:"isAlias"`
}

// SearchGene finds the human gene a symbol refers to; it returns nil when nothing (or nothing unambiguous) matches.
func (c *Client) SearchGene(ctx context.Context, input string, o Options) (*GeneMatch, error) {
	if !IsValidSymbolInput(input) {
		return nil, nil
	}
	query := jscompat.Trim(input)
	url := ContentBase + "/search/query?query=" + jscompat.EncodeURIComponent(query) + "&species=" + jscompat.EncodeURIComponent("Homo sapiens") + "&types=Protein&cluster=true"
	data, err := orNull(api.JSON(ctx, c.G, req(url, api.ContentTTL, o)))
	if err != nil {
		return nil, err
	}
	type entry struct {
		stID      any
		symbol    string
		accession any    // the identifier as Reactome sent it (normally text)
		key       string // identity of the accession, like JavaScript's Set / === (type-aware)
	}
	var entries []entry
	for _, group := range data.Get("results").Arr() {
		for _, e := range group.Get("entries").Arr() {
			f := e.Pick("databaseName", "referenceIdentifier", "stId", "referenceName")
			if db, _ := f[0].Str(); db != "UniProt" || !f[1].Truthy() {
				continue
			}
			acc := f[1].Raw()
			entries = append(entries, entry{f[2].OrNull(), StripHTML(f[3].StrOr("")), acc, identityKey(acc, len(entries))})
		}
	}
	if len(entries) == 0 {
		return nil, nil
	}
	var exact []entry
	accessions := map[string]bool{}
	for _, e := range entries {
		accessions[e.key] = true
		if strings.ToUpper(e.symbol) == strings.ToUpper(query) {
			exact = append(exact, e)
		}
	}
	var chosen *entry
	switch {
	case len(exact) > 0:
		chosen = &exact[0]
	case len(accessions) == 1:
		chosen = &entries[0]
	default:
		return nil, nil
	}
	ids := []any{}
	for _, e := range entries {
		if e.key == chosen.key && len(ids) < 10 {
			ids = append(ids, e.stID)
		}
	}
	return &GeneMatch{Symbol: chosen.symbol, UniprotAccession: chosen.accession, EntityStIDs: ids, IsAlias: len(exact) == 0}, nil
}

// identityKey makes a comparison key for a JSON value: equal scalars of the same type share a key; objects and arrays never do.
func identityKey(v any, n int) string {
	switch t := v.(type) {
	case string:
		return "s:" + t
	case float64:
		return "n:" + jscompat.Number(t)
	case bool:
		return "b:" + strconv.FormatBool(t)
	}
	return "o:" + strconv.Itoa(n)
}

// GetLowestPathwaysForGene lists the lowest-level pathways (Reactome's own definition) that contain a protein.
func (c *Client) GetLowestPathwaysForGene(ctx context.Context, accession string, o Options) ([]Pathway, error) {
	if !accessionRe.MatchString(accession) {
		return nil, &api.ArgError{Message: "Invalid UniProt accession."}
	}
	url := ContentBase + "/data/mapping/UniProt/" + jscompat.EncodeURIComponent(accession) + "/pathways?species=" + HumanTaxID
	data, err := orNull(api.JSON(ctx, c.G, req(url, api.ContentTTL, o)))
	if err != nil {
		return nil, err
	}
	out := []Pathway{}
	if data.IsNull() {
		return out, nil
	}
	if !data.IsArray() {
		return nil, errors.New("unexpected reply from Reactome")
	}
	for _, raw := range data.Arr() {
		out = append(out, toPathway(raw, true, nil, nil))
	}
	return out, nil
}

// SubEvent is one child event of a pathway.
type SubEvent struct {
	StID      string `json:"stId"`
	Name      string `json:"name"`
	IsPathway bool   `json:"isPathway"`
}

// Reference is one literature reference of a pathway.
type Reference struct {
	Title    *string `json:"title"`
	Journal  any     `json:"journal"`
	Year     *int    `json:"year"`
	PubMedID *int    `json:"pubMedId"`
	URL      *string `json:"url"`
}

// PathwayDetails is a pathway with its summary text, sub-events, references, species and release date.
type PathwayDetails struct {
	Pathway     Pathway     `json:"pathway"`
	Species     any         `json:"species"`
	ReleaseDate any         `json:"releaseDate"`
	SubEvents   []SubEvent  `json:"subEvents"`
	References  []Reference `json:"references"`
}

// GetPathwayDetails fetches a pathway's details.
func (c *Client) GetPathwayDetails(ctx context.Context, stID string, o Options) (*PathwayDetails, error) {
	if err := checkStID(stID); err != nil {
		return nil, err
	}
	raw, _, err := api.JSON(ctx, c.G, req(ContentBase+"/data/query/"+stID, api.ContentTTL, o))
	if err != nil {
		return nil, err
	}
	var parts []string
	for _, s := range raw.Get("summation").Arr() {
		if t := StripHTML(s.Get("text").StrOr("")); t != "" {
			parts = append(parts, t)
		}
	}
	summaryText := strings.Join(parts, "\n\n")
	events := []SubEvent{}
	children := []string{}
	for _, e := range raw.Get("hasEvent").Arr() {
		class, _ := e.Get("schemaClass").Str()
		ev := SubEvent{StID: e.Get("stId").StrOr(""), Name: StripHTML(e.Get("displayName").StrOr("")), IsPathway: class == "Pathway" || class == "TopLevelPathway"}
		events = append(events, ev)
		if ev.IsPathway {
			children = append(children, ev.StID)
		}
	}
	refs := []Reference{}
	for _, r := range raw.Get("literatureReference").Arr() {
		titleSrc := r.Get("title")
		if titleSrc.IsNull() {
			titleSrc = r.Get("displayName")
		}
		ref := Reference{Journal: r.Get("journal").OrNull()}
		if t := StripHTML(titleSrc.StrOr("")); t != "" {
			ref.Title = &t
		}
		if y, ok := r.Get("year").Int(); ok {
			ref.Year = &y
		}
		if p, ok := r.Get("pubMedIdentifier").Int(); ok {
			ref.PubMedID = &p
			u := fmt.Sprintf("https://pubmed.ncbi.nlm.nih.gov/%d/", p)
			ref.URL = &u
		}
		refs = append(refs, ref)
	}
	var summary *string
	if summaryText != "" {
		summary = &summaryText
	}
	return &PathwayDetails{Pathway: toPathway(raw, false, summary, children), Species: raw.Get("speciesName").OrNull(), ReleaseDate: raw.Get("releaseDate").OrNull(), SubEvents: events, References: refs}, nil
}

// ProteinNameFromDescription pulls the recommended protein name out of UniProt's free-text description (nil if the pattern is absent).
func ProteinNameFromDescription(description jsonq.V) *string {
	text := description
	if description.IsArray() {
		text = description.Idx(0)
	}
	s, ok := text.Str()
	if !ok {
		return nil
	}
	m := reRecName.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	name := jscompat.Trim(m[1])
	return &name
}

// Participant is one row of a pathway's participants.
type Participant struct {
	Symbol     any `json:"symbol"`
	Identifier any `json:"identifier"`
	Name       any `json:"name"`
	Type       any `json:"type"`
	Source     any `json:"source"`
}

// GetParticipants lists a pathway's participants as rows (proteins by gene symbol).
func (c *Client) GetParticipants(ctx context.Context, stID string, o Options) ([]Participant, error) {
	if err := checkStID(stID); err != nil {
		return nil, err
	}
	data, _, err := api.JSON(ctx, c.G, req(ContentBase+"/data/participants/"+stID+"/referenceEntities", api.ContentTTL, o))
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	rows := []Participant{}
	for _, e := range data.Arr() {
		f := e.Pick("databaseName", "identifier", "moleculeType", "name", "description")
		key := f[0].Template() + ":" + f[1].Template()
		if seen[key] {
			continue
		}
		seen[key] = true
		isProtein := f[0].StrOr("") == "UniProt"
		p := Participant{Identifier: f[1].OrNull(), Type: orDefault(f[2], "not available"), Source: orDefault(f[0], "not available")}
		first := f[3].Idx(0)
		if isProtein {
			p.Symbol = first.OrNull()
			if n := ProteinNameFromDescription(f[4]); n != nil {
				p.Name = *n
			}
		} else {
			p.Name = first.OrNull()
		}
		rows = append(rows, p)
	}
	return rows, nil
}

// orDefault returns the value, or def when it is absent or null (JavaScript's ??).
func orDefault(v jsonq.V, def any) any {
	if v.IsNull() {
		return def
	}
	return v.Raw()
}

// GetHierarchy downloads the full human pathway hierarchy (large, cached 7 days) and builds the graph.
func (c *Client) GetHierarchy(ctx context.Context, o Options) (*hierarchy.Hierarchy, error) {
	r := req(ContentBase+"/data/eventsHierarchy/"+HumanTaxID, api.ContentTTL, o)
	r.Timeout = 60 * time.Second
	reply, err := c.G.Get(ctx, r)
	if err != nil {
		return nil, err
	}
	var raw []hierarchy.Raw
	if err := jsonv2.Unmarshal(reply.Data, &raw, jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true)); err != nil {
		return nil, errors.New("unexpected reply from Reactome (the pathway hierarchy)")
	}
	return hierarchy.Build(raw), nil
}

// GetDiagramSVG downloads a pathway diagram as SVG text (optionally with the analysis overlay for a token); sanitize before inlining.
func (c *Client) GetDiagramSVG(ctx context.Context, stID, token string, o Options) (string, error) {
	if err := checkStID(stID); err != nil {
		return "", err
	}
	overlay, ttl := "", api.ContentTTL
	if token != "" {
		overlay = "?token=" + jscompat.EncodeURIComponent(token) + "&resource=TOTAL"
		ttl = api.AnalysisTTL
	}
	r := req(ContentBase+"/exporter/diagram/"+stID+".svg"+overlay, ttl, o)
	r.Timeout = 60 * time.Second
	v, _, err := api.JSON(ctx, c.G, r)
	if err != nil {
		return "", err
	}
	svg, ok := v.Str()
	if !ok || !strings.Contains(svg, "<svg") {
		return "", errors.New("Reactome did not return an SVG diagram.")
	}
	return svg, nil
}

// Interactor is one static (IntAct-derived) interaction partner.
type Interactor struct {
	Accession any      `json:"accession"`
	Symbol    any      `json:"symbol"`
	Score     *float64 `json:"score"`
	Evidences *int     `json:"evidences"`
}

// Interactors is a protein's interactor list; Total comes from the summary endpoint (the details count is only the page size).
type Interactors struct {
	Accession   string       `json:"accession"`
	Total       int          `json:"total"`
	Interactors []Interactor `json:"interactors"`
}

// GetInteractors gets static interactors for a UniProt accession.
func (c *Client) GetInteractors(ctx context.Context, accession string, pageSize int, o Options) (*Interactors, error) {
	if !accessionRe.MatchString(accession) {
		return nil, &api.ArgError{Message: "Invalid UniProt accession."}
	}
	if pageSize <= 0 {
		pageSize = 25
	}
	base := ContentBase + "/interactors/static/molecule/" + jscompat.EncodeURIComponent(accession)
	var summary, details jsonq.V
	err := parallel(ctx,
		func(ctx context.Context) (e error) {
			summary, e = orNull(api.JSON(ctx, c.G, req(base+"/summary", api.ContentTTL, o)))
			return
		},
		func(ctx context.Context) (e error) {
			details, e = orNull(api.JSON(ctx, c.G, req(fmt.Sprintf("%s/details?pageSize=%d&page=1", base, pageSize), api.ContentTTL, o)))
			return
		},
	)
	if err != nil {
		return nil, err
	}
	total, _ := summary.Get("entities").Idx(0).Get("count").Int()
	out := &Interactors{Accession: accession, Total: total, Interactors: []Interactor{}}
	for _, i := range details.Get("entities").Idx(0).Get("interactors").Arr() {
		it := Interactor{Accession: i.Get("acc").OrNull(), Symbol: i.Get("alias").OrNull()}
		if s, ok := i.Get("score").Num(); ok {
			it.Score = &s
		}
		if e, ok := i.Get("evidences").Int(); ok {
			it.Evidences = &e
		}
		out.Interactors = append(out.Interactors, it)
	}
	return out, nil
}

// DatabaseInfo is the current Reactome release, so the UI can always state which data it shows.
type DatabaseInfo struct {
	ReleaseNumber *int     `json:"releaseNumber"`
	ReleaseDate   *string  `json:"releaseDate"`
	CachedAt      *float64 `json:"cachedAt"`
	Stale         bool     `json:"stale"`
	FromCache     bool     `json:"fromCache"`
}

// GetDatabaseInfo fetches the current Reactome release (number and date).
func (c *Client) GetDatabaseInfo(ctx context.Context, o Options) (*DatabaseInfo, error) {
	data, reply, err := api.JSON(ctx, c.G, req(ContentBase+"/data/database/info", api.VersionTTL, o))
	if err != nil {
		return nil, err
	}
	info := &DatabaseInfo{CachedAt: reply.CachedAt, Stale: reply.Stale, FromCache: reply.FromCache}
	if n := data.Get("releaseNumber").Number(); n == float64(int(n)) && !isNaN(n) {
		i := int(n)
		info.ReleaseNumber = &i
	}
	if d, ok := data.Get("releaseDate").Str(); ok {
		info.ReleaseDate = &d
	}
	return info, nil
}

// isNaN reports whether f is not a number.
func isNaN(f float64) bool { return f != f }

// ExampleGeneList is a gene list built from the real participants of a Reactome pathway, labeled with its source.
type ExampleGeneList struct {
	StID        string   `json:"stId"`
	Name        string   `json:"name"`
	Identifiers []string `json:"identifiers"`
	Source      string   `json:"source"`
}

// GetExampleGeneList builds an example gene list from a pathway's real participants.
func (c *Client) GetExampleGeneList(ctx context.Context, stID string, o Options) (*ExampleGeneList, error) {
	var details *PathwayDetails
	var participants []Participant
	var info *DatabaseInfo
	err := parallel(ctx,
		func(ctx context.Context) (e error) { details, e = c.GetPathwayDetails(ctx, stID, o); return },
		func(ctx context.Context) (e error) { participants, e = c.GetParticipants(ctx, stID, o); return },
		func(ctx context.Context) error { info, _ = c.GetDatabaseInfo(ctx, o); return nil },
	)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	symbols := []string{}
	for _, p := range participants {
		sym, ok := p.Symbol.(string)
		if src, _ := p.Source.(string); src == "UniProt" && ok && sym != "" && !seen[sym] {
			seen[sym] = true
			symbols = append(symbols, sym)
		}
	}
	release := ""
	if info != nil && info.ReleaseNumber != nil && *info.ReleaseNumber != 0 {
		release = fmt.Sprintf(", Reactome release %d", *info.ReleaseNumber)
	}
	name := details.Pathway.Name
	return &ExampleGeneList{StID: stID, Name: name, Identifiers: symbols,
		Source: fmt.Sprintf(`Gene symbols of the proteins annotated in the Reactome pathway "%s" (%s)%s. These genes define that pathway, so it is expected to appear as enriched: a sanity check, not a discovery.`, name, stID, release)}, nil
}

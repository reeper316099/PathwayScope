package reactome

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/api"
	"github.com/reeper316099/PathwayScope/go/internal/export"
	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
	"github.com/reeper316099/PathwayScope/go/internal/jsonq"
	"github.com/reeper316099/PathwayScope/go/internal/model"
	"github.com/reeper316099/PathwayScope/go/internal/stats"
)

// Analysis Service address and paging limits.
const (
	AnalysisBase     = "https://reactome.org/AnalysisService"
	pageSize         = 500
	notFoundPageSize = 500
	maxPages         = 50 // safety stop so a misbehaving server cannot loop forever
)

var tokenRe = regexp.MustCompile(`^[A-Za-z0-9+/]{8,100}={0,2}$`)

// DefaultParameters are the analysis options used when none are given.
func DefaultParameters() model.Parameters {
	return model.Parameters{ProjectToHuman: true, IncludeInteractors: false, IncludeDisease: true}
}

// TokenExpiredError means Reactome no longer knows the token (tokens live about 7 days).
type TokenExpiredError struct{}

// Error returns the message.
func (TokenExpiredError) Error() string { return "The Reactome analysis token has expired." }

// IsWellFormedToken reports whether a token looks like Reactome's base64 text (anything else makes the server answer HTTP 500).
func IsWellFormedToken(token string) bool { return tokenRe.MatchString(token) }

// expired converts a 404 into TokenExpiredError and leaves other errors alone.
func expired(err error) error {
	var he *api.HTTPError
	if errors.As(err, &he) && he.IsNotFound() {
		return TokenExpiredError{}
	}
	return err
}

// toEnrichmentRow maps one Reactome pathway result to the app's row (our ratio = found/total; Reactome's own ratio is vs. the whole
// background). A pathway without usable statistics is an error: showing a made-up 0 would look like a strong result.
func toEnrichmentRow(p jsonq.V) (model.Row, error) {
	top := p.Pick("stId", "name", "entities")
	e := top[2].Pick("found", "total", "pValue", "fdr")
	found, ok1 := e[0].Int()
	total, ok2 := e[1].Num()
	pv, ok3 := e[2].Num()
	fdr, ok4 := e[3].Num()
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return model.Row{}, fmt.Errorf("Reactome returned the pathway %q without usable statistics", top[0].StrOr("?"))
	}
	ratio, _ := stats.FoundRatio(float64(found), total)
	bucket, ok := stats.SignificanceBucket(fdr)
	if !ok {
		bucket = "none"
	}
	return model.Row{StID: top[0].StrOr(""), Name: top[1].StrOr(""), EntitiesFound: found, EntitiesTotal: int(total), Ratio: ratio, PValue: pv, FDR: fdr, Significance: bucket}, nil
}

// resultQuery builds the query string for fetching results of a token with the user's filters (the FDR cutoff is applied in the UI).
func resultQuery(p model.Parameters, page int) string {
	q := api.Query{{"pageSize", strconv.Itoa(pageSize)}, {"page", strconv.Itoa(page)}, {"sortBy", "ENTITIES_FDR"}, {"order", "ASC"}, {"resource", "TOTAL"}, {"species", "9606"}, {"pValue", "1"}, {"includeDisease", strconv.FormatBool(p.IncludeDisease)}}
	if p.MinSize != nil {
		q = q.Set("min", strconv.Itoa(*p.MinSize))
	}
	if p.MaxSize != nil {
		q = q.Set("max", strconv.Itoa(*p.MaxSize))
	}
	return q.String()
}

// Submitted is Reactome's answer to a gene-list submission.
type Submitted struct {
	Token          string
	PathwaysFound  *int
	IdentifiersNot jsonq.V
}

// SubmitAnalysis submits the identifier list; it returns the token and the number of pathways found.
func (c *Client) SubmitAnalysis(ctx context.Context, identifiers []string, p model.Parameters, o Options) (*Submitted, error) {
	base := "identifiers/"
	if p.ProjectToHuman {
		base = "identifiers/projection"
	}
	q := api.Query{{"interactors", strconv.FormatBool(p.IncludeInteractors)}, {"pageSize", "1"}, {"page", "1"}, {"sortBy", "ENTITIES_FDR"}, {"order", "ASC"}, {"resource", "TOTAL"}, {"species", "9606"}}
	// A "#" first line is Reactome's header line (it names the sample and avoids its "Missing header" warning).
	body := "#PathwayScope"
	for _, id := range identifiers {
		body += "\n" + id
	}
	data, _, err := api.JSON(ctx, c.G, api.Request{Method: "POST", URL: AnalysisBase + "/" + base + "?" + q.String(), Headers: map[string]string{"Content-Type": "text/plain"},
		Body: &body, TTLSeconds: api.AnalysisTTL, Timeout: 60 * time.Second, Owners: o.Owners})
	if err != nil {
		return nil, err
	}
	token, ok := data.Get("summary").Get("token").Str()
	if !ok || token == "" {
		return nil, errors.New("Reactome did not return an analysis token.")
	}
	s := &Submitted{Token: token}
	if n, ok := data.Get("pathwaysFound").Int(); ok {
		s.PathwaysFound = &n
	}
	return s, nil
}

// Results is every page of pathway results for a token, plus a sample entities block used to derive the background size.
type Results struct {
	Rows          []model.Row
	PathwaysFound int
	Sample        jsonq.V
}

// FetchAllResults downloads every page of pathway results for a token, applying the disease and size filters.
func (c *Client) FetchAllResults(ctx context.Context, token string, p model.Parameters, o Options) (*Results, error) {
	if !IsWellFormedToken(token) {
		return nil, TokenExpiredError{}
	}
	res := &Results{Rows: []model.Row{}}
	pathwaysFound := 0.0
	for page := 1; page <= maxPages; page++ {
		r := api.Request{URL: AnalysisBase + "/token/" + enc(token) + "?" + resultQuery(p, page), TTLSeconds: api.AnalysisTTL, Timeout: 60 * time.Second, Owners: o.Owners}
		data, _, err := api.JSON(ctx, c.G, r)
		if err != nil {
			return nil, expired(err)
		}
		if f := data.Get("pathwaysFound"); !f.IsNull() {
			pathwaysFound = f.Number()
		}
		batch := data.Get("pathways").Arr()
		if res.Sample.IsNull() && len(batch) > 0 {
			res.Sample = batch[0].Get("entities")
		}
		for _, raw := range batch {
			row, err := toEnrichmentRow(raw)
			if err != nil {
				return nil, err
			}
			res.Rows = append(res.Rows, row)
		}
		if len(batch) < pageSize || float64(len(res.Rows)) >= pathwaysFound {
			break
		}
	}
	res.PathwaysFound = int(math.Max(0, pathwaysFound))
	return res, nil
}

// enc percent-encodes one URL path or query component like encodeURIComponent.
func enc(s string) string { return jscompat.EncodeURIComponent(s) }

// FetchUnmapped lists the identifiers Reactome could not map (pages through the endpoint; ids exactly as submitted).
func (c *Client) FetchUnmapped(ctx context.Context, token string, o Options) ([]string, error) {
	ids := []string{}
	for page := 1; page <= maxPages; page++ {
		r := api.Request{URL: fmt.Sprintf("%s/token/%s/notFound?pageSize=%d&page=%d", AnalysisBase, enc(token), notFoundPageSize, page), TTLSeconds: api.AnalysisTTL, Owners: o.Owners}
		data, _, err := api.JSON(ctx, c.G, r)
		if err != nil {
			return nil, err
		}
		list := data.Arr()
		for _, x := range list {
			ids = append(ids, x.Get("id").StrOr(""))
		}
		if len(list) < notFoundPageSize {
			break
		}
	}
	return ids, nil
}

// FoundIdentifier is one of the user's identifiers that matched a pathway, with the UniProt accessions it mapped to.
type FoundIdentifier struct {
	ID      string   `json:"id"`
	Uniprot []string `json:"uniprot"`
}

// FetchFoundDetails loads the user's identifiers that matched one pathway.
func (c *Client) FetchFoundDetails(ctx context.Context, token, stID string, o Options) ([]FoundIdentifier, error) {
	if !IsWellFormedToken(token) {
		return nil, TokenExpiredError{}
	}
	r := api.Request{URL: AnalysisBase + "/token/" + enc(token) + "/found/entities/" + enc(stID), TTLSeconds: api.AnalysisTTL, Owners: o.Owners}
	data, _, err := api.JSON(ctx, c.G, r)
	if err != nil {
		return nil, expired(err)
	}
	out := []FoundIdentifier{}
	for _, i := range data.Get("identifiers").Arr() {
		f := FoundIdentifier{ID: i.Get("id").StrOr(""), Uniprot: []string{}}
		for _, m := range i.Get("mapsTo").Arr() {
			if m.Get("resource").StrOr("") == "UNIPROT" {
				for _, id := range m.Get("ids").Arr() {
					f.Uniprot = append(f.Uniprot, id.StrOr(""))
				}
			}
		}
		out = append(out, f)
	}
	return out, nil
}

// FetchFoundIdentifiers loads just the identifiers (as the user typed them) that matched one pathway.
func (c *Client) FetchFoundIdentifiers(ctx context.Context, token, stID string, o Options) ([]string, error) {
	found, err := c.FetchFoundDetails(ctx, token, stID, o)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(found))
	for i, f := range found {
		ids[i] = f.ID
	}
	return ids, nil
}

// DeriveBackgroundSize derives the background size Reactome used: pathway total / Reactome's own ratio (an inference, labeled as derived in the UI).
func DeriveBackgroundSize(sample jsonq.V) *int {
	total, ok1 := sample.Get("total").Num()
	ratio, ok2 := sample.Get("ratio").Num()
	if !ok1 || !ok2 || !(total > 0) || !(ratio > 0) {
		return nil
	}
	size := total / ratio
	if math.IsInf(size, 0) || math.IsNaN(size) {
		return nil
	}
	n := int(math.Floor(size + 0.5)) // Math.round
	return &n
}

// RunOptions are the per-run settings: a progress callback and an optional session id (kept when a stored session is re-run).
type RunOptions struct {
	OnProgress func(string)
	SessionID  string
	Owners     []string
}

// newID makes a random UUID (version 4) for a session.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// RunAnalysis runs a complete analysis and returns a session (rows stored in full so it can be viewed offline).
func (c *Client) RunAnalysis(ctx context.Context, identifiers []string, params model.Parameters, ro RunOptions) (*model.Session, error) {
	id := ro.SessionID
	if id == "" {
		id = c.newID()
	}
	// Every cached response of this analysis is tagged with its session id so Home can group, size and delete it as one item.
	owners := append([]string{}, ro.Owners...)
	tag := "analysis:" + id
	if !contains(owners, tag) {
		owners = append(owners, tag)
	}
	o := Options{Owners: owners}
	progress := func(s string) {
		if ro.OnProgress != nil {
			ro.OnProgress(s)
		}
	}
	progress(fmt.Sprintf("Submitting %d identifiers to Reactome…", len(identifiers)))
	submitted, err := c.SubmitAnalysis(ctx, identifiers, params, o)
	if err != nil {
		return nil, err
	}
	token, ok := jscompat.DecodeURIComponent(submitted.Token)
	if !ok {
		return nil, errors.New("Reactome returned a malformed analysis token.")
	}
	progress("Downloading pathway results…")
	var results *Results
	var unmapped []string
	var info *DatabaseInfo
	if err := parallel(ctx,
		func(ctx context.Context) (e error) { results, e = c.FetchAllResults(ctx, token, params, o); return },
		func(ctx context.Context) (e error) { unmapped, e = c.FetchUnmapped(ctx, token, o); return },
		func(ctx context.Context) error { info, _ = c.GetDatabaseInfo(ctx, o); return nil },
	); err != nil {
		return nil, err
	}
	rows := append([]model.Row{}, results.Rows...)
	stats.SortRows(rows)
	s := &model.Session{
		ID: id, CreatedAt: export.ISOTime(c.now()), InputIdentifiers: append([]string{}, identifiers...), UnmappedIdentifiers: unmapped,
		Parameters: params, ReactomeToken: &token, Rows: rows, BackgroundEntities: DeriveBackgroundSize(results.Sample), PathwaysTested: submitted.PathwaysFound,
	}
	if info != nil && info.ReleaseNumber != nil && *info.ReleaseNumber != 0 {
		v := strconv.Itoa(*info.ReleaseNumber)
		s.DataVersion = &v
	}
	return s, nil
}

// contains reports whether list has value.
func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Mapping counts how many identifiers were submitted, mapped and unmapped.
type Mapping struct {
	Submitted        int     `json:"submitted"`
	Unmapped         int     `json:"unmapped"`
	Mapped           int     `json:"mapped"`
	UnmappedFraction float64 `json:"unmappedFraction"`
}

// SummarizeMapping gives the counts for the results header.
func SummarizeMapping(s model.Session) Mapping {
	submitted, unmapped := len(s.InputIdentifiers), len(s.UnmappedIdentifiers)
	m := Mapping{Submitted: submitted, Unmapped: unmapped, Mapped: max(0, submitted-unmapped)}
	if submitted > 0 {
		m.UnmappedFraction = float64(unmapped) / float64(submitted)
	}
	return m
}

// Refreshed is the outcome of making sure a stored session still has a live token.
type Refreshed struct {
	Session        model.Session `json:"session"`
	Rerun          bool          `json:"rerun"`
	Offline        bool          `json:"offline"`
	VersionChanged bool          `json:"versionChanged"`
}

// RefreshSessionIfExpired makes sure a loaded session still has a live token; if Reactome forgot it, re-runs from the stored list.
// Offline, it keeps the stored rows.
func (c *Client) RefreshSessionIfExpired(ctx context.Context, s model.Session, o Options) (*Refreshed, error) {
	if s.ReactomeToken == nil || !IsWellFormedToken(*s.ReactomeToken) {
		return c.rerun(ctx, s, o)
	}
	r := api.Request{URL: AnalysisBase + "/token/" + enc(*s.ReactomeToken) + "?pageSize=1&page=1&species=9606", Timeout: 20 * time.Second, Owners: o.Owners}
	if _, err := c.G.Get(ctx, r); err != nil {
		var he *api.HTTPError
		if errors.As(err, &he) {
			if he.IsNotFound() {
				return c.rerun(ctx, s, o)
			}
			if he.Kind == "network" || he.Kind == "timeout" {
				return &Refreshed{Session: s, Offline: true}, nil
			}
		}
		return nil, err
	}
	return &Refreshed{Session: s}, nil
}

// rerun re-runs a stored session's identifiers; it keeps the id and creation time and reports if the Reactome release changed.
func (c *Client) rerun(ctx context.Context, s model.Session, o Options) (*Refreshed, error) {
	fresh, err := c.RunAnalysis(ctx, s.InputIdentifiers, s.Parameters, RunOptions{SessionID: s.ID, Owners: o.Owners})
	if err != nil {
		return nil, err
	}
	fresh.ID, fresh.CreatedAt = s.ID, s.CreatedAt
	changed := s.DataVersion != nil && fresh.DataVersion != nil && *s.DataVersion != *fresh.DataVersion
	return &Refreshed{Session: *fresh, Rerun: true, VersionChanged: changed}, nil
}

// now returns the current time (replaceable in tests).
func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// newID returns a new session id (replaceable in tests).
func (c *Client) newID() string {
	if c.NewID != nil {
		return c.NewID()
	}
	return newID()
}

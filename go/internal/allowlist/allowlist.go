// Package allowlist holds the fixed lists and limits that protect the app: which hosts may be fetched, which links may be
// opened in the system browser, how often each host may be called, and how big requests and responses may be.
package allowlist

import "time"

// FetchHosts are the only hosts the app may call (exact hostname match, https only).
var FetchHosts = map[string]bool{"reactome.org": true, "rest.uniprot.org": true, "eutils.ncbi.nlm.nih.gov": true}

// MinInterval is the minimum gap between requests per host (NCBI allows 3 requests a second without an API key).
var MinInterval = map[string]time.Duration{
	"reactome.org":            150 * time.Millisecond,
	"rest.uniprot.org":        100 * time.Millisecond,
	"eutils.ncbi.nlm.nih.gov": 350 * time.Millisecond,
}

// DefaultInterval applies to a host with no entry in MinInterval.
const DefaultInterval = 100 * time.Millisecond

// PostAllowedPrefixes are the only URL prefixes that may be POSTed to (gene-list submission to the Analysis Service).
var PostAllowedPrefixes = []string{"https://reactome.org/AnalysisService/identifiers/"}

// LinkHosts are the hosts "open in browser" may open (link-outs, the repository, DOI and PubMed).
var LinkHosts = map[string]bool{
	"reactome.org": true, "www.uniprot.org": true, "alphafold.ebi.ac.uk": true, "gnomad.broadinstitute.org": true,
	"www.ncbi.nlm.nih.gov": true, "pubmed.ncbi.nlm.nih.gov": true, "doi.org": true, "github.com": true,
}

// Limits protect the app from huge payloads and hung requests.
type Limits struct {
	MaxURLLength       int
	MaxBodyBytes       int
	MaxResponseBytes   int
	DefaultTimeout     time.Duration
	AnalysisTimeout    time.Duration
	MaxTimeout         time.Duration
	MaxCacheTTLSeconds int
	MaxSaveBytes       int
	MaxSessionFile     int
}

// DefaultLimits are the production limits (the same numbers as the JavaScript version).
var DefaultLimits = Limits{
	MaxURLLength: 4096, MaxBodyBytes: 1_000_000, MaxResponseBytes: 25_000_000,
	DefaultTimeout: 20 * time.Second, AnalysisTimeout: 60 * time.Second, MaxTimeout: 120 * time.Second,
	MaxCacheTTLSeconds: 7 * 24 * 3600, MaxSaveBytes: 50_000_000, MaxSessionFile: 20_000_000,
}

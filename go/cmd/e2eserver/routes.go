package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// svgBody is a tiny synthetic diagram (the clients only check that the reply is an SVG).
const svgBody = `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="60" viewBox="0 0 120 60"><rect x="4" y="4" width="112" height="52" fill="none" stroke="black"/><text x="12" y="34">synthetic test diagram</text></svg>`

// requestLog records the requests the fixture backend received ("GET reactome.org/path?query").
type requestLog struct {
	mu    sync.Mutex
	lines []string
}

// add records one request.
func (l *requestLog) add(s string) {
	l.mu.Lock()
	l.lines = append(l.lines, s)
	l.mu.Unlock()
}

// all returns a copy of the recorded requests.
func (l *requestLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string{}, l.lines...)
}

// fixtures serves REAL recorded API responses (tests/fixtures) as if they came from Reactome, UniProt and NCBI.
type fixtures struct {
	dir   string
	cache map[string][]byte
	mu    sync.Mutex
}

// data returns the compact JSON of a fixture's "data" field.
func (f *fixtures) data(name string) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	if b, ok := f.cache[name]; ok {
		return b
	}
	raw, err := os.ReadFile(filepath.Join(f.dir, name+".json"))
	if err != nil {
		return []byte(`{}`)
	}
	var wrapped struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &wrapped) != nil {
		return []byte(`{}`)
	}
	f.cache[name] = wrapped.Data
	return wrapped.Data
}

// handler answers by host and path; anything unknown is a 404 with an empty JSON object.
func (f *fixtures) handler(log *requestLog) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r.Method + " " + r.Host + r.URL.RequestURI())
		p, q := r.URL.Path, r.URL.Query()
		json200 := func(name string) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(f.data(name))
		}
		notFound := func() {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{}`))
		}
		switch r.Host {
		case "rest.uniprot.org":
			if p == "/uniprotkb/P04637" {
				json200("uniprot-P04637")
				return
			}
		case "eutils.ncbi.nlm.nih.gov":
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(q.Get("term"), "TP53[gene]") {
				_, _ = w.Write(f.data("clinvar-TP53-pathogenic-count"))
			} else {
				_, _ = w.Write([]byte(`{"esearchresult":{"count":"0"}}`))
			}
			return
		case "reactome.org":
			switch {
			case strings.HasSuffix(p, "/search/query"):
				switch strings.ToUpper(q.Get("query")) {
				case "TP53":
					json200("search-TP53")
				case "HER2":
					json200("search-HER2-alias")
				case "P53":
					json200("search-p53-ambiguous")
				default:
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"results":[]}`))
				}
				return
			case p == "/ContentService/data/mapping/UniProt/P04637/pathways":
				json200("mapping-P04637-pathways")
				return
			case p == "/ContentService/data/query/R-HSA-69541":
				json200("pathway-R-HSA-69541")
				return
			case p == "/ContentService/data/participants/R-HSA-69541/referenceEntities":
				json200("participants-R-HSA-69541")
				return
			case p == "/ContentService/data/eventsHierarchy/9606":
				json200("hierarchy-subset")
				return
			case p == "/ContentService/data/database/info":
				json200("database-info")
				return
			case p == "/ContentService/interactors/static/molecule/P38398/summary":
				json200("interactors-summary-P38398")
				return
			case p == "/ContentService/interactors/static/molecule/P38398/details":
				json200("interactors-P38398")
				return
			case strings.HasPrefix(p, "/ContentService/exporter/diagram/") && strings.HasSuffix(p, ".svg"):
				w.Header().Set("Content-Type", "image/svg+xml")
				_, _ = w.Write([]byte(svgBody))
				return
			case r.Method == "POST" && strings.HasPrefix(p, "/AnalysisService/identifiers/"):
				json200("analysis-result")
				return
			case strings.HasPrefix(p, "/AnalysisService/token/") && strings.HasSuffix(p, "/notFound"):
				json200("analysis-notfound")
				return
			case strings.HasPrefix(p, "/AnalysisService/token/") && strings.Contains(p, "/found/entities/"):
				json200("analysis-found-entities")
				return
			case strings.HasPrefix(p, "/AnalysisService/token/"):
				json200("analysis-result")
				return
			}
		}
		notFound()
	})
}

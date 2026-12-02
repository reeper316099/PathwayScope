// Package model holds the plain data types shared by the logic packages (enrichment rows and analysis sessions).
package model

// Row is one pathway in an enrichment result table. FoundIdentifiers is nil when the found genes were not loaded yet.
type Row struct {
	StID             string   `json:"stId"`
	Name             string   `json:"name"`
	EntitiesFound    int      `json:"entitiesFound"`
	EntitiesTotal    int      `json:"entitiesTotal"`
	Ratio            float64  `json:"ratio"`
	PValue           float64  `json:"pValue"`
	FDR              float64  `json:"fdr"`
	Significance     string   `json:"significance"`
	FoundIdentifiers []string `json:"foundIdentifiers"`
}

// Parameters are the options an analysis was run with; MinSize and MaxSize are nil when unlimited.
type Parameters struct {
	ProjectToHuman     bool `json:"projectToHuman"`
	IncludeInteractors bool `json:"includeInteractors"`
	IncludeDisease     bool `json:"includeDisease"`
	MinSize            *int `json:"minSize"`
	MaxSize            *int `json:"maxSize"`
}

// Session is one saved enrichment analysis (what the user submitted, what Reactome returned and how it was run).
type Session struct {
	ID                  string     `json:"id"`
	CreatedAt           string     `json:"createdAt"`
	InputIdentifiers    []string   `json:"inputIdentifiers"`
	UnmappedIdentifiers []string   `json:"unmappedIdentifiers"`
	Parameters          Parameters `json:"parameters"`
	ReactomeToken       *string    `json:"reactomeToken"`
	Rows                []Row      `json:"rows"`
	DataVersion         *string    `json:"dataVersion"`
	BackgroundEntities  *int       `json:"backgroundEntities"`
	PathwaysTested      *int       `json:"pathwaysTested"`
}

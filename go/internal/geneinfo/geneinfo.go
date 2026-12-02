// Package geneinfo gets the light gene information shown on the gene card: the protein name from UniProt and a ClinVar
// pathogenic-record count from NCBI E-utilities.
package geneinfo

import (
	"context"
	"math"
	"regexp"

	"github.com/reeper316099/PathwayScope/go/internal/api"
	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
)

var (
	accessionRe = regexp.MustCompile(`^[A-Za-z0-9-]{4,15}$`)
	symbolRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,29}$`)
)

// ProteinInfo is a UniProt accession with its recommended protein name (nil if UniProt gives none).
type ProteinInfo struct {
	Accession   any     `json:"accession"`
	ProteinName *string `json:"proteinName"`
}

// GetProteinInfo gets the recommended protein name for a UniProt accession.
func GetProteinInfo(ctx context.Context, g api.Getter, accession string, owners []string) (*ProteinInfo, error) {
	if !accessionRe.MatchString(accession) {
		return nil, &api.ArgError{Message: "Invalid UniProt accession."}
	}
	url := "https://rest.uniprot.org/uniprotkb/" + accession + "?fields=accession,gene_primary,protein_name&format=json"
	data, _, err := api.JSON(ctx, g, api.Request{URL: url, TTLSeconds: api.ContentTTL, Owners: owners})
	if err != nil {
		return nil, err
	}
	info := &ProteinInfo{Accession: accession}
	if a := data.Get("primaryAccession"); !a.IsNull() {
		info.Accession = a.Raw()
	}
	desc := data.Get("proteinDescription")
	name := desc.Get("recommendedName").Get("fullName").Get("value")
	if name.IsNull() {
		name = desc.Get("submissionNames").Idx(0).Get("fullName").Get("value")
	}
	if s, ok := name.Str(); ok {
		info.ProteinName = &s
	}
	return info, nil
}

// GetClinvarPathogenicCount counts ClinVar records for a gene that carry a "pathogenic" clinical-significance property; nil if unavailable.
func GetClinvarPathogenicCount(ctx context.Context, g api.Getter, symbol string, owners []string) (*int, error) {
	if !symbolRe.MatchString(symbol) {
		return nil, &api.ArgError{Message: "Invalid gene symbol."}
	}
	term := jscompat.EncodeURIComponent(symbol + `[gene] AND "clinsig pathogenic"[Properties]`)
	url := "https://eutils.ncbi.nlm.nih.gov/entrez/eutils/esearch.fcgi?db=clinvar&term=" + term + "&retmode=json&retmax=0"
	data, _, err := api.JSON(ctx, g, api.Request{URL: url, TTLSeconds: api.ContentTTL, Owners: owners})
	if err != nil {
		return nil, err
	}
	n := data.Get("esearchresult").Get("count").Number()
	if math.IsNaN(n) || n != math.Trunc(n) || n < 0 {
		return nil, nil
	}
	i := int(n)
	return &i, nil
}

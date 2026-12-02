// Package links builds outbound link-out URLs (plain links only; nothing is fetched from these hosts for link-outs).
package links

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	symbolRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,29}$`)
	accessionRe = regexp.MustCompile(`^[A-Za-z0-9-]{4,15}$`)
	stIDRe      = regexp.MustCompile(`^R-[A-Z]{3}-[0-9]+$`)
)

// encode percent-encodes like JavaScript's encodeURIComponent (spaces as %20, unreserved marks kept).
func encode(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// ClinVar returns the ClinVar search link for a gene symbol, or "" when the symbol is not valid.
func ClinVar(symbol string) string {
	if !symbolRe.MatchString(symbol) {
		return ""
	}
	return "https://www.ncbi.nlm.nih.gov/clinvar/?term=" + encode(symbol+"[gene]")
}

// AlphaFold returns the AlphaFold DB entry page for a UniProt accession, or "" when invalid.
func AlphaFold(accession string) string {
	if !accessionRe.MatchString(accession) {
		return ""
	}
	return "https://alphafold.ebi.ac.uk/entry/" + accession
}

// UniProt returns the UniProt entry page for an accession, or "" when invalid.
func UniProt(accession string) string {
	if !accessionRe.MatchString(accession) {
		return ""
	}
	return "https://www.uniprot.org/uniprotkb/" + accession + "/entry"
}

// GnomAD returns the gnomAD gene page for a symbol, or "" when invalid.
func GnomAD(symbol string) string {
	if !symbolRe.MatchString(symbol) {
		return ""
	}
	return "https://gnomad.broadinstitute.org/gene/" + encode(symbol)
}

// ReactomePathway returns the Reactome Pathway Browser page for a pathway stable ID, or "" when invalid.
func ReactomePathway(stID string) string {
	if !stIDRe.MatchString(stID) {
		return ""
	}
	return "https://reactome.org/PathwayBrowser/#/" + stID
}

// ReactomeGene returns the Reactome site search link for a gene symbol (human entries), or "" when invalid.
func ReactomeGene(symbol string) string {
	if !symbolRe.MatchString(symbol) {
		return ""
	}
	return "https://reactome.org/content/query?q=" + encode(symbol) + "&species=Homo+sapiens&cluster=true"
}

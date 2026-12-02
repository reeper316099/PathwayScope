package links

import (
	"testing"

	"github.com/reeper316099/PathwayScope/go/internal/testutil"
)

// TestLinksMatchJavaScript checks every link builder against the original for valid and invalid inputs ("" means invalid).
func TestLinksMatchJavaScript(t *testing.T) {
	var cases []struct {
		Input                                                              string
		Clinvar, Alphafold, Uniprot, Gnomad, ReactomePathway, ReactomeGene *string
	}
	testutil.Vectors(t, "links", &cases)
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	for _, c := range cases {
		checks := map[string][2]string{
			"clinvar": {ClinVar(c.Input), str(c.Clinvar)}, "alphafold": {AlphaFold(c.Input), str(c.Alphafold)}, "uniprot": {UniProt(c.Input), str(c.Uniprot)},
			"gnomad": {GnomAD(c.Input), str(c.Gnomad)}, "reactomePathway": {ReactomePathway(c.Input), str(c.ReactomePathway)}, "reactomeGene": {ReactomeGene(c.Input), str(c.ReactomeGene)},
		}
		for name, g := range checks {
			if g[0] != g[1] {
				t.Errorf("%s(%q)=%q want %q", name, c.Input, g[0], g[1])
			}
		}
	}
}

package geneinfo

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/reeper316099/PathwayScope/go/internal/api"
)

// stub is a Getter that always answers with one body.
type stub struct{ body string }

// Get returns the canned body.
func (s stub) Get(context.Context, api.Request) (api.Reply, error) {
	return api.Reply{Data: json.RawMessage(s.body)}, nil
}

// TestClinvarCountRules checks which counts are accepted (whole numbers from 0 up, as numbers or text).
func TestClinvarCountRules(t *testing.T) {
	cases := map[string]*int{`{"esearchresult":{"count":"1031"}}`: p(1031), `{"esearchresult":{"count":"0"}}`: p(0), `{"esearchresult":{"count":7}}`: p(7), `{"esearchresult":{"count":"-1"}}`: nil,
		`{"esearchresult":{"count":"1.5"}}`: nil, `{"esearchresult":{"count":"many"}}`: nil, `{"esearchresult":{}}`: nil, `{}`: nil}
	for body, want := range cases {
		got, err := GetClinvarPathogenicCount(context.Background(), stub{body}, "TP53", nil)
		if err != nil || (got == nil) != (want == nil) || (got != nil && *got != *want) {
			t.Errorf("%s: got %v (%v) want %v", body, got, err, want)
		}
	}
	if _, err := GetClinvarPathogenicCount(context.Background(), stub{`{}`}, "bad symbol", nil); err == nil {
		t.Error("an invalid symbol must be refused")
	}
}

// p returns a pointer to n.
func p(n int) *int { return &n }

// TestProteinNameFallbacks checks recommended name, then submitted name, then none.
func TestProteinNameFallbacks(t *testing.T) {
	cases := map[string]string{
		`{"primaryAccession":"P1","proteinDescription":{"recommendedName":{"fullName":{"value":"Rec"}},"submissionNames":[{"fullName":{"value":"Sub"}}]}}`: "Rec",
		`{"primaryAccession":"P1","proteinDescription":{"submissionNames":[{"fullName":{"value":"Sub"}}]}}`:                                                "Sub",
		`{"primaryAccession":"P1"}`: "",
	}
	for body, want := range cases {
		info, err := GetProteinInfo(context.Background(), stub{body}, "P1234", nil)
		if err != nil {
			t.Fatal(err)
		}
		if (want == "") != (info.ProteinName == nil) || (want != "" && *info.ProteinName != want) || info.Accession != "P1" {
			t.Errorf("%s: %+v", body, info)
		}
	}
	info, _ := GetProteinInfo(context.Background(), stub{`{}`}, "P1234", nil)
	if info.Accession != "P1234" {
		t.Errorf("the requested accession is used when the reply has none: %v", info.Accession)
	}
	if _, err := GetProteinInfo(context.Background(), stub{`{}`}, "x", nil); err == nil {
		t.Error("an invalid accession must be refused")
	}
}

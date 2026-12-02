package testutil

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/reeper316099/PathwayScope/go/internal/fixturetls"
)

// TLSServer is a local HTTPS server that stands in for the real services (see package fixturetls); it closes itself when the test ends.
type TLSServer struct {
	Server *httptest.Server
	Client *http.Client
	Dials  *atomic.Int64
}

// NewTLSServer starts a TLS server with a throw-away certificate for the given host names.
func NewTLSServer(t testing.TB, handler http.Handler, hosts ...string) *TLSServer {
	t.Helper()
	s, err := fixturetls.New(handler, hosts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return &TLSServer{Server: s.HTTP, Client: s.Client, Dials: &s.Dials}
}

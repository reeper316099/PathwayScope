// Command e2eserver is a TEST-ONLY harness: it serves the built web page and the same Go backend the desktop app uses
// (the eight Bridge functions) over plain HTTP on 127.0.0.1, with the real services replaced by recorded real responses. It lets
// headless browser tests (no window ever opens) exercise the real UI against the real Go code. It is never part of the shipped app.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/reeper316099/PathwayScope/go/internal/allowlist"
	"github.com/reeper316099/PathwayScope/go/internal/desktop"
	"github.com/reeper316099/PathwayScope/go/internal/diskcache"
	"github.com/reeper316099/PathwayScope/go/internal/fetch"
	"github.com/reeper316099/PathwayScope/go/internal/fixturetls"
)

// testShell fakes the native pieces: "Save as" writes into a folder, and opened links are only recorded.
type testShell struct {
	dir    string
	mu     sync.Mutex
	opened []string
}

// SaveFile writes into the test folder instead of showing a dialog.
func (t *testShell) SaveFile(defaultName string) (string, bool, error) {
	if err := os.MkdirAll(t.dir, 0o755); err != nil {
		return "", false, err
	}
	return filepath.Join(t.dir, defaultName), true, nil
}

// OpenURL records the link instead of opening a browser.
func (t *testShell) OpenURL(url string) error {
	t.mu.Lock()
	t.opened = append(t.opened, url)
	t.mu.Unlock()
	return nil
}

// events fans menu events out to every connected page (server-sent events).
type events struct {
	mu   sync.Mutex
	subs map[chan []byte]bool
}

// publish sends one event to every page.
func (e *events) publish(data []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for c := range e.subs {
		select {
		case c <- data:
		default:
		}
	}
}

// main starts the fixture backend, the services and the HTTP front, and prints the address.
func main() {
	addr := flag.String("addr", "127.0.0.1:0", "listen address (must be a loopback address)")
	dataDir := flag.String("data", "", "folder for the cache and saved files (required)")
	webDir := flag.String("web", "frontend/dist", "folder with the built web page")
	fixDir := flag.String("fixtures", "../tests/fixtures", "folder with the recorded API responses")
	flag.Parse()
	host, _, err := net.SplitHostPort(*addr)
	if err != nil || (host != "127.0.0.1" && host != "localhost" && host != "::1") {
		fmt.Fprintln(os.Stderr, "e2eserver only listens on a loopback address")
		os.Exit(2)
	}
	if *dataDir == "" {
		fmt.Fprintln(os.Stderr, "-data is required")
		os.Exit(2)
	}

	log := &requestLog{}
	fx := &fixtures{dir: *fixDir, cache: map[string][]byte{}}
	backend, err := fixturetls.New(fx.handler(log), "reactome.org", "rest.uniprot.org", "eutils.ncbi.nlm.nih.gov")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer backend.Close()

	cache := diskcache.New(desktop.CacheDir(*dataDir))
	f := fetch.New(cache)
	f.Client = backend.Client
	f.Limiter = &fetch.Limiter{Intervals: map[string]time.Duration{"reactome.org": 0, "rest.uniprot.org": 0, "eutils.ncbi.nlm.nih.gov": 0}, Now: time.Now, Sleep: instantSleep}
	f.Sleep = instantSleep
	shell := &testShell{dir: filepath.Join(*dataDir, "saved")}
	svc := &desktop.Services{Cache: cache, Fetcher: f, Dialogs: shell, Opener: shell, Limits: allowlist.DefaultLimits,
		Info: desktop.Info{Name: "PathwayScope", Version: "test", Runtime: "e2e harness", Packaged: false}}
	appCtx := &desktop.AppContext{}
	bridge := desktop.NewBridge(svc, appCtx)
	methods := reflect.ValueOf(bridge)

	ev := &events{subs: map[chan []byte]bool{}}
	mux := http.NewServeMux()

	// POST /__api/<Method> with a JSON array of arguments calls the Bridge method of that name (exactly the functions the app binds).
	mux.HandleFunc("/__api/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/__api/")
		m := methods.MethodByName(name)
		if r.Method != "POST" || !m.IsValid() {
			http.Error(w, "unknown function", 404)
			return
		}
		var args []any
		body, _ := io.ReadAll(io.LimitReader(r.Body, 60_000_000))
		if err := json.Unmarshal(body, &args); err != nil || len(args) != m.Type().NumIn() {
			http.Error(w, "bad arguments", 400)
			return
		}
		in := make([]reflect.Value, len(args))
		for i, a := range args {
			if a == nil {
				in[i] = reflect.Zero(m.Type().In(i))
			} else {
				in[i] = reflect.ValueOf(a)
			}
		}
		out := m.Call(in)[0].Interface()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("/__events", func(w http.ResponseWriter, r *http.Request) {
		fl, _ := w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		c := make(chan []byte, 16)
		ev.mu.Lock()
		ev.subs[c] = true
		ev.mu.Unlock()
		defer func() { ev.mu.Lock(); delete(ev.subs, c); ev.mu.Unlock() }()
		fmt.Fprint(w, ": ready\n\n")
		fl.Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case d := <-c:
				fmt.Fprintf(w, "data: %s\n\n", d)
				fl.Flush()
			}
		}
	})
	mux.HandleFunc("/__emit", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 10_000_000))
		ev.publish(body)
		w.WriteHeader(204)
	})
	mux.HandleFunc("/__opened", func(w http.ResponseWriter, r *http.Request) {
		shell.mu.Lock()
		defer shell.mu.Unlock()
		_ = json.NewEncoder(w).Encode(append([]string{}, shell.opened...))
	})
	mux.HandleFunc("/__requests", func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(log.all()) })
	mux.HandleFunc("/__info", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"dataDir": *dataDir, "cacheDir": cache.Dir, "savedDir": shell.dir})
	})
	files := http.FileServer(http.Dir(*webDir))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			html, err := os.ReadFile(filepath.Join(*webDir, "index.html"))
			if err != nil {
				http.Error(w, "run scripts/prepare-frontend.sh first", 500)
				return
			}
			html = bytes.Replace(html, []byte("<head>"), []byte(`<head><meta name="ps-api-endpoint" content="/__api/">`), 1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(html)
			return
		}
		files.ServeHTTP(w, r)
	})

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("READY http://%s\n", ln.Addr())
	_ = http.Serve(ln, mux)
}

// instantSleep returns immediately (the harness never waits for retry back-off).
func instantSleep(ctx context.Context, d time.Duration) error { return ctx.Err() }

// Command prepare builds the page the desktop app embeds, WITHOUT Node: it copies the page sources (../src), minifies each file on
// its own with esbuild's Go library (no bundling: the page stays native ES modules), adds the Content-Security-Policy and the
// desktop bridge script to index.html, and writes the result to frontend/dist. Run it from the go folder before building the app:
//
//	go run ./tools/prepare
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/evanw/esbuild/pkg/api"

	"github.com/reeper316099/PathwayScope/go/internal/desktop"
)

// stats counts what was written.
type stats struct {
	files, srcBytes, outBytes int
}

// main parses flags and runs the build, exiting with a message on any problem.
func main() {
	src := flag.String("src", "../src", "page sources")
	bridge := flag.String("bridge", "frontend/bridge.js", "desktop bridge script")
	out := flag.String("out", "frontend/dist", "output folder embedded by the app")
	minify := flag.Bool("minify", true, "minify JavaScript and CSS (each file on its own)")
	flag.Parse()
	if err := run(*src, *bridge, *out, *minify); err != nil {
		fmt.Fprintln(os.Stderr, "prepare:", err)
		os.Exit(1)
	}
}

// minifyJS shrinks one JavaScript file without bundling it (exports and imports stay as they are).
func minifyJS(code []byte, name string) ([]byte, error) {
	res := api.Transform(string(code), api.TransformOptions{
		Loader: api.LoaderJS, Sourcefile: name, Target: api.ES2022,
		MinifyWhitespace: true, MinifySyntax: true, MinifyIdentifiers: true, LegalComments: api.LegalCommentsNone,
	})
	if len(res.Errors) > 0 {
		return nil, fmt.Errorf("%s: %s", name, res.Errors[0].Text)
	}
	return res.Code, nil
}

// minifyCSS shrinks one stylesheet.
func minifyCSS(code []byte, name string) ([]byte, error) {
	res := api.Transform(string(code), api.TransformOptions{
		Loader: api.LoaderCSS, Sourcefile: name, MinifyWhitespace: true, MinifySyntax: true, LegalComments: api.LegalCommentsNone,
	})
	if len(res.Errors) > 0 {
		return nil, fmt.Errorf("%s: %s", name, res.Errors[0].Text)
	}
	return res.Code, nil
}

var (
	reModule = regexp.MustCompile(`<script type="module"`)
)

// run does the whole build.
func run(src, bridge, out string, minify bool) error {
	var st stats
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	entries, _ := os.ReadDir(out)
	for _, e := range entries { // start clean, but keep the placeholder that makes the embed valid
		if e.Name() != ".gitkeep" {
			if err := os.RemoveAll(filepath.Join(out, e.Name())); err != nil {
				return err
			}
		}
	}
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		slash := filepath.ToSlash(rel)
		if strings.HasSuffix(slash, ".DS_Store") || slash == "vendor/README.md" {
			return nil
		}
		code, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		data := code
		vendored := strings.HasPrefix(slash, "vendor/")
		switch {
		case minify && strings.HasSuffix(slash, ".js") && !vendored:
			data, err = minifyJS(code, slash)
		case minify && strings.HasSuffix(slash, ".css"):
			data, err = minifyCSS(code, slash)
		case slash == "index.html":
			data, err = indexHTML(code)
		}
		if err != nil {
			return err
		}
		st.files++
		st.srcBytes += len(code)
		st.outBytes += len(data)
		return write(filepath.Join(out, rel), data)
	})
	if err != nil {
		return err
	}
	if err := checkImports(src, out); err != nil {
		return err
	}
	if err := addModulePreload(out); err != nil {
		return err
	}
	b, err := os.ReadFile(bridge)
	if err != nil {
		return err
	}
	if minify {
		if b, err = minifyJS(b, "bridge.js"); err != nil {
			return err
		}
	}
	if err := write(filepath.Join(out, "bridge.js"), b); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, ".gitkeep"), nil, 0o644); err != nil {
		return err
	}
	var names []string
	_ = filepath.WalkDir(out, func(p string, d fs.DirEntry, _ error) error {
		if d != nil && !d.IsDir() {
			names = append(names, p)
		}
		return nil
	})
	sort.Strings(names)
	var total int64
	for _, n := range names {
		if info, err := os.Stat(n); err == nil {
			total += info.Size()
		}
	}
	fmt.Printf("page ready in %s: %d files, %.2f MB (sources %.2f MB, minify=%v)\n", out, len(names), float64(total)/1e6, float64(st.srcBytes)/1e6, minify)
	return nil
}

// checkImports scans every page module with esbuild's own parser and fails if any import is not a relative path: the page runs as
// native modules (no bundler, no import map), so a bare name such as "chart.js" would fail in the browser.
func checkImports(src, out string) error {
	var entries []string
	_ = filepath.WalkDir(out, func(p string, d fs.DirEntry, _ error) error {
		rel, _ := filepath.Rel(out, p)
		if d != nil && !d.IsDir() && strings.HasSuffix(p, ".js") && !strings.HasPrefix(filepath.ToSlash(rel), "vendor/") {
			entries = append(entries, p)
		}
		return nil
	})
	// Bundle with everything external only makes esbuild list each file's imports exactly as written; nothing is bundled or written.
	res := api.Build(api.BuildOptions{EntryPoints: entries, Bundle: true, External: []string{"*"}, Write: false, Metafile: true, Outdir: os.TempDir(), Format: api.FormatESModule, LogLevel: api.LogLevelSilent})
	if len(res.Errors) > 0 {
		return fmt.Errorf("checking imports: %s", res.Errors[0].Text)
	}
	var meta struct {
		Inputs map[string]struct {
			Imports []struct{ Path, Kind string } `json:"imports"`
		} `json:"inputs"`
	}
	if err := json.Unmarshal([]byte(res.Metafile), &meta); err != nil {
		return err
	}
	if len(meta.Inputs) < len(entries) {
		return fmt.Errorf("checking imports: only %d of %d files were scanned", len(meta.Inputs), len(entries))
	}
	for file, in := range meta.Inputs {
		for _, imp := range in.Imports {
			if !strings.HasPrefix(imp.Path, "./") && !strings.HasPrefix(imp.Path, "../") && !strings.HasPrefix(imp.Path, "/") {
				return fmt.Errorf("%s imports %q by a bare name; the page runs as native modules, so imports must be relative (vendor libraries live in src/vendor)", file, imp.Path)
			}
		}
	}
	_ = src
	return nil
}

// addModulePreload lists every page module in index.html with modulepreload hints. A browser only discovers a module's imports
// after it has loaded the module, so a chain of imports loads one level at a time; the hints let it fetch all modules at once.
func addModulePreload(out string) error {
	var mods []string
	_ = filepath.WalkDir(out, func(p string, d fs.DirEntry, _ error) error {
		rel, _ := filepath.Rel(out, p)
		rel = filepath.ToSlash(rel)
		if d != nil && !d.IsDir() && strings.HasSuffix(rel, ".js") && rel != "bridge.js" && rel != "main.js" {
			mods = append(mods, rel)
		}
		return nil
	})
	sort.Strings(mods)
	var links strings.Builder
	for _, m := range mods {
		links.WriteString(`    <link rel="modulepreload" href="./` + m + `" />` + "\n")
	}
	path := filepath.Join(out, "index.html")
	html, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	const marker = `<script src="./bridge.js"></script>`
	if !bytes.Contains(html, []byte(marker)) {
		return fmt.Errorf("index.html lacks the bridge script tag")
	}
	return os.WriteFile(path, bytes.Replace(html, []byte(marker), []byte(links.String()+"    "+marker), 1), 0o644)
}

// write creates a file and its folders.
func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// indexHTML adds the security policy and the bridge script, and checks the page has no inline code the policy would block.
func indexHTML(code []byte) ([]byte, error) {
	s := string(code)
	if strings.Contains(s, "Content-Security-Policy") || strings.Contains(s, "bridge.js") {
		return nil, fmt.Errorf("index.html already has a policy or the bridge script")
	}
	visible := regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(s, "") // comments may mention tags
	if regexp.MustCompile(`<script(?:\s[^>]*)?>[^<\s]`).MatchString(visible) || regexp.MustCompile(`(?i)\sstyle\s*=`).MatchString(visible) || strings.Contains(visible, "<style") {
		return nil, fmt.Errorf("index.html contains inline script or style, which the policy forbids")
	}
	if len(reModule.FindAllString(s, -1)) != 1 {
		return nil, fmt.Errorf("index.html must contain exactly one module script")
	}
	meta := `<meta http-equiv="Content-Security-Policy" content="` + strings.ReplaceAll(desktop.CSP(), `'`, "&#39;") + `" />`
	var buf bytes.Buffer
	idx := strings.Index(s, "<head>")
	if idx < 0 {
		return nil, fmt.Errorf("index.html has no <head>")
	}
	buf.WriteString(s[:idx+len("<head>")])
	buf.WriteString("\n    " + meta)
	rest := s[idx+len("<head>"):]
	rest = strings.Replace(rest, `<script type="module"`, `<script src="./bridge.js"></script>`+"\n    "+`<script type="module"`, 1)
	buf.WriteString(rest)
	return buf.Bytes(), nil
}

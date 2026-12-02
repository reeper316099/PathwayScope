// Package reactome is the client for Reactome's Content Service (genes, pathways, participants, hierarchy, interactors, diagrams)
// and Analysis Service (gene-list enrichment). It turns Reactome's JSON into the app's own shapes.
package reactome

import (
	"context"
	"regexp"
	"sync"

	"github.com/reeper316099/PathwayScope/go/internal/jscompat"
)

// jsSpace is the character class JavaScript's \s matches.
const jsSpace = `[\s\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`

var (
	reBreak  = regexp.MustCompile(`(?i)<br` + jsSpace + `*/?>|</p>`)
	reTag    = regexp.MustCompile(`<[^>]*>`)
	reEntity = regexp.MustCompile(`&(amp|lt|gt|quot|#39|nbsp|apos);`)
	reBlanks = regexp.MustCompile(`[ \t]+`)
	reLines  = regexp.MustCompile(`\n{3,}`)
	entities = map[string]string{"&amp;": "&", "&lt;": "<", "&gt;": ">", "&quot;": `"`, "&#39;": "'", "&nbsp;": " ", "&apos;": "'"}
	symbolRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,29}$`)
)

// StripHTML turns the HTML Reactome returns (highlight spans, links, <br>) into plain text; the result is always shown as text.
func StripHTML(html string) string {
	s := reBreak.ReplaceAllString(html, "\n")
	s = reTag.ReplaceAllString(s, "")
	s = reEntity.ReplaceAllStringFunc(s, func(m string) string { return entities[m] })
	s = reBlanks.ReplaceAllString(s, " ")
	s = reLines.ReplaceAllString(s, "\n\n")
	return jscompat.Trim(s)
}

// IsValidSymbolInput reports whether text is an acceptable gene-symbol-like search term (keeps odd characters out of URLs).
func IsValidSymbolInput(text string) bool { return symbolRe.MatchString(jscompat.Trim(text)) }

// parallel runs functions at the same time and returns the first error; the others are cancelled through their context.
func parallel(ctx context.Context, fns ...func(ctx context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var mu sync.Mutex
	var first error
	for _, fn := range fns {
		wg.Add(1)
		go func(fn func(ctx context.Context) error) {
			defer wg.Done()
			if err := fn(ctx); err != nil {
				mu.Lock()
				if first == nil {
					first = err
					cancel()
				}
				mu.Unlock()
			}
		}(fn)
	}
	wg.Wait()
	return first
}

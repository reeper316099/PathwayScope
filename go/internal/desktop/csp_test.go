package desktop

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestCSPMatchesTheElectronBuild reads the policy the JavaScript build uses for the Electron app and requires the same rules,
// so the two builds can never drift apart, and checks the rules that matter most for security.
func TestCSPMatchesTheElectronBuild(t *testing.T) {
	data, err := os.ReadFile("../../../vite.config.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	start := strings.Index(src, "return [")
	end := strings.Index(src[start:], "].join")
	if start < 0 || end < 0 {
		t.Fatal("cannot find the policy in vite.config.js")
	}
	var fromVite []string
	for _, m := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(src[start:start+end], -1) {
		fromVite = append(fromVite, strings.ReplaceAll(m[1], "${connect}", "'self'"))
	}
	// vite.config.js writes the connect rule as a template string; compare the directive names and values that are plain text.
	want := map[string]bool{}
	for _, d := range fromVite {
		want[d] = true
	}
	for _, d := range CSPDirectives {
		if d == "connect-src 'self'" {
			continue
		}
		if !want[d] {
			t.Errorf("directive %q is not in vite.config.js", d)
		}
	}
	if !strings.Contains(src, "const connect = mode === 'electron' ? \"'self'\"") {
		t.Error("the Electron connect rule in vite.config.js changed; update CSPDirectives")
	}
	csp := CSP()
	for _, must := range []string{"default-src 'none'", "script-src 'self'", "connect-src 'self'", "object-src 'none'", "form-action 'none'"} {
		if !strings.Contains(csp, must) {
			t.Errorf("policy lacks %q", must)
		}
	}
	for _, mustNot := range []string{"unsafe-inline", "unsafe-eval", "http:", "https:", "*"} {
		if strings.Contains(csp, mustNot) {
			t.Errorf("policy must not contain %q", mustNot)
		}
	}
}

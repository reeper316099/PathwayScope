package desktop

import (
	"strings"
	"testing"
)

// TestCSPRules requires the rules that matter most for security: nothing may load or run code from outside the app.
func TestCSPRules(t *testing.T) {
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

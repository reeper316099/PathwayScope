package desktop

import "strings"

// CSPDirectives are the Content-Security-Policy rules of the page in the desktop app. They are the same rules the JavaScript
// build puts in the page for the Electron app (vite.config.js, mode "electron"): the page may load code, styles and images
// only from the app itself and may not connect to any network address; Go does all network access.
var CSPDirectives = []string{
	"default-src 'none'",
	"script-src 'self'",
	"style-src 'self'",
	"img-src 'self' data: blob:",
	"font-src 'self'",
	"connect-src 'self'",
	"object-src 'none'",
	"base-uri 'none'",
	"form-action 'none'",
}

// CSP returns the policy as one string for a <meta http-equiv="Content-Security-Policy"> tag.
func CSP() string { return strings.Join(CSPDirectives, "; ") }

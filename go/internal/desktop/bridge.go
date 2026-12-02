package desktop

import (
	"context"
	"sync"
)

// AppContext holds the app's context once the window has started. It is a separate type so that Bridge itself has no
// exported method besides the eight the page may call.
type AppContext struct {
	mu  sync.Mutex
	ctx context.Context
}

// Set stores the context.
func (a *AppContext) Set(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	a.mu.Unlock()
}

// Get returns the stored context (a background one before startup has finished).
func (a *AppContext) Get() context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

// Bridge is the object the web page can call. Wails exposes EVERY exported method of it to the page, so this list is the whole
// attack surface and a test pins it to exactly these eight functions (menu events are the ninth capability, sent the other way).
// Arguments are untyped on purpose: the page is not trusted, so Services re-validates everything.
type Bridge struct {
	svc *Services
	app *AppContext
}

// NewBridge wraps the services for the web page.
func NewBridge(svc *Services, app *AppContext) *Bridge { return &Bridge{svc: svc, app: app} }

// context returns the app context.
func (b *Bridge) context() context.Context { return b.app.Get() }

// FetchJson fetches a URL from an allowlisted host through the validated, cached, rate-limited pipeline.
func (b *Bridge) FetchJson(url, options any) any { return b.svc.FetchJSON(b.context(), url, options) }

// SaveFile asks for a file name with a native dialog and writes the file.
func (b *Bridge) SaveFile(request any) any { return b.svc.SaveFile(request) }

// OpenExternal opens an allowlisted https link in the system browser.
func (b *Bridge) OpenExternal(url any) any { return b.svc.OpenExternal(url) }

// GetAppInfo returns the app name, version and platform.
func (b *Bridge) GetAppInfo() any { return b.svc.GetAppInfo() }

// ListCache lists the cached responses, their folder, total size and pinned owners.
func (b *Bridge) ListCache() any { return b.svc.ListCache() }

// DeleteCacheEntry deletes one cached response by key, or all of them for "all".
func (b *Bridge) DeleteCacheEntry(key any) any { return b.svc.DeleteCacheEntry(key) }

// RemoveCacheOwner deletes the cached data that belongs only to one library item.
func (b *Bridge) RemoveCacheOwner(owner any) any { return b.svc.RemoveCacheOwner(owner) }

// SetCachePinned pins or unpins a library item's cached data.
func (b *Bridge) SetCachePinned(owner, pinned any) any { return b.svc.SetCachePinned(owner, pinned) }

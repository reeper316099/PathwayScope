// Desktop bridge: gives the page the same `window.api` the Electron preload exposed (nine functions), on top of the Go shell.
// In the real app the calls go through the Wails runtime. In the headless end-to-end server (tests only, which sets a
// <meta name="ps-api-endpoint"> tag) they go over HTTP to the same Go code. This file holds no secrets and no logic: every
// argument is validated again in Go.
(() => {
  'use strict';
  const expect = (condition, message) => {
    if (!condition) throw new TypeError(message);
  };
  const endpoint = document.querySelector('meta[name="ps-api-endpoint"]')?.content ?? null;
  const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

  // Anything that goes wrong before the page can talk to Go is remembered and shown if the desktop runtime does not start.
  const problems = [];
  window.addEventListener('error', (e) => problems.push(`error: ${e.message} (${e.filename}:${e.lineno})`));
  window.addEventListener('unhandledrejection', (e) => problems.push(`rejected promise: ${e.reason?.message ?? e.reason}`));
  document.addEventListener('securitypolicyviolation', (e) =>
    problems.push(`policy ${e.violatedDirective} blocked ${e.blockedURI || 'inline'} (${e.sourceFile || ''}:${e.lineNumber})`),
  );
  let panel = null;

  // Shows a plain, visible explanation instead of leaving the page blank (this is also what a user would report).
  function showProblem(title) {
    if (panel || !document.body) return;
    const facts = [
      `address: ${location.href}`,
      `window.go: ${typeof window.go}, members: ${Object.keys(window.go ?? {}).join(',') || 'none'}`,
      `window.go.desktop: ${typeof window.go?.desktop}`,
      `window.go.desktop.Bridge: ${typeof window.go?.desktop?.Bridge}`,
      `window.runtime: ${typeof window.runtime}, EventsOn: ${typeof window.runtime?.EventsOn}`,
      `window.wails: ${typeof window.wails}, WailsInvoke: ${typeof window.WailsInvoke}, wailsbindings: ${typeof window.wailsbindings}`,
      `webkit message handlers: ${Object.keys(window.webkit?.messageHandlers ?? {}).join(',') || 'none'}`,
      `scripts: ${[...document.scripts].map((x) => x.getAttribute('src') || 'inline').join(', ')}`,
      ...problems.map((p) => `- ${p}`),
    ];
    panel = document.createElement('pre');
    panel.setAttribute('role', 'alert');
    panel.textContent = `PathwayScope: ${title}\n\n${facts.join('\n')}`;
    Object.assign(panel.style, {
      position: 'fixed', inset: '0', zIndex: '99999', margin: '0', padding: '24px', overflow: 'auto', whiteSpace: 'pre-wrap',
      background: '#1b0a0a', color: '#ffd7d7', font: '14px/1.5 ui-monospace, Menlo, monospace',
    });
    document.body.append(panel);
  }

  // Waits (up to 10 s) until the Wails runtime has injected its objects.
  async function wails() {
    for (let i = 0; i < 400; i += 1) {
      if (window.go?.desktop?.Bridge && window.runtime?.EventsOn) return;
      await sleep(25);
    }
    showProblem('the desktop runtime did not start (the page cannot reach the Go backend)');
    throw new Error('The desktop runtime did not start.');
  }

  // Calls one Go function by name and returns its answer.
  async function call(name, ...args) {
    if (endpoint) {
      const res = await fetch(`${endpoint}${name}`, { method: 'POST', body: JSON.stringify(args) });
      return res.json();
    }
    await wails();
    // A call that is never answered would otherwise leave the page waiting forever.
    const answer = await Promise.race([
      window.go.desktop.Bridge[name](...args),
      sleep(20_000).then(() => {
        showProblem(`the Go backend did not answer ${name} within 20 seconds`);
        throw new Error(`The Go backend did not answer ${name}.`);
      }),
    ]);
    return answer;
  }

  // Copies only the option fields the Go side understands.
  function pickFetchOptions(options = {}) {
    expect(options && typeof options === 'object', 'options must be an object');
    const { method, headers, body, cacheTtlSeconds, timeoutMs, label, kind, owners } = options;
    return { method, headers, body, cacheTtlSeconds, timeoutMs, label, kind, owners };
  }

  const api = {
    // Fetches a URL via the Go backend (allowlist, rate limit, disk cache).
    fetchJson: (url, options) => {
      expect(typeof url === 'string', 'url must be a string');
      return call('FetchJson', url, pickFetchOptions(options));
    },
    // Asks Go to show a native "Save as" dialog and write the file.
    saveFile: (request) => {
      expect(request && typeof request === 'object', 'request must be an object');
      const { defaultName, content, encoding } = request;
      return call('SaveFile', { defaultName, content, encoding });
    },
    // Opens an allowlisted https link in the system browser.
    openExternal: (url) => {
      expect(typeof url === 'string', 'url must be a string');
      return call('OpenExternal', url);
    },
    // Returns app name, version and platform for the About dialog.
    getAppInfo: () => call('GetAppInfo'),
    // Lists cached lookups for the Home page and "Manage stored data".
    listCache: () => call('ListCache'),
    // Deletes one cached lookup by key, or every one with the word "all".
    deleteCacheEntry: (key) => {
      expect(typeof key === 'string', 'key must be a string');
      return call('DeleteCacheEntry', key);
    },
    // Deletes the cached data that belongs only to one library item; shared data stays.
    removeCacheOwner: (owner) => {
      expect(typeof owner === 'string', 'owner must be a string');
      return call('RemoveCacheOwner', owner);
    },
    // Pins or unpins a library item's cached data (pinned data is served as a frozen snapshot).
    setCachePinned: (owner, pinned) => {
      expect(typeof owner === 'string', 'owner must be a string');
      return call('SetCachePinned', owner, pinned === true);
    },
    // One-way subscription to native menu actions; returns a function that unsubscribes.
    onMenuAction: (callback) => {
      expect(typeof callback === 'function', 'callback must be a function');
      let off = () => {};
      let closed = false;
      if (endpoint) {
        const source = new EventSource(`${endpoint}../__events`);
        source.onmessage = (event) => callback(JSON.parse(event.data));
        off = () => source.close();
      } else {
        wails().then(() => {
          if (!closed) off = window.runtime.EventsOn('menu:action', callback);
        });
      }
      return () => {
        closed = true;
        off();
      };
    },
  };
  Object.freeze(api);
  Object.defineProperty(window, 'api', { value: api, writable: false, configurable: false });

  // Never let the app window navigate away: external links go to the system browser (Go re-checks the host allowlist),
  // everything else is ignored. This replaces Electron's will-navigate and window-open handlers.
  document.addEventListener(
    'click',
    (event) => {
      const link = event.target instanceof Element ? event.target.closest('a[href]') : null;
      if (!link) return;
      const url = new URL(link.href, location.href);
      if (url.origin === location.origin) return; // in-app links (#/home ...)
      event.preventDefault();
      if (!link.hasAttribute('data-external') && /^https?:$/.test(url.protocol)) api.openExternal(url.href);
    },
    true,
  );
  window.open = (url) => {
    if (typeof url === 'string' && /^https:/i.test(url)) api.openExternal(url);
    return null;
  };
})();

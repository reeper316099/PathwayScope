# Phase 5 report: the page without Node

Date: 2026-12-01. Machine: Apple M2, 16 GB, macOS 27.0.1. Go 1.27.4, Wails 2.17.1, esbuild 0.28 (Go library).

## Short answer

**The desktop app is now built end to end without Node.** A fresh copy of the repository with no `node_modules` and no `node` on the PATH builds, signs and packages the macOS app using only Go and Wails. The page is no longer bundled: it ships as the project's own native ES modules plus three committed, vendored libraries, prepared by a 0.2-second Go program instead of `npm ci` (19.9 s) plus Vite (1.7 s). **The price: the page is bigger (0.98 MB against 0.74 MB, +32%), the app 0.2 MB bigger (12.1 MB), and page load is slower in WebKit (about +20 ms, +22%) and slightly faster in Chromium (-6 ms)**, measured headless. All tests pass: 282 unit tests, 10 Go end-to-end tests in headless Chromium and WebKit, and the website and Electron builds still build.

## What changed

| Change | Where |
| --- | --- |
| The three npm libraries the page uses (Chart.js 4.6.1, Cytoscape 3.34.4, DOMPurify 3.4.17) are vendored: one self-contained minified ES module each, with their licences | `src/vendor/`, refreshed by the developer tool `scripts/vendor-libs.mjs` |
| The three `import 'chart.js'`-style imports became relative imports of the vendored files, so the page needs no bundler and no import map | `src/ui/enrichmentChart.js`, `src/ui/networkView.js`, `src/core/diagramSanitize.js` |
| New Go program that prepares the page: copies `src/`, minifies every file on its own (no bundling), adds the Content-Security-Policy and the bridge script to `index.html`, adds `modulepreload` hints, and **fails if any module imports something by a bare name** (found with esbuild's parser, with a negative test) | `go/tools/prepare` |
| The page policy now has one source in Go, and a test requires it to match the rules the Electron build uses | `go/internal/desktop/csp.go` |
| The shell script that needed Node was removed; CI builds the page with `go run ./tools/prepare` | `go/scripts/` (deleted), `.github/workflows/ci.yml` |

The website and Electron builds still use Vite and still work (both build; their output is the same size as before, 737 KB).

## Build: Node versus no Node

| | Before (Phase 4) | Now |
| --- | ---: | ---: |
| Tools needed to build the desktop app | Node 22, npm, Vite, Go, Wails | Go, Wails |
| Installing build dependencies | `npm ci`: 19.9 s, `node_modules` 205 MB | nothing |
| Preparing the page | Vite: 1.7 s | `go run ./tools/prepare`: 0.2 s (median of 3) |
| Rebuilding the app after a small change | 1.8 s | 2.5 s (includes the 0.2 s) |
| Proof | n/a | built from a fresh copy with no `node_modules` and a PATH without `node`: page, app and signature all succeeded |

Node is still used by developers for the JavaScript unit tests, the Playwright test runner and the vendoring tool; none of that is needed to build or run the app.

## Size

| | Phase 4 (bundled by Vite) | Now (native modules) | Change |
| --- | ---: | ---: | ---: |
| The page (all files) | 0.74 MB in 3 files | 0.98 MB in 54 files | +32% |
| App bundle (`.app`) | 11.9 MB | 12.1 MB | +0.2 MB |
| Installer image (`.dmg`) | 5.6 MB | 5.7 MB | +0.1 MB |
| Against Electron (259.5 MB app, 122.9 MB image) | 21.8x, 21.9x smaller | 21.4x, 21.6x smaller | |

Why bigger: Vite removed unused code across modules and shared helpers when it bundled; minifying each file separately cannot. The three vendored libraries alone are 0.8 MB (Cytoscape 566 KB, Chart.js 197 KB, DOMPurify 36 KB). Shrinking this would need a different approach (for example a lighter graph library); I did not try.

## Page load, measured headless

[`tools/measure-page-load.mjs`](../../go/tools/measure-page-load.mjs): a fresh browser context per run, the same Go backend, the time until the Home page's Library card is visible, 44 runs per variant, the first 3 of each pass dropped. This measures the page on a local HTTP server, not the real window (where the page is served from inside the program).

| Engine | Bundled by Vite | Native modules, no hints | Native modules with `modulepreload` (final) | Requests per load |
| --- | ---: | ---: | ---: | --- |
| WebKit (what the macOS window uses) | 87-89 ms | 108 ms | 109 ms | 8 against 53 |
| Chromium | 68-71 ms | 75 ms | 65 ms | 9 against 54 |

- In Chromium the preload hints more than recover the cost (65 ms against 71 ms for the bundle).
- In WebKit they changed nothing: about 20 ms slower than the bundle. Why, I did not find out (it may simply be the cost of 53 requests; the real window serves them from inside the program, which may be cheaper).
- 20 ms is small next to the 640 ms the app needs from launch to a cached first request, but it is not free. The real-window effect is **not measured**; it needs another launch benchmark, which I will only run with your OK.

## How it was checked

- **Ran and passed:** 282 unit tests; both Vite builds (website and Electron); the Go unit tests including the policy-matches-Electron test and the shipped-bridge-name tests; 10 end-to-end tests in headless Chromium and 10 in headless WebKit against the Node-free page; lint and formatting.
- **New end-to-end test:** the page is loaded as `bridge.js` then `main.js` (no generated bundle, nothing under `/assets/`), more than 20 modules are fetched, the core and UI modules and the three vendored libraries are among them, and the page carries the strict policy with no inline code, no `eval`, no network sources.
- **Negative test of the build tool:** an import by a bare name (`'dompurify'`) is refused with a clear message.
- **Website tests:** the 15 hermetic website tests (headless Chrome, live services blocked) pass after the import change.
- **Not run:** Electron end-to-end tests (they open windows; the Electron app builds, its tests were not rerun); the real native window with the new page (not launched); Windows and Linux.

## Mistakes and fixes

- My first import checker matched ordinary words in strings and rejected valid files; replaced by esbuild's own scanner, with a negative test that first revealed the replacement was not scanning anything (non-bundled builds do not report imports); fixed by scanning with everything marked external.
- A stray debugging file in `go/` (left from an experiment) broke the "fresh copy" build; found because the proof build used a copy of the working tree. Removed.
- `modulepreload` was meant to recover the cost in both engines; it did so only in Chromium.

## Next

Phase 6: packaging, CI and release for macOS, Windows and Linux (bundle identifier, icons, installers or archives, checksums, the release workflow), and a one-time import of the library and history that live in the old page storage. Before that I would like one more short real-window session to measure the new page's startup in WebKit and to check the menu, the Save dialog and window-position restore, if you agree.

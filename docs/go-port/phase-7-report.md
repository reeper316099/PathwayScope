# Phase 7 report: cutover, and the final Electron vs Go comparison

Phase 7 removes the Electron and Node **runtime** from the repository. The desktop app is now only the Go (Wails) program in `go/`. Node stays as a **developer-only** tool for the unit tests, the browser build and the Playwright test runner; nothing the app ships or runs needs it.

The last commit that still contained the Electron app is `2ab584b` (`git show 2ab584b:electron/main.js`). The last Electron release is v0.2.0.

## What was removed

| Removed | Why |
| --- | --- |
| `electron/` (9 files, 1,011 lines): main process, IPC, validation, allowlist, disk cache, menu, window state | replaced by the Go packages in `go/internal` and `go/main.go`, `go/menu.go` |
| `electron-builder.yml`, `scripts/after-pack.cjs`, `scripts/dev-electron.mjs`, `scripts/make-icons.mjs`, `scripts/render-icon.cjs`, the generated icons in `build/` | Electron packaging and dev tools (the icon source `build/icon.svg` stays) |
| The old `release.yml` (Electron installers) | replaced: `release-go.yml` was renamed to `release.yml`, tags are now `v*` (not `go-v*`), and the files are named `PathwayScope-<version>-...` (no "Go") |
| `tests/e2e/electron`, `tests/e2e/packaged`, and the unit tests that tested `electron/` (`validate`, `remoteFetch`, the disk-cache half of `dataManagement`) | the same behaviour is tested in Go (`go test -race`) and in `tests/e2e/go` |
| `electron` and `electron-builder` from `package.json`, the `electron` build mode in `vite.config.js`, the `electron` and `packaged` Playwright projects | nothing uses them |
| `go/tools/gen-vectors*.mjs` and `bench-p2-js.mjs` | they imported the deleted `electron/` code; see the limits below |

## What changed in the page code

- `isElectron()` became `isDesktop()` (it only ever meant "the bridge is there"), and comments now say "desktop app" and "Go backend".
- The browser half of the old data-management test was kept (`tests/unit/dataManagement.test.js`); the Electron half moved to Go earlier.
- The Go CSP test no longer reads `vite.config.js` (it used to check the Electron rules there). It now checks the security rules directly (no unsafe-inline, no unsafe-eval, no http/https/wildcard, `connect-src 'self'`).
- README, `docs/ARCHITECTURE.md`, the CI and release workflows and `go/README.md` were rewritten to describe the Go app.

## Final comparison: Electron v0.2.0 vs Go

All numbers were measured in earlier phases (see the linked reports) on the same Mac; installer sizes are the real release files.

| | Electron v0.2.0 | Go | Result |
| --- | ---: | ---: | --- |
| macOS installer | 122.9 MB (arm64) + 129.7 MB (x64) | 12.4 MB (one universal file) | about 10x smaller |
| Windows installer / portable | 121.5 MB / 110.6 MB | 7.5 MB / 5.7 MB | 16x / 19x smaller |
| Linux deb | 102.0 MB | 4.8 MB | 21x smaller |
| Installed app on disk (macOS arm64) | 259.5 MB | 11.9 MB | 21.8x smaller |
| Memory 4 s after launch (median of 6 warm runs, physical footprint) | 193 MB | 96.5 MB | 2.0x less |
| Time until the first request has gone through the backend (median of 6 warm runs) | 0.79 s | 0.64 s | about 20% faster |
| Same, first launch after a fresh install (1 sample each) | 1.51 s | 2.01 s | slower |
| Needed to build the desktop app | Node 22, npm, Vite, Electron, electron-builder | Go and Wails | no Node |
| Install dev dependencies | `npm ci`: 19.9 s, `node_modules` 205 MB | none for the app; `node_modules` for tests only: 104 MB | about half |
| Preparing the page | Vite 1.7 s | `go run ./tools/prepare` 0.2 s | faster |

Source reports: [phase 0](phase-0-report.md) (Electron baseline), [phase 4](phase-4-report.md) (startup and memory), [phase 5](phase-5-report.md) (no-Node page build), [phase 6](phase-6-report.md) (installers).

Code size now: 7,415 lines of page JavaScript (unchanged, shared with the website), about 7,300 lines of non-test Go (includes the test servers and tools) with about 3,400 lines of Go tests; the Electron main process was 1,011 lines.

### Where Go is not faster

Pure computation in Go is not uniformly faster than Node's V8 for this app's small workloads (phases 1 to 3): parsing a 20,000-row session was about 5x slower in Go, formatting 100,000 p-values about 2x to 10x slower, and gene-list parsing about 2x slower. Go was much faster on cache accounting (about 620x and 3,100x, mostly because the JavaScript version re-read files). None of these decide the user experience; startup, size and memory do. The first launch after a fresh install was also slower in Go (2.01 s against 1.51 s; one sample each).

## Verified in this phase

- `go vet` and `go test -race` on `./internal/...` and `./cmd/...`: all 20 Go packages with tests pass (run again after the removal).
- Unit tests: 251 passed (16 files). Lint and the Prettier check pass.
- Hermetic web end-to-end tests: 15 passed. Desktop page end-to-end tests: 22 passed (11 in Chromium, 11 in WebKit). All headless; no window opened.
- GitHub Actions on the cutover commit: CI passed, and a manual Release run passed on all three systems.
- The page and the e2e server rebuild with `go run ./tools/prepare` and `go build`, without Electron.

## NOT verified or not done

- **The renamed `release.yml` has never run for a tag.** It did run by hand after the rename (macOS, Windows and Linux builds passed, `publish` skipped as designed, nothing released), so only the tag-triggered publish step is untested.
- No release or tag was created. The next release version is for you to pick; `CHANGELOG.md` has an Unreleased section.
- A real-window check on macOS found and fixed a window-height drift bug; menu items, shortcuts and Save/Open dialogs are still unchecked, and nothing was run in a real window on Windows or Linux. See [real-window-check-mac.md](real-window-check-mac.md).
- The recorded test vectors in `go/testdata/vectors` are now frozen: the scripts that recorded them from the JavaScript code were deleted (they needed `electron/`). To re-record you would check out `2ab584b`.
- The cache and window-state formats are unchanged, so an existing v0.2.0 library is picked up once (see phase 6 for the limits of that import).
- Unsigned builds, no auto-update, WebView2 and WebKitGTK are required on Windows and Linux (phase 6).
- `go/` was kept as a folder instead of moving the Go module to the repository root. Moving it would only rename paths; say if you want it.

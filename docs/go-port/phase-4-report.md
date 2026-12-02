# Phase 4 report: the Wails shell (the app runs in Go)

Date: 2026-12-01. Machine: Apple M2, 16 GB, macOS 27.0.1. Go 1.27.4, Wails 2.17.1, Node 22.15.1 (only to build the page).

## Short answer

**The desktop app now exists as a Go program: a native window around the existing page, with the same nine page-facing capabilities, the same native menu and shortcuts, and window position saved between runs. The macOS app is 11.9 MB instead of 259.5 MB (21.8x smaller) and the installer image is 5.6 MB instead of 122.9 MB (21.9x smaller).** The real page runs against the real Go backend in headless Chromium and WebKit, 9 tests each, all passing. **What I have not done is open the real native window**, so startup time, memory, the native menu, the "Save as" dialog and the Wails runtime bridge are built but not yet run. I will ask for permission to launch it once.

## What was built

| Piece | Where | What it does |
| --- | --- | --- |
| Backend | `go/internal/desktop` | the eight request-and-answer functions (`FetchJson`, `SaveFile`, `OpenExternal`, `GetAppInfo`, `ListCache`, `DeleteCacheEntry`, `RemoveCacheOwner`, `SetCachePinned`) with the same `{ok, ...}` answers as the Electron version; no window code, so it is fully testable |
| Bridge | `go/internal/desktop/bridge.go` | the one object the page can call; a test pins its exported methods to exactly those eight |
| Shell | `go/main.go`, `go/menu.go` | Wails window (1280x820 default, 1000x700 minimum), native menu with the same items and shortcuts, native dialogs, single-instance lock, window state |
| Window state | `go/internal/windowstate` | saves size, position and maximised flag in the same `window-state.json` format |
| Page bridge | `go/frontend/bridge.js` | gives the page `window.api` with the same nine functions (frozen), and keeps the window from navigating away |
| Test harness | `go/cmd/e2eserver` | **test only**: serves the page and the same Bridge over HTTP on 127.0.0.1 with recorded real API responses, so headless browsers can test the real page against the real Go code; never shipped |
| Page build | `go/scripts/prepare-frontend.sh` | builds the page (still with Node until Phase 5) and puts it where Go embeds it |

The page's only change: the About line shows the runtime name the backend reports instead of always saying "Electron".

The data folder is the same one the Electron version used (`~/Library/Application Support/PathwayScope/pathwayscope-data-cache` and the same file format), so **an existing cache is reused**.

## Size and build

| | Electron (v0.2.0) | Go (Wails) | Go vs Electron |
| --- | ---: | ---: | ---: |
| macOS arm64 installer image | 122.9 MB | 5.6 MB (`.dmg`) | 21.9x smaller |
| Installed app (`.app`) | 259.5 MB | 11.9 MB | 21.8x smaller |
| The program itself | 250 MB framework + small launcher | 12.0 MB single binary | |
| The page (HTML, CSS, JS) | 0.73 MB | 0.74 MB | same |
| Cold build from nothing (cache cleared) | not measured | 35.8 s | |
| Rebuild after a small change | not measured | 1.8 s | |

The Go app uses the system's own web view (WebKit on macOS) instead of shipping Chromium, which is where almost all of the saving comes from. The 11.9 MB include the Go runtime, our services, Wails, and the page. The binary links only system frameworks.

Not compared: build time of Electron packaging (never timed in Phase 0), and installer sizes on Windows and Linux (Phase 6).

## How it was checked

- **Go unit tests (ran and passed, race detector on):** the eight functions with their validation (bad owners, keys, names, hosts, base64, cancelled dialogs, bad links), the pinned list of exported bridge methods, the data folder rules, and the window-state file (round trip, corrupt and out-of-range files, Electron-format files). Coverage: windowstate 92.6%, desktop 66.0% (the rest is error branches and opening the system file manager).
- **Mutation check:** I broke the backend in 8 places (pin flag, "delete all", cancel handling, link allowlist, data folder name, size total, window-size limit, maximised flag); all 8 were caught.
- **End-to-end, headless (ran and passed):** 9 tests in headless **Chromium** and the same 9 in headless **WebKit** (the engine behind the macOS and Linux web views), about 5 seconds each. They run the real page against the real Go backend with **recorded real Reactome, UniProt and NCBI responses**, and cover: Home as start page and an honest empty state; a gene lookup with its protein name and ClinVar count; every cached file tagged on disk and shared data owned by nobody; the HER2 alias becoming one ERBB2 card; a full enrichment analysis with unmapped list, tagged cache, a saved session file and an Analysis card; pinning (files aged 400 days are still served and no request is made); deleting one item without touching others; styles set from JavaScript really applied; native menu events reaching the page; and security (exactly nine functions, frozen, calls to other hosts blocked by the policy, refused requests carry their error codes, only allowlisted links reach the system browser and the page never navigates away).
- **CI:** two new jobs run these on every push (the Go packages with the race detector, and the headless end-to-end suite in both engines).
- **Not run:**
  - **The real window.** The native menu, the "Save as" and "Open" dialogs, `window.go.desktop.Bridge` and the menu-event subscription inside a real Wails window, window-position restore, single-instance behaviour, and the actual **startup time and memory** are not verified. The bridge script was written from Wails' documented interface; the headless tests exercise its HTTP path and the same Go bridge methods, not the Wails runtime path.
  - Windows and Linux builds.
  - The packaged app was built and ad-hoc signed, but not launched.

## Found along the way

1. **WebKit logs a policy complaint.** In WebKit the page's strict Content-Security-Policy produces a console message ("Refused to apply a stylesheet...") when the page sets styles from JavaScript; Chromium stays silent. I investigated whether styles are really blocked: small probes and a rendering test show they are **applied** in WebKit (tree indentation, bar widths). The tests ignore exactly that one message in WebKit and stay strict in Chromium. I could not confirm how the real macOS window behaves.
2. **Library and history do not carry over from Electron.** The Home library, the recent list and saved sessions live in the page's own storage, which is a different store in the Go app. The cached data files do carry over. A one-time import is a candidate for Phase 6 or 7.
3. **Page navigation guard.** Electron blocked navigation natively; Wails has no equivalent hook, so `bridge.js` intercepts link clicks and `window.open` (external links go to the system browser through the allowlisted function, everything else is dropped). Script-initiated navigation is not blocked natively; the page never does that, and its policy and sanitising prevent injected code.
4. **iCloud and signing again.** `wails build` could not sign inside the iCloud-synced folder (extended attributes), as with Electron; the README documents the copy-then-sign step.

## Known differences from the Electron version

- No zoom items in the View menu (Wails has no zoom roles); Reload and full screen are there.
- The bundle identifier is still Wails' default (`com.wails.pathwayscope`); to be set in Phase 6.
- Developer tools are not in the production build.
- Source lines of the shell and backend: 691 in Go and the bridge script, 460 in the Electron main, menu, IPC, preload and window-state files (Go has explicit error handling and the window-state parsing).

## Next

I need your permission for one real launch (a visible window, closed again) to measure startup time and memory against the Electron numbers from Phase 0, and to check the native menu, the Save dialog and the bridge in a real window. After that, Phase 5: a page build without Node (vendored libraries, native ES modules), and the same headless suite as the proof.

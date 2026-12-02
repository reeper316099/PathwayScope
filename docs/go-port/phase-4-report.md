# Phase 4 report: the Wails shell (the app runs in Go)

Date: 2026-12-01. Machine: Apple M2, 16 GB, macOS 27.0.1. Go 1.27.4, Wails 2.17.1, Node 22.15.1 (only to build the page).

## Short answer

**The desktop app exists as a Go program and opens a real native window, but in that real window the page does not finish starting: its calls into the Go backend never complete, so the main area stays blank. This is an open bug, found by the one real launch you approved.** What works: the window opens, the native menu bar (File, Edit, Go, View, Window, Help) is there, the page loads and is styled correctly in the real macOS web view, the process shuts down cleanly. The macOS app is 11.9 MB instead of 259.5 MB (21.8x smaller) and the installer image is 5.6 MB instead of 122.9 MB (21.9x smaller). In headless Chromium and WebKit, which use the same page and the same Go bridge code over HTTP, all 9 end-to-end tests pass. So Phase 4 is **not finished**: the Wails runtime path inside a real window is broken and undiagnosed.

## The one real launch

Done once, with a throw-away data folder (`PATHWAYSCOPE_USER_DATA`), by [`tools/launch-once.py`](../../go/tools/launch-once.py): start the app, wait for the page's first call to reach the Go backend (it would write a cache file), measure memory after 5 s, take one screenshot, quit.

| Result | |
| --- | --- |
| Window opened, process alive | yes |
| Page loaded and styled in the real macOS web view | yes ([screenshot](screenshots/phase4-real-window.png)) |
| Native menu bar | yes: File, Edit, Go, View, Window, Help (visible in the full screenshot, which I did not commit because it shows your desktop; menu items and shortcuts were not clicked) |
| Page reached the Go backend within 40 s | **no**: no cache file was written, and the page shows "Reactome release: loading..." with an empty main area |
| Processes | the app plus 3 WebKit helpers (GPU, WebContent, Networking) = 4, the same count as Electron |
| Memory (physical footprint, 5 s after launch) | 94 MB (app 32 + WebKit helpers 62) against Electron's 193 MB; resident size 180 MB against 457 MB. **Understated:** the page was stuck, so it never did real work |
| Startup time to a working page | **not measurable**, because the page never finished starting |
| Quit | cleanly on SIGTERM, no leftover processes |

What the screenshot shows: the "Home" tab is visible, which only happens when the page found `window.api`, so my bridge script ran. The page then waits for `getAppInfo()`; my script waits up to 10 s for the Wails objects (`window.go.desktop.Bridge` and `window.runtime.EventsOn`) and then gives up with an error, which leaves the page blank. So one of the two objects never appeared.

What I checked without opening a window again:

- `wails generate module` lists all eight methods as `window['go']['desktop']['Bridge'][...]`, so the object path in my script is correct.
- In Wails' source the runtime and the bindings are injected through `/wails/runtime.js` and `/wails/ipc.js` placed at the start of the page's head, before the page's own security policy, so I do not yet see why they would be missing.
- The page's strict policy blocks nothing I can find on the Wails path.

I do not know the cause. The most useful next step is one more launch of a diagnostic build that prints what the page can see (`window.go`, `window.runtime`, `window.wails`, which scripts loaded) in the window itself, and that shows a clear error instead of a blank page if the runtime is missing. I have not launched again; you allowed one launch.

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

The data folder is the same one the Electron version used (`~/Library/Application Support/PathwayScope/pathwayscope-data-cache` and the same file format), so **an existing cache is reused** (checked by the unit tests and the headless suite, not in a real window).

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
- **Not run:** the native "Save as" and "Open" dialogs, clicking menu items, window-position restore, single-instance behaviour, the Wails runtime bridge working in a real window (it does not, see above), Windows and Linux builds. The packaged app was built and ad-hoc signed, and launched once.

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

1. **Fix the real-window bridge.** I need your OK for one more visible launch with a diagnostic build (it shows what the page can see and a clear error instead of a blank page). After the fix: re-measure startup time and memory with a working page, and check the menu, the Save dialog and window-position restore in the same launch.
2. Then Phase 5: a page build without Node (vendored libraries, native ES modules), with the same headless suite as the proof.

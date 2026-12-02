# Phase 4 report: the Wails shell (the app runs in Go)

Date: 2026-12-01. Machine: Apple M2, 16 GB, macOS 27.0.1. Go 1.27.4, Wails 2.17.1, Node 22.15.1 (only to build the page).

## Short answer

**The desktop app runs in a real native window: the page loads, talks to the Go backend through the Wails bridge, and fetches live Reactome data ("Reactome release: 98 (2026-09-18) · fetched live").** Measured on this Mac against the released Electron app, 7 launches each, alternating, with the same method:

| | Electron v0.2.0 | Go (Wails) | Go vs Electron |
| --- | ---: | ---: | ---: |
| Installer image (macOS arm64) | 122.9 MB | 5.6 MB | 21.9x smaller |
| Installed app | 259.5 MB | 11.9 MB | 21.8x smaller |
| Memory 4 s after launch (physical footprint, median of 6 warm runs) | 193 MB | 96.5 MB | 2.0x less |
| Time until the page's first request has gone through the backend and been cached (median of 6 warm runs) | 0.79 s | 0.64 s | about 20% faster, but see below |
| Same, first launch after a fresh install | 1.51 s | 2.01 s | slower (one sample each) |
| Processes | 4 | 4 | same |

**Startup honestly:** warm, Go was about 20% faster in the median (0.64 s against 0.79 s), but the runs overlap (Electron's fastest, 0.53 s, beat Go's slowest, 0.72 s) and each side has only 6 warm samples, so I would call it "similar, probably a little faster" rather than a win. A freshly installed or rebuilt Go app was slower on its very first launch (2.0 s against 1.5 s), probably macOS checking the new signature once. The 0.38 s I quoted for Electron in Phase 0 measures a different event ("Home page rendered", no network) and must not be compared with these numbers.

Two real launches were done earlier to find a blank-page bug; the cause was **my build process, not Wails** (see below), and a safeguard now stops it from happening silently. In headless Chromium and WebKit, 9 end-to-end tests each pass and CI is green.

## The real launches

Done with a throw-away data folder (`PATHWAYSCOPE_USER_DATA`) by [`tools/launch-once.py`](../../go/tools/launch-once.py): start the app, wait for the page's first call to reach the Go backend (it writes a cache file), measure memory 4 to 5 s later, take one screenshot, quit.

**Launch 1 (blank page).** The window opened and the page was styled, but the main area stayed blank with "Reactome release: loading..." and no cache file appeared in 40 s ([screenshot](screenshots/phase4-first-launch-stale-build.png)). Cause, found by comparing the two builds: after the first build I moved the bridge type into another Go package, which changed its name in the page from `window.go.main.Bridge` to `window.go.desktop.Bridge`, and updated the page script, **but I never re-ran the step that copies the page into the app**. The app embedded the old script, looked for an object that does not exist, waited 10 s and gave up, leaving the page blank. The headless tests did not catch it because they use the HTTP path of the same script, not the Wails path.

**Fixes.**

- The app now checks its embedded page script at startup and **refuses to start with a clear message** if it does not use the right bridge name (`desktop.CheckBridgeScript`, unit-tested, plus a test that the script in the repository matches the Go package).
- If the page cannot reach Go at runtime, it now shows a visible panel with what it can see (`window.go`, `window.runtime`, loaded scripts, any policy violations) instead of a blank window; the same happens if a call to Go is not answered within 20 s.
- `prepare-frontend.sh` is documented as required before every build.

**Launch 2 (working).**

| Result | |
| --- | --- |
| Window opened, page rendered and styled | yes ([screenshot](screenshots/phase4-real-window.png)) |
| Page reached the Go backend and got real data | yes: the footer shows Reactome release 98 fetched live, and a cache file "Reactome release information" (kind shared) was written to the data folder |
| Native menu bar | yes: File, Edit, Go, View, Window, Help (visible in the full screenshot, which I did not commit because it shows your desktop); no item was clicked |
| Time from starting the program until the page's first call to Go had returned | **2.2 s** (cold launch of a newly built app, one sample). This includes the live request to Reactome, which takes about 0.27 s (median of 3 timings), so about 2.0 s without it |
| Processes | the app plus 3 WebKit helpers (GPU, WebContent, Networking) = 4, the same count as Electron |
| Memory, physical footprint, 4 s after launch | **100 MB** (app 32 + WebKit helpers 68) against Electron's 193 MB; resident size 189 MB against 457 MB. Idle Home page, one sample |
| Quit | cleanly on SIGTERM, no leftover processes |

### The 7-launch benchmark

[`tools/bench-launch.py`](../../go/tools/bench-launch.py) alternates Go and Electron launches (Go first, then Electron, then Electron first, and so on), each with a fresh empty data folder. **Same measurement for both:** the time from starting the program until the page's first request (the Reactome release lookup the page makes at start) has gone through the backend, over the live network, and been written to the cache folder; then memory 4 s later; then the program is stopped. Raw data: [`bench/phase4-launch-benchmark.json`](bench/phase4-launch-benchmark.json).

| Run | 0 (first) | 1 | 2 | 3 | 4 | 5 | 6 | Median of 1 to 6 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Go, seconds | 2.01 | 0.66 | 0.64 | 0.72 | 0.64 | 0.59 | 0.64 | **0.64** |
| Electron, seconds | 1.51 | 0.86 | 1.10 | 0.74 | 0.76 | 0.53 | 0.82 | **0.79** |
| Go footprint, MB | 99 | 99 | 96 | 96 | 98 | 96 | 97 | **96.5** |
| Electron footprint, MB | 186 | 186 | 201 | 202 | 185 | 186 | 200 | **193** |

Things that limit these numbers:

- **The live network is part of the measurement** (the request to Reactome), and it varied from 0.25 s to 0.64 s between runs (I timed it with a separate request right before each launch). Subtracting those timings gives a rough app-only median of about 0.22 s for Go and 0.46 s for Electron, but that subtraction is crude (my timing request is not the app's request) and I would not quote it as a result.
- Run 0 is not a fair cold-start comparison: the Go copy had been re-signed just before (new signature, so macOS checked it again), while the Electron copy had been launched many times before.
- 6 warm samples each; the timing of one run varies by up to 0.3 s on either side.
- Memory is the physical footprint of the app plus its helper processes; the Go helpers (WebKit) are found by diffing the process list before and after launch, so another program starting a WebKit process in those seconds would distort it (the values are very stable, so this did not happen).
- The first (earlier) diagnostic launch showed 2.2 s, consistent with the cold run 0 here.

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

The data folder is the same one the Electron version used (`~/Library/Application Support/PathwayScope/pathwayscope-data-cache` and the same file format), so **an existing cache is reused** (checked by the unit tests and the headless suite; in the real window a fresh data folder was used).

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
- **Not run in the real window:** clicking menu items and their shortcuts, the native "Save as" and "Open" dialogs, window-position restore on the next launch (the program was stopped with a signal, not by closing the window), a gene lookup and an analysis against the live services, single-instance behaviour. Not run at all: Windows and Linux builds.

## Found along the way

0. **The blank-window bug was a stale build** (above). The app now verifies its own page script at startup.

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

1. **Check the rest in a real window**, in one more short session: menu items and shortcuts, the Save and Open dialogs, window-position restore on the next launch.
2. Then Phase 5: a page build without Node (vendored libraries, native ES modules), with the same headless suite as the proof. The 737 KB page script that both apps parse at start can only get smaller there.

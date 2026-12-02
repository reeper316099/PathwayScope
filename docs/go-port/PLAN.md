# Go port plan

Goal: replace Electron and Node in the **shipped app** with Go, keep every feature, and measure honestly how much smaller and faster the Go version is. The JavaScript version stays in the repo, working and releasable, until the final phase.

## Decisions (made by the project owner)

| Question | Decision |
| --- | --- |
| UI approach | **Wails v2**: Go backend plus the existing HTML/JS screens in the operating system's built-in web view. No Chromium bundled, no Node at runtime. |
| Repo layout | **Side by side** in `go/`. The Electron app is deleted only in the last phase. |
| Browser-level tests | Go tests for all logic, plus the existing **headless** Playwright UI tests as a dev-only tool (never shipped). |

Rules carried over: never invent data, verify APIs with real requests, no keys or backend, strict security (allowlist, validation, CSP, no Node-style leaks), a one-line comment on every function, honest "ran and passed / not run" reporting, and **tests never open a visible window** (headless only).

## What "ported" means here

| Today (JavaScript)                                    | After the port (Go)                                         |
| ----------------------------------------------------- | ----------------------------------------------------------- |
| `src/core/*.js` (2,300 lines): logic, API clients     | Go packages under `go/internal/...`, with Go tests          |
| `electron/*.js` (1,011 lines): fetch, cache, security | Go packages (validation, allowlist, rate limit, disk cache) |
| `electron/preload.cjs` (9 functions)                  | Wails bindings, same 9 capabilities, same validation        |
| Electron shell and menus                              | Wails window and native menu                                |
| `src/ui/*.js` (4,800 lines), CSS                      | **Unchanged**, embedded and shown in the web view          |
| Vite bundler (Node)                                   | Vendored libraries and native ES modules (no bundler)       |
| electron-builder                                      | `wails build` plus the existing ad-hoc signing step         |

Honest consequence: the screens remain HTML/JS because charts, the Cytoscape network graph and SVG pathway diagrams would otherwise have to be rebuilt by hand. What disappears is Electron (about 250 MB of Chromium), the Node runtime, and the need for Node to build the app.

## Phases

Each phase ends with: tests passing (run headless, in the background), a report in `docs/go-port/phase-N-report.md` comparing Go with JavaScript on size and speed, and a commit.

| Phase | Deliverable                                                                                                                       | Main comparison in the report                                  |
| ----- | --------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------- |
| 0     | This plan, JavaScript baseline measurements, Go and Wails toolchain check                                                         | The baseline numbers everything else is compared with          |
| 1     | Go module and the **pure logic**: stats, gene-list parsing, hierarchy, export/sessions, library model, network, summary, links, describe (SVG sanitizing stays in the frontend: DOMPurify works on the page's DOM) | Test run time; microbenchmarks of the same operations (JS vs Go); lines of code |
| 2     | **Main-process services**: request validation, allowlists, per-host rate limiter, disk cache with owners and pins, https fetcher   | Test time; fetch and cache throughput; memory                  |
| 3     | **API clients**: Reactome content and analysis, UniProt, NCBI, with the same TTLs and errors; replay tests from recorded fixtures    | Test time; parse speed on real fixtures                        |
| 4     | **Wails shell**: window, menu, the nine bindings, window state, embedded UI; app runs end to end                                   | Binary size; startup; idle memory (measured headless where possible) |
| 5     | **No-Node frontend**: vendored Chart.js, Cytoscape and DOMPurify, native ES modules, CSP kept; headless Playwright parity suite    | Build time and build-tool footprint; installed size            |
| 6     | **Packaging, CI and release** for macOS, Windows and Linux; checksums; updated docs                                                 | Installer sizes against the v0.2.0 installers                  |
| 7     | **Cutover**: remove Electron, Node runtime code and unused dependencies; final comparison report                                    | Final side-by-side table                                       |

## How speed and size are measured

- **Same machine** (Apple M2, 16 GB, macOS 27.0.1, arm64), same data, same method for both versions.
- **Installer size**: the real released files (v0.2.0 for JavaScript, the built artifact for Go).
- **Installed size**: `du` of the `.app` bundle.
- **Startup**: time from process spawn until the Home page content is rendered and visible.
- **Memory**: physical footprint (`footprint` tool) summed over all processes of the app, plus resident size for reference. The web view's helper processes are included for the Go app so the comparison is fair.
- **Logic speed**: the same inputs through the JavaScript functions (Node) and the Go functions (`testing.B` benchmarks), run several times, median reported.
- **Dev loop**: dependency install time, build time, unit-test time.
- Nothing is estimated from marketing numbers; anything not measured is labeled **not measured**.
- Measurements that would need a visible window are done once, only with the owner's permission. Everything else is headless.

## Risks

- **Web view differences.** macOS uses WebKit, not Chromium. CSS, `<dialog>`, drag and drop, and SVG behavior can differ. The headless Playwright suite also runs on WebKit to catch this early.
- **Windows and Linux** need a system web view (WebView2 / WebKitGTK). WebView2 is preinstalled on current Windows; Linux needs WebKitGTK installed. This will be documented in the README.
- **Reactome rate limiting** (HTTP 429) affects live tests. Tests use recorded fixtures; live checks are rare and spaced out.
- **Feature parity** is proven by the existing test suites being pointed at the Go app, not by assumption.

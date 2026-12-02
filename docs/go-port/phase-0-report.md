# Phase 0 report: plan and JavaScript baseline

Date: 2026-12-01. Machine: Apple M2, 16 GB, macOS 27.0.1 (arm64). Go 1.27.4, Wails v2.17.1, Node 22.15.1.

No Go code exists yet, so there is **nothing to compare** in this phase. This report records the JavaScript (Electron) numbers that every later phase is measured against.

## Baseline: JavaScript / Electron version 0.2.0

Measured on the released v0.2.0 macOS arm64 build, downloaded from the GitHub release.

### Size

| What                                  | Size                            |
| ------------------------------------- | ------------------------------- |
| macOS arm64 installer (`.dmg`)        | 122.9 MB (117.2 MiB)            |
| macOS x64 installer                   | 129.7 MB                        |
| Windows installer / portable          | 121.5 MB / 110.6 MB             |
| Linux AppImage / `.deb`               | 126.2 MB / 102.0 MB             |
| Installed app (`PathwayScope.app`)    | 259.5 MB                        |
| ...of which the Electron framework    | 250 MB (96%)                    |
| Our own app code and assets (`dist`)  | 0.73 MB                         |

The app's own code is about 0.3% of what ships. Almost everything is Chromium and Node.

### Speed and memory (7 launches, the first is cold)

Ready means the Home page content is rendered and visible, checked over the Chrome DevTools protocol.

| Metric                                        | Result                           |
| --------------------------------------------- | -------------------------------- |
| Startup, first (cold) launch                  | 0.371 s                          |
| Startup, warm, median of 6 (range)            | 0.384 s (0.366 to 0.421 s)       |
| Processes                                     | 4                                |
| Memory, physical footprint, median            | 193 MB                           |
| Memory, resident set (over-counts shared RAM) | 457 MB                           |

Raw data: [`bench/js-baseline-startup.json`](bench/js-baseline-startup.json). Method script: [`bench/js-startup-bench.mjs`](bench/js-startup-bench.mjs).

### Developer loop

| Step                                        | Result                              |
| ------------------------------------------- | ----------------------------------- |
| `npm ci --ignore-scripts`                   | 19.9 s, `node_modules` = 205 MB     |
| `vite build --mode electron`                | 1.7 s                               |
| Unit tests (Vitest, 282 tests)              | 7.9 s                               |

`--ignore-scripts` skips downloading the Electron binary, so a real install is slower and larger than shown here.

### Code size

| Part                                 | Files | Lines |
| ------------------------------------ | ----- | ----- |
| `src/core` (logic, API clients)      | 16    | 2,300 |
| `src/ui` (screens, widgets)          | 24    | 4,797 |
| `electron` (main process)            | 9     | 1,011 |
| Unit tests                           | 18    | 3,036 |
| End-to-end tests                     | 14    | 2,091 |

## What was verified in this phase

- **Ran and passed:** the baseline measurements above (startup 7 launches, build and unit tests in a clean copy of the repo).
- **Ran and passed:** Go 1.27.4 and Wails 2.17.1 are installed; `wails doctor` reports Xcode command line tools, Node and npm as installed.
- **Not measured yet:** anything about the Go version. Go-side numbers start in Phase 1.

## Mistake and fix

The first startup benchmark launched the real app window, which the owner could see opening and closing. I stopped it immediately and recorded the rule: tests and benchmarks must be headless. The numbers above were already collected; no further window launches were made. The Go version's startup will be measured headless where possible, or once with explicit permission.

## Method caveats

- "Ready" is measured by polling every few milliseconds, so it has about 5 ms of resolution.
- The JavaScript app was launched with a fresh, empty data folder each time, so the numbers describe a first-run experience with no cached data.
- Footprint counts all four Electron processes. For the Go app, the system web view's helper processes will be counted too.

## Next

Phase 1: create the Go module and port the pure logic with tests. Waiting for the owner's go-ahead is not required by the plan; each phase will be committed and pushed with its report.

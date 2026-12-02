# PathwayScope desktop app (Go + Wails)

This folder is the PathwayScope desktop app. It replaced the Electron version in the Phase 7 cutover; the page code it shows is in `../src`. See [`docs/go-port/PLAN.md`](../docs/go-port/PLAN.md) for the plan and one report per phase in [`docs/go-port/`](../docs/go-port/).

## Status

| Phase | What | State |
| --- | --- | --- |
| 1 | Pure logic: stats, gene-list parsing, hierarchy, export and sessions, library model, network, summary, links, describe | done |
| 2 | Services: request validation, allowlists, rate limiter, disk cache (owners, pins), HTTPS fetcher | done |
| 3 | API clients: Reactome content and analysis, UniProt, NCBI (`api`, `reactome`, `geneinfo`, `jsonq`) | done |
| 4 | Wails shell: window, native menu, the eight bridge functions plus menu events, window state, embedded page; headless end-to-end tests | done: runs in a real window and fetched live data; menu clicks, dialogs, window-position restore and a startup benchmark are not checked yet (see the phase 4 report) |
| 5 | The page without Node: vendored libraries, native ES modules, a Go prepare step | done |
| 6 | Packaging: universal macOS dmg, Windows installer and portable zip, Linux tar.gz and deb; GitHub Actions release workflow; one-time library import | done: builds on all three systems in CI, unsigned; only the Linux program was smoke-run by a machine, nobody has opened the Windows or Mac builds (see the phase 6 report) |
| 7 | Cutover: Electron and Node runtime code removed, final comparison | done (see the phase 7 report) |

## Layout

```
go/
  internal/
    jscompat/   JavaScript number formatting, whitespace and locale sorting, so output is identical
    model/      shared data types (enrichment rows, sessions)
    stats/ summary/ links/ describe/ genelist/ network/ export/ hierarchy/ library/   (phase 1)
    allowlist/ validate/ diskcache/ fetch/                                         (phase 2)
    api/ reactome/ geneinfo/ jsonq/                                                (phase 3)
    desktop/ windowstate/ fixturetls/                                              (phase 4: the app's backend)
    testutil/   loads the recorded JavaScript outputs
    bench/      benchmarks that match tools/bench-js.mjs
  tools/prepare     builds the page without Node (copy, minify, policy, bridge); tools/measure-page-load.mjs compares page builds
  main.go menu.go   the Wails shell (window, native menu, dialogs); frontend/bridge.js gives the page window.api
  cmd/e2eserver/    TEST-ONLY: the real page + real Go backend over HTTP with recorded API responses, for headless tests
  cmd/p1check/  tiny command-line demo of the gene-list parser
  testdata/vectors/   outputs recorded from the ORIGINAL JavaScript code
  tools/        gen-vectors.mjs, gen-vectors-p2.mjs and gen-vectors-p3.mjs (record the vectors), bench-*.mjs
```

## How correctness is proven

The Go tests do not just check what the Go code does. `tools/gen-vectors.mjs` runs the original JavaScript modules in `src/core` on thousands of inputs (hand-made edge cases plus seeded random ones) and records the exact outputs in `testdata/vectors`. Every Go package must reproduce those outputs: same strings, same numbers, same error messages, same order. The library model is replayed through a 70-step script and the whole library state is compared after every step.

## Build the desktop app (macOS shown; needs Go and Wails v2; no Node)

```bash
cd go && go run ./tools/prepare
```

```bash
cd go && wails build -platform darwin/arm64 -skipbindings -ldflags "-X main.version=0.2.0"
```

Always run the first command before building: the app refuses to start if the page script embedded in it is out of date. The app is written to `go/build/bin/PathwayScope.app`. If the project sits in an iCloud-synced folder the built-in signing step can fail (extended attributes); copy the bundle out with `ditto --noextattr --norsrc` and run `codesign --force --deep -s -` on the copy.

## Run the headless end-to-end tests (no window opens)

```bash
cd go && go build -o build/e2eserver ./cmd/e2eserver
```

```bash
PW_SKIP_WEBSERVER=1 npx playwright test --project=go --project=go-webkit
```

## Commands

```bash
cd go && go test ./...
```

```bash
node go/tools/gen-vectors.mjs && node go/tools/gen-vectors-p2.mjs && node go/tools/gen-vectors-p3.mjs
```

The second command re-records the vectors (needs Node, and only matters while the JavaScript version still exists).

## Rules

Go 1.27, standard library only apart from `golang.org/x/text` (locale-aware sorting like JavaScript's `localeCompare`). Every function has a one-line comment. Tests never open a window.

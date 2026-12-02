# Phase 1 report: pure logic ported to Go

Date: 2026-12-01. Machine: Apple M2, 16 GB, macOS 27.0.1. Go 1.27.4, Node 22.15.1.

## Short answer

**The Go logic is correct (identical to the JavaScript on thousands of recorded cases), but it is not faster than JavaScript at the logic itself.** On most operations Node is the same speed or 1.5 to 5 times faster, and every operation takes milliseconds either way, so nobody will notice. Go wins on one real thing in this phase: a slow algorithm that the JavaScript app has today (a lookup that scans every item for every cached file) became 600 to 3,000 times faster in Go. The big size and speed wins are expected in Phase 4, when Electron (about 250 MB of Chromium) goes away. Phase 1 alone does not show them, and I would rather say so than hide it.

## What was ported

| Go package | JavaScript source | What it does |
| --- | --- | --- |
| `stats` | `stats.js` | significance buckets, p-value and ratio formatting, canonical row order |
| `genelist` | `geneList.js` | pasted gene list parsing (Excel columns, headers, quotes, duplicates, identifier types) |
| `summary` | `summary.js` | the "what this means" sentences |
| `links` | `links.js` | outbound link builders |
| `describe` | `describe.js` | request labels and kinds for stored data |
| `network` | `network.js` | gene-pathway graph and text table |
| `export` | `export.js` | CSV with formula protection, session save and strict load |
| `hierarchy` | `hierarchy.js` | pathway graph, ancestors, search, tree rows |
| `library` | `library.js` | Home library: items, folders, pins, storage accounting, sync |
| `jscompat` (new) | n/a | JavaScript number formatting, whitespace, locale sorting, so text output is identical |

Not ported on purpose: `diagramSanitize.js` (DOMPurify works on the page's DOM, so it stays in the frontend; this changes the plan, which listed it for Phase 1), `cache.js`, `http.js` and `sessionStore.js` (browser-side, handled when the frontend is wired up), and the API clients (Phase 3).

## How correctness was checked

The Go tests do not test the Go code against what I think is right. `go/tools/gen-vectors.mjs` runs the **original JavaScript** on ~1,800 recorded cases (hand-made edge cases plus seeded random ones: 682 pasted gene lists, 646 p-value/ratio cases, a 70-step library script, 49 session files, and so on) and the Go output must match exactly: same text, same numbers, same error messages, same order.

- **Ran and passed:** all Go tests (`go test ./...`), `go vet`, `gofmt`. Statement coverage: stats, summary, links, network 100%; hierarchy 99.4%; describe 98.5%; genelist 96.6%; export 94.2%; library 93.8%; jscompat 81.9%.
- **Mutation check:** I deliberately broke the Go code in 8 places to see whether the tests notice. Five were caught at once. One was a harmless change (two number formats that print the same digits). Two were real gaps: no test had a "word match" name sorting ahead of a "prefix match" name, and none exercised the table-detection threshold (80% numeric cells). I added vectors for both, and all real mutations are now caught.
- **Exact JavaScript number rounding:** JavaScript's `toFixed`/`toPrecision` round exact ties up, Go rounds them to even (0.125 becomes "0.13" in JS, "0.12" in Go's default). The Go code uses a fast path and falls back to exact big-number arithmetic whenever a tie is possible.
- **Not run:** the new `go` job in CI has not run yet (it runs on the next push); nothing was tested on Windows or Linux; `go test` was run on macOS arm64 only.

### Known differences from JavaScript (deliberate or unavoidable)

1. Session file dates: JavaScript accepts anything `Date.parse` understands; Go accepts ISO 8601 / RFC 3339 forms (what the app itself writes).
2. `describe`: a URL with invalid `%` escapes makes the JavaScript throw an error; Go returns the generic "Cached response" label instead.
3. Chart weights use `log10`; Go and JavaScript can differ in the last digit, so the tests allow a relative difference of 1e-12 there (these numbers are never shown as text).
4. Non-ASCII case mapping (for example the German "ß" upper-cased) follows Go's rules in pathway-name search; identifiers are ASCII-only so gene-list parsing is unaffected.
5. Session counts above 2^53 are rejected by Go; JavaScript accepts them.
6. Go writes the characters U+2028/U+2029 inside JSON as escapes; JavaScript writes them raw. Both load fine. Known, not separately tested.

## Bug found in the existing JavaScript app

`findItemByOwner` scans every library item whenever a cached file's owner is not an exact item id (gene aliases such as HER2). `computeUsage` and `storageBreakdown` call it for every cached file, so the cost grows with items x files. With 2,000 items and 30,000 cached files the JavaScript takes **2.8 seconds**. A user with a large library would see Home freeze. The Go port builds an alias index once per call (same first-match rule, proven by the 70-step replay): **4.5 ms and 0.9 ms**. The same fix would work in the JavaScript; I have not changed the JavaScript. Say the word and I will fix it there too.

## Speed: same operations, same inputs, JavaScript vs Go

Median of 5 Go runs (`go test -bench`) against the median of 10 to 100 timed JavaScript runs after 10 warm-ups. Lower is better. "Run 1" is the faithful port, "run 2" adds the alias index, "run 3" adds number-formatting and regex fast paths.

| Operation | JavaScript (Node v22.15.1) | Go run 1 | Go run 2 | Go run 3 | Speed-up (Go run 3 vs JS) | Go memory per op (run 3) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| parseGeneList 5000 (5,000 identifiers, newline separated) | 2.11 ms | 4.72 ms | 4.85 ms | 4.13 ms | 0.5x | 2.6 MB, 15023 allocs |
| parseGeneList messy 20000 (20,000 quoted tokens) | 8.16 ms | 18.2 ms | 18.5 ms | 15.8 ms | 0.5x | 7.2 MB, 26959 allocs |
| buildHierarchy (2757 nested nodes) | 0.425 ms | 0.624 ms | 0.655 ms | 0.625 ms | 0.7x | 1.5 MB, 10840 allocs |
| searchByName (two words over all pathways) | 0.160 ms | 0.329 ms | 0.329 ms | 0.327 ms | 0.5x | 0.1 MB, 1443 allocs |
| flattenVisible (all open) (every node expanded) | 0.645 ms | 0.559 ms | 0.564 ms | 0.556 ms | 1.2x | 0.8 MB, 4080 allocs |
| buildNetwork top 50 (500 rows, 50 shown) | 0.774 ms | 1.73 ms | 1.71 ms | 1.71 ms | 0.5x | 1.0 MB, 11858 allocs |
| enrichmentToCsv 5000 (5,000 rows) | 4.23 ms | 13.4 ms | 13.5 ms | 4.39 ms | 1.0x | 4.2 MB, 98719 allocs |
| formatPValue x100000 (100,000 values) | 9.02 ms | 138 ms | 136 ms | 20.0 ms | 0.5x | 6.7 MB, 599174 allocs |
| computeUsage (2,000 items, 30,000 cache entries) | 2769 ms | 374 ms | 4.44 ms | 4.45 ms | 621.8x | 5.9 MB, 27435 allocs |
| storageBreakdown (same data) | 2949 ms | 380 ms | 0.945 ms | 0.945 ms | 3120.1x | 0.0 MB, 213 allocs |
| parseSession 20000 rows (6.0 MB file) | 10.4 ms | 64.9 ms | 63.2 ms | 62.9 ms | 0.2x | 41.2 MB, 800985 allocs |
| serializeSession 20000 (20,000 rows) | 11.0 ms | 16.2 ms | 15.6 ms | 15.7 ms | 0.7x | 25.9 MB, 18 allocs |

What the table says, plainly:

- **Go is slower than Node on parse-heavy work** (gene lists 2x, session JSON 6x). V8's compiled regexes and its built-in `JSON.parse` are very good; Go's regex engine and `encoding/json` are slower and allocate more.
- **Go matches Node** on CSV export and tree flattening, and is within 2x on the rest.
- **The algorithmic fix dominates** the two storage operations.
- **Everything is small in absolute terms.** The slowest Go case (a 6 MB session file) takes 63 ms; typical user actions take well under 5 ms.
- A speed-up attempt that did not work: precomputed sorting keys for locale-aware sorting made searches slower (0.33 to 0.53 ms), so I reverted it.
- The raw output of every run is in [`bench/`](bench/).

## Size and start-up

| | JavaScript | Go |
| --- | --- | --- |
| What you must ship to run this logic | your code plus a Node runtime of 222 MB (or Electron, 250 MB) | one self-contained program, **4.4 MB** (`p1check`, includes the gene-list parser, stats and the locale tables) |
| Time to start, parse a 5,000-gene list and exit | 35.5 ms (Node, 50 runs) | **12.6 ms** (200 runs) |
| Source lines of the ported modules (no tests) | 1,232 | 2,485 (about 2x: explicit types, error returns, and no helpers like Map/Set) |
| Test time, same modules | 1.30 s, 167 tests (Vitest, wall clock) | 1.24 s (`go test -count=1`, including compile; thousands of recorded cases) |

The 4.4 MB and 12.6 ms are for a command-line program, not the desktop app. They show what the logic costs on its own, not what the final app will weigh. The real app comparison starts in Phase 4.

## Mistakes and fixes in this phase

- My test generator stored results by reference, so later steps changed earlier results; fixed by deep-copying.
- A test replaced the random-id generator and leaked into the next test; fixed with a cleanup.
- A first Go test expected `0.1 + 0.2` to equal 0.30000000000000004; Go folds constants exactly at compile time. The test now uses variables.
- Go rejects control characters in URLs where JavaScript's URL parser strips or encodes them; `describe` now applies the same clean-up.
- The first benchmark run was 0.1x to 0.5x for most operations; the optimization pass above fixed the number-formatting hot spot (7x faster) and left the rest as measured.
- While measuring the JavaScript baseline for Phase 0 I launched the real app window several times, which you saw. Phase 1 used no windows at all (Go tests and benchmarks only).

## Also changed

- `.github/workflows/ci.yml`: new `go` job (gofmt, vet, tests; `actions/setup-go` v7.1.0, looked up on the GitHub API).
- `.prettierignore` and `eslint.config.js`: `go/` is skipped by the JavaScript tooling.
- Removed the GitHub Pages workflow (separate commit, earlier this session).

## Next

Phase 2: the main-process services in Go: request validation, host allowlist, per-host rate limiter, disk cache with owners and pins, and the https fetcher, tested with a local test server (no live network).

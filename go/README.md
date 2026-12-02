# PathwayScope in Go (work in progress)

This folder is the Go port of PathwayScope. The JavaScript/Electron app in the repository root keeps working until the port is finished. See [`docs/go-port/PLAN.md`](../docs/go-port/PLAN.md) for the plan and one report per phase in [`docs/go-port/`](../docs/go-port/).

## Status

| Phase | What | State |
| --- | --- | --- |
| 1 | Pure logic: stats, gene-list parsing, hierarchy, export and sessions, library model, network, summary, links, describe | done |
| 2 | Services: request validation, allowlists, rate limiter, disk cache (owners, pins), HTTPS fetcher | done |
| 3 | API clients: Reactome content and analysis, UniProt, NCBI (`api`, `reactome`, `geneinfo`, `jsonq`) | done |
| 4 to 7 | Wails shell, no-Node frontend, packaging, cutover | not started |

## Layout

```
go/
  internal/
    jscompat/   JavaScript number formatting, whitespace and locale sorting, so output is identical
    model/      shared data types (enrichment rows, sessions)
    stats/ summary/ links/ describe/ genelist/ network/ export/ hierarchy/ library/   (phase 1)
    allowlist/ validate/ diskcache/ fetch/                                         (phase 2)
    api/ reactome/ geneinfo/ jsonq/                                                (phase 3)
    testutil/   loads the recorded JavaScript outputs
    bench/      benchmarks that match tools/bench-js.mjs
  cmd/p1check/  tiny command-line demo of the gene-list parser
  testdata/vectors/   outputs recorded from the ORIGINAL JavaScript code
  tools/        gen-vectors.mjs, gen-vectors-p2.mjs and gen-vectors-p3.mjs (record the vectors), bench-*.mjs
```

## How correctness is proven

The Go tests do not just check what the Go code does. `tools/gen-vectors.mjs` runs the original JavaScript modules in `src/core` on thousands of inputs (hand-made edge cases plus seeded random ones) and records the exact outputs in `testdata/vectors`. Every Go package must reproduce those outputs: same strings, same numbers, same error messages, same order. The library model is replayed through a 70-step script and the whole library state is compared after every step.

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

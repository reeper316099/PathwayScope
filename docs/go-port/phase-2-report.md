# Phase 2 report: security, cache and fetch services in Go

Date: 2026-12-01. Machine: Apple M2, 16 GB, macOS 27.0.1. Go 1.27.4, Node 22.15.1.

## Short answer

**The main-process services are ported and behave like the JavaScript ones, and here Go is somewhat faster:** about 1.2x to 2.5x on disk and network work, equal on cache hits. Request validation, the host allowlist, the per-host rate limiter, the disk cache (same file format as before, so an existing cache keeps working) and the HTTPS fetcher with its retries, redirect checks and size cap are all in `go/`. One surprising macOS problem showed up (reading files right after Go wrote them was slow); it is described below and not hidden.

## What was ported

| Go package | JavaScript source | What it does |
| --- | --- | --- |
| `allowlist` | `electron/allowlist.js` | allowed hosts, link-out hosts, per-host gaps, size and time limits |
| `validate` | `electron/validate.js` | checks every request from the web page: URL, method, headers, body, TTL, timeout, label, owners, save requests, cache keys |
| `diskcache` | `electron/diskCache.js` | one JSON file per request plus a description file, owners, pins, "remove this item's data", list, clear |
| `fetch` | `electron/remoteFetch.js` | rate limiter, timeouts, 25 MB cap, manual redirects with an allowlist check on every hop, one retry for GET only, fresh cache -> network -> stale copy |

Not in this phase (they depend on the app shell): `ipc.js`, `main.js`, `menu.js`, `preload.cjs`, `windowState.js` (Phase 4).

## How correctness was checked

- **Validation (ran and passed):** the original `validate.js` was run on ~250 recorded inputs (95 URLs, 97 option combinations, 23 save requests, cache keys and owner ids) and Go must give the same result, the same error code and the same error message. This includes how JavaScript's URL parser normalises addresses (host case, `:443`, dot-segments, percent-encoding), because the cache key is built from the normalised address.
- **Cache keys (ran and passed):** 7 keys, including a 100 KB body and emoji, are byte-identical to the JavaScript SHA-256 keys. A cache written by the old app is therefore found by the new one.
- **Disk cache (ran and passed):** a 72-step script (write, merge owners, pin, unpin, remove owner, delete, clear, corrupt files, a missing description file, a stray temporary file, re-opening, a missing folder) ran on the original JavaScript and on Go; every result and **every file on disk after every step** are compared.
- **Fetcher (ran and passed):** 14 tests against a local HTTPS server with a throw-away certificate (no real network at all): caching and TTL, a pinned entry served 400 days later without a request, stale copy when offline, HTTP errors, retry rules (429 waits 2.5 s, 5xx waits 0.8 s, dropped connection retried once, POST never retried), POST body and headers, redirects (relative, to another allowed host, to a blocked host that must never be contacted, to plain http, a redirect loop), response size cap, timeout, JSON and text bodies, owners merged on a cache hit, no caching when the TTL is 0, 60 requests at once, and the rate limiter with a fake clock.
- **Race detector:** the whole suite also passes with `go test -race`, and CI now runs it that way.
- **Statement coverage:** validate 96.9%, diskcache 89.5%, fetch 80.9%.
- **Mutation check:** I broke the Go code on purpose in 13 places (cache age maths, allowlist check on redirects, retry rules, pin check, POST prefix, header length limit, owner limit, port limit, rate-limit slots, shared-entry deletion, redirect status range...). 10 were caught at once. Three were not, which showed real test gaps: a `300` redirect, a shared entry that has an owner, and the port-number boundary. I added tests for each, and all 13 are now caught.
- **Not run:** nothing was sent to the real Reactome, UniProt or NCBI (Phase 3 uses recorded responses; a few live checks come later and will be spaced out); Windows and Linux; a signed macOS build.

### Known differences from JavaScript (deliberate or unavoidable)

1. **Header order:** when several headers are invalid, JavaScript reports the first in the order given; Go reports the first alphabetically (maps have no order).
2. **User-Agent:** Go sends `PathwayScope-Go (+repository link)`; the JavaScript sent Node's default. This identifies the app politely to the services.
3. **File permissions:** cache files are created readable only by the user (0600, folder 0700). The JavaScript used the system default.
4. **`pins.state`** is written atomically (temp file then rename); the JavaScript wrote it in place.
5. **Big numbers:** the JavaScript parsed responses and wrote them back, so integers above 2^53 lost precision. Go stores the response JSON as received.
6. **Stricter URLs:** unusual spellings that JavaScript accepts (some backslash forms, IPv6 and internationalised host names) are either rejected or reported as typed in error messages. Nothing that reaches the network is looser than before; only the allowlisted names pass.
7. **Proxy:** Go's default transport honours `HTTP_PROXY`/`HTTPS_PROXY` environment variables; Node's `fetch` did not.
8. **Equal timestamps:** entries with the same time are listed by key; the JavaScript listed them in the folder's own order.

## Speed: same work, JavaScript vs Go

Median of 5 Go runs (`go test -bench`) against the median of 5 JavaScript runs after a warm-up. The "network" rows use a local HTTPS server in the same process for both languages (300 requests, 5 KB JSON each, keep-alive connections, rate limiter set to no delay so the pipeline itself is measured). Lower is better.

| Operation | JavaScript | Go | Go vs JS | Go memory per op |
| --- | ---: | ---: | ---: | ---: |
| validateFetchRequest x120 (120 cases x 100 rounds = 12,000 calls) | 25.2 ms | 17.3 ms | 1.5x | 73.8 MB, 243247 allocs |
| cacheKey x10000 (5 KB body) (10,000 SHA-256 keys) | 30.2 ms | 25.7 ms | 1.2x | 58.6 MB, 79900 allocs |
| disk write x2000 (2,000 entries, 5 KB each, with description files) | 1597.1 ms | 822.2 ms | 1.9x | 39.1 MB, 92207 allocs |
| disk read x2000 (2,000 reads) | 270.6 ms | 216.8 ms | 1.2x | 23.2 MB, 22043 allocs |
| disk list (2000 entries) (reads 2,000 small description files) | 270.4 ms | 206.7 ms | 1.3x | 4.4 MB, 35988 allocs |
| disk removeOwner (40 entries) (scan 2,000 description files, delete 40) | 300.1 ms | 216.2 ms | 1.4x | 3.7 MB, 36237 allocs |
| fetch network x300 (sequential) (300 requests, 5 KB JSON, no caching) | 46.9 ms | 19.3 ms | 2.4x | 11.6 MB, 39007 allocs |
| fetch network x300 (20 at once) (300 requests in batches of 20) | 30.1 ms | 12.2 ms | 2.5x | 12.2 MB, 40342 allocs |
| fetch cache hits x300 (300 fresh cache hits) | 124.9 ms | 125.5 ms | 1.0x | 6.8 MB, 21535 allocs |

- **Faster in Go:** disk writes (1.9x), the network pipeline (2.4x to 2.5x), small gains on validation and listing.
- **Equal:** a cache hit is dominated by reading files (the entry, its description and the pin list), so the languages tie.
- **Memory:** the Go numbers are bytes allocated per operation, not peak memory (not measured for JavaScript, so there is no comparison).
- **One fix to a Go default:** Go keeps only 2 idle connections per host, which made the "20 at once" case slower than Node (67 ms) because every burst reconnected. The client now keeps 32 (12 ms). In the real app the rate limiter spaces requests 100 to 350 ms apart, so this matters little in practice.
- Raw output: [`bench/`](bench/).

### A macOS problem found while measuring

Reading 2,000 cache files **right after Go had written them** took 3.7 seconds the first time (1.8 ms per file) and 0.2 s afterwards. The same test with Node was fast the first time (0.27 s). A small experiment narrowed it down: Go writes a temporary file and renames it (so a crash can never leave a half-written file). Files made that way were slow to read the first time (0.58 s for 2,000; 2.8 s if the test waited 3 seconds first), but files written directly to their final name were fast (0.19 s). I did not find the exact cause. My guess is macOS security scanning of files that an unsigned program renamed; Node is a signed program and does not seem to suffer. I could not test a signed Go program.

This is not a user-visible problem for normal use (one cached response read is about 1 to 3 ms), and the table above uses a warm second pass so it compares like with like. It matters for two things later: the packaged app will be signed differently, so I will measure again in Phase 6, and if it still shows up I can write cache bodies directly instead of renaming (a cache read already treats a broken file as a miss, so that would be safe).

## Size

| | JavaScript | Go |
| --- | --- | --- |
| Source lines of the ported services (no tests) | 551 | 1,277 (explicit error handling and types; the URL normaliser is about 150 of these because Go has no WHATWG URL class) |

No new size comparison yet: the shippable binary comes in Phase 4.

## Mistakes and fixes in this phase

- Go's HTML-escaping and U+2028 handling changed stored text and its size, so the entry file is now assembled by hand to store the data exactly as received.
- JSON strings from text responses are written without HTML escaping, like JavaScript.
- My first test rig counted the rate limiter's sleeps as retries; the test now gives the limiter its own clock.
- Mutation testing found three weak spots (listed above); fixed.
- The benchmark first made the Go disk read look 14x slower than JavaScript because it measured the macOS first-read effect while JavaScript's warm-up hid it. I caught this, measured Node's first pass, and now report both.
- No window was opened in this phase.

## Also changed

- `.github/workflows/ci.yml`: the `go` job now runs `go test -race`.
- `go/README.md`: status table.

## Next

Phase 3: the API clients in Go (Reactome content and analysis, UniProt, NCBI) on top of this fetcher, with the same cache lifetimes and error handling, tested against recorded responses.

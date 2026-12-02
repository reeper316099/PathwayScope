# Phase 6 report: packaging and release

Phase 6 turns the Go program into things people can install, builds them on all three systems in GitHub Actions, and lets the Go app pick up the library the Electron app already stored.

## What was built

- **Packaging scripts:** `go/scripts/package-macos.sh` (universal dmg, ad-hoc signed) and `go/scripts/package-linux.sh` (tar.gz and deb). Windows uses NSIS (installer) plus a portable zip.
- **Release workflow:** `.github/workflows/release-go.yml` builds, packages, smoke-tests and uploads on macOS, Windows and Linux. It only publishes a (pre)release for tags named `go-v*`. Without that tag it just uploads workflow artifacts.
- **App identity:** bundle id `io.github.reeper316099.pathwayscope`, icons, Windows resources, a Linux `.desktop` file, single-instance lock.
- **One-time library import:** if the library is empty but the cache holds data from the Electron app, the page adopts it once (`adoptStoredData` in `src/core/library.js`, 3 new unit tests; an end-to-end test covers it).
- **Windows fix found by CI:** Windows refuses to rename or open files another goroutine still holds, so the disk cache now retries briefly on Windows only.

## Size: Go vs Electron (real release files)

Go numbers are from CI run 46807001632 (dev version 0.0.0-dev). Electron numbers are the v0.2.0 release assets.

| Installer | Electron v0.2.0 | Go | Smaller by |
| --- | ---: | ---: | ---: |
| macOS | 122.9 MB (arm64) / 129.7 MB (x64), two files | 12.4 MB (one universal file) | about 10x |
| Windows installer | 121.5 MB | 7.5 MB | about 16x |
| Windows portable | 110.6 MB | 5.7 MB (zip) | about 19x |
| Linux deb | 102.0 MB | 4.8 MB | about 21x |
| Linux other | 126.2 MB AppImage | 5.6 MB tar.gz | about 22x |

The Windows portable zip holds a single 14.5 MB `PathwayScope.exe` plus a README. The Go builds do not bundle a browser, they use the one the system already has.

## Speed

Phase 6 changes packaging, not the code that runs, so there is no new speed number. The startup comparison from phase 4 stands. The benchmark table (phase 1 to 3 operations) was also re-read: Go is far faster on disk-cache work (computeUsage about 620x, storageBreakdown about 3100x), but slower than Node on several pure string and JSON operations (for example parseSession 0.2x, formatPValue 0.1x to 0.5x). I am not claiming Go is faster across the board.

## What was verified

- All three CI jobs passed on a manual dispatch (build, package, smoke, upload). `publish` was skipped as designed.
- **Linux:** the program ran under a virtual display and the page reached the Go backend and cached its first request (yes).
- **Windows:** the same smoke test passed in CI (yes, after about 8 s). That is a machine check, not a person using it.
- SHA-256 sums were computed for all five files.

## What is NOT verified or not done

- **Unsigned everywhere.** macOS is ad-hoc signed, not notarized, so Gatekeeper will warn. Windows SmartScreen will warn too.
- **Nobody opened the Windows or Mac builds in a real window.** Menu items, Save/Open dialogs, window-position restore and startup with the Phase 5 page were not checked on any system.
- **Dependencies:** Windows needs WebView2 (the NSIS installer handles a missing runtime, which I did not test on a clean machine). Linux needs WebKitGTK 4.1.
- **Library import limits:** it adopts cached data only when the library is empty, once. It does not merge into a non-empty library.
- **Publish path never exercised:** no `go-v*` tag has been pushed and nothing was released.
- **Auto-update:** the Electron app has update metadata; the Go app has none.

## Next

Phase 7 (cutover: remove Electron and Node runtime code, final side-by-side report) has not started. A short session with real windows on macOS (and ideally Windows) is the best way to close the unchecked items first, and needs your OK.

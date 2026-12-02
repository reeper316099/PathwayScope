# Real-window check on macOS (arm64, local build)

One real-window session, run by the assistant with the owner's OK on 2026-12-01. The app was built locally (`wails build`, ad-hoc signed copy), run with a throw-away home folder so it did not touch your real data, and quit with SIGTERM after each launch. No screenshot was kept (it showed the desktop).

## Checked

| Item | Result |
| --- | --- |
| Window opens and the page renders styled | yes (Home page, dark theme, sidebar, storage bar, library) |
| Native menu bar | yes: PathwayScope, File, Edit, Go, View, Window, Help are in the macOS menu bar |
| Page reaches the Go backend | yes: the cache folder and a first cached response appeared in the data folder |
| Window position and width restored | yes: x 210 and width 1100 came back exactly |
| Quit | clean on SIGTERM, no leftover process |

## Bug found and fixed

The saved window height grew by 32 px (the title bar) at **every** start: Wails takes the requested height as the content area but `WindowGetSize` reports the whole frame, and the frame was saved. Fix in `go/main.go`: measure the difference once at startup and subtract it when saving. Re-checked with two launches in a row: the saved height stayed at 760 both times. This bug would have shipped in every earlier Go build.

## NOT checked

- **Menu items, keyboard shortcuts and the Save/Open dialogs.** The assistant cannot click native menus or dialogs (macOS Accessibility is not granted to it), so these still need a person: see the manual checklist in the README.
- Maximised-state restore, window minimum size, a second launch while the app is open (single-instance), and anything on Windows or Linux.
- The final released dmg itself (this was a local arm64 build of the same code).

# PathwayScope

An interactive pathway explorer built on the [Reactome](https://reactome.org) knowledgebase. Look up a human gene to see every pathway it takes part in, paste a gene list to find which pathways are statistically enriched (with FDR-corrected p-values, charts and a gene-to-pathway network), and browse the full pathway hierarchy with diagrams. It ships three ways from one codebase: a desktop app (Windows, macOS, Linux), a website build you can host yourself (`npm run build:web`) and source you run with `npm`.

> **Educational and research-exploration use only. Not medical advice.** Pathway enrichment is hypothesis-generating, not proof.

- **Download:** [GitHub Releases](https://github.com/reeper316099/PathwayScope/releases) (installers are **unsigned**, see [Unsigned apps](#unsigned-apps-what-you-will-see-and-how-to-open-them))

## Screenshots

| Gene Explorer                                            | Enrichment                                              | Pathway Browser                                           |
| -------------------------------------------------------- | ------------------------------------------------------- | --------------------------------------------------------- |
| ![Gene Explorer](docs/screenshots/electron-explorer.png) | ![Enrichment](docs/screenshots/electron-enrichment.png) | ![Pathway Browser](docs/screenshots/electron-browser.png) |

**Home (desktop app)** is your library: everything you have looked up as one card each, with its size, folders and pinning.

![Home](docs/screenshots/electron-home.png)

More (dark mode, mobile web, the Settings page) are in [`docs/screenshots/`](docs/screenshots).

## Home: your library (desktop app)

The desktop app opens on **Home** (also reachable from the logo and the sidebar). Instead of a flat pile of cached files, it shows what _you_ did:

- **One card per thing you looked up** (a gene, a pathway, an analysis) with how much space it needs. Behind the scenes every cached response is tagged with the item that caused it, so "TP53" owns its gene search, protein name, ClinVar count, interactors and pathway list.
- **Shared data is shown separately** (for example the 3.9 MB pathway hierarchy every lookup uses), and deleting one item never removes data another item still needs.
- **Folders, nested and as many levels as you like.** Drag a card onto a folder, or use "Folders…". An item can be in several folders (the folder holds a shortcut, not a copy); deleting a folder never deletes its items.
- **Pin** an item to keep it: its stored data becomes a frozen snapshot that is served even when it is old or you are offline, and "Free up space" skips it.
- **Free up space** deletes every unpinned item at once; a storage bar shows pinned, other, shared and unsorted data.
- Deleting an item always asks first and tells you how much it frees and what stays.

The website has no Home page (its storage is small and temporary); it opens on Gene Explorer as before. **Settings → Stored data** remains the technical view of the raw cache.

## What has actually been tested (and what has not)

This table lists only things that were really run. The desktop app is the Go (Wails) program in `go/`; the old Electron version was removed in the Phase 7 cutover (its last release is v0.2.0, and `docs/go-port/` has the full before-and-after).

| Target                                 | Built                  | Run                                                                                                                                        |
| -------------------------------------- | ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| Web app (Chrome)                       | yes                    | yes: 15 hermetic end-to-end tests in CI (the rest use live Reactome and are run by hand)                                                   |
| Desktop page + Go backend, headless    | yes                    | yes: 22 end-to-end tests (11 in Chromium, 11 in WebKit) against recorded real API responses, plus the Go test suite with the race detector |
| macOS universal `.dmg` (ad-hoc signed) | yes, by CI and locally | a person ran the Phase 4 build once and it fetched live data; the packaged release build itself was not opened                             |
| Windows installer + portable zip       | yes, by CI             | a CI smoke test only (the page reached the Go backend); nobody has used it                                                                 |
| Linux `.tar.gz` and `.deb`             | yes, by CI             | a CI smoke test under a virtual display only; nobody has used it                                                                           |
| `ci.yml` and `release.yml`             | n/a                    | `ci.yml` runs on every push; `release.yml` was run by hand once (nothing published) and has not yet run for a tag                          |
| Native menu, Save/Open dialogs         | n/a                    | not checked by a person yet (see the manual checklist)                                                                                     |

## How it works

```
                    ┌────────────────────────── renderer (src/, vanilla JS) ──────────────────────────┐
 you ─ UI modules ─►│ core/reactomeContent.js   core/reactomeAnalysis.js   core/geneInfo.js           │
                    │                     └──────────────┬───────────────────┘                        │
                    │                         core/http.js  getJson(url, {method, body, ttl})         │
                    └──────────────┬─────────────────────┴───────────────────────┬────────────────────┘
                     in the app    │                                             │   in a browser (web)
                                   ▼                                             ▼
        window.api.fetchJson ──bridge─► Go backend                        fetch() + throttle + retry
        (bridge, 9 functions)         host allowlist · https only        (needs the API to allow CORS)
                                       GET/POST only · size caps
                                       per-host rate limit · disk cache
                                                │
                                                ▼
        reactome.org (Content + Analysis Services) · rest.uniprot.org · eutils.ncbi.nlm.nih.gov
```

Enrichment flow: your gene list is parsed and cleaned (`geneList.js`) → POSTed as plain text to Reactome's Analysis Service (`/identifiers/projection`) → Reactome returns a **token** and per-pathway counts, p-values and FDR → the app pages through the results, loads the unmapped identifiers, and fetches "which of my genes are in this pathway" lazily. Tokens expire (about 7 days), so every saved session stores your gene list and the results, and re-runs itself if the token is gone.

## Data sources

All data comes straight from public APIs: no API keys, no paid services, no backend server of ours.

| Source                                                                     | Used for                                                                                               | Endpoint                                           | Accessed                                 |
| -------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ | -------------------------------------------------- | ---------------------------------------- |
| [Reactome](https://reactome.org) Content Service                           | gene search, pathways of a gene, pathway details, participants, hierarchy, interactors, diagrams (SVG) | `https://reactome.org/ContentService`              | 3-4 Nov 2026 (release 98, 2026-09-18)    |
| Reactome Analysis Service                                                  | over-representation analysis of a pasted gene list                                                     | `https://reactome.org/AnalysisService`             | 3-4 Nov 2026 (release 98)                |
| [UniProt](https://www.uniprot.org) REST                                    | protein name for the gene card                                                                         | `https://rest.uniprot.org`                         | 3-4 Nov 2026                             |
| [NCBI E-utilities](https://www.ncbi.nlm.nih.gov/books/NBK25497/) (ClinVar) | count of ClinVar records with a "pathogenic" classification                                            | `https://eutils.ncbi.nlm.nih.gov`                  | 3-4 Nov 2026                             |
| AlphaFold DB, gnomAD                                                       | **links only** (nothing is fetched from them)                                                          | `alphafold.ebi.ac.uk`, `gnomad.broadinstitute.org` | link-outs verified (HTTP 200) 3 Nov 2026 |

Every analysis shows the Reactome release it used. Endpoints, field names and response shapes were verified with real requests (not memory); what those checks found drove several design decisions (see [CHANGELOG](CHANGELOG.md)).

## What over-representation analysis is (and is not)

You give a list of genes (for example genes that changed in an experiment). For **each pathway**, Reactome asks: _if I drew this many genes at random from the background, how often would I see at least this many land in this pathway?_ That chance is the **p-value** (a hypergeometric test). Because hundreds of pathways are tested at once, some will look "significant" by luck, so the p-values are corrected: the **FDR (false discovery rate, Benjamini-Hochberg)** is the expected share of false hits among the pathways you call significant.

Limitations to keep in mind (the app states these in its About box and next to the results):

- **It generates hypotheses, it does not prove anything.** Enrichment says "these pathways contain more of your genes than chance predicts", not "these pathways are causal".
- **The background matters.** Reactome compares against all human Reactome entities (about 16,275 in release 98; this number is _derived_ from Reactome's own ratios, Reactome does not state it). A different background (for example only genes you measured) can change the answer.
- **FDR is computed over all pathways before any filter.** Hiding disease pathways or small pathways does not recompute it.
- **Reactome's numbers bottom out at p ~ 1e-16.** Many pathways tie at this floor and are shown as "< 1e-15"; their order relative to each other is not a meaningful ranking.
- **Counts are entities (proteins), not genes.** Paralogs that share a protein (for example many histone genes) can make "found" smaller than your gene count.
- **Pathway size matters.** Tiny pathways are easy to hit by chance; huge pathways are broad and less specific.
- **Identifier mapping is imperfect.** Aliases and lowercase symbols usually map (HER2 resolves to ERBB2), but some identifiers do not (in testing, the Entrez ID 7157 for TP53 was not recognised). Unmapped identifiers are always listed, never hidden, and results describe only the mapped part of your list.
- **Human pathways only.**
- **Educational use only. Not medical advice.** The ClinVar count is an orientation number, not a clinical statement.

### Significance thresholds (shown in the app legend)

| Label           | Rule on the FDR | Shape |
| --------------- | --------------- | ----- |
| Strong          | FDR < 0.001     | ◆     |
| Moderate        | FDR < 0.01      | ▲     |
| Weak            | FDR < 0.05      | ■     |
| Not significant | FDR ≥ 0.05      | ○     |

The table always shows both columns: `p-value (hypergeometric, uncorrected)` and `FDR (Benjamini-Hochberg)`; the labels use the FDR. The "ratio" column is _found ÷ total entities in the pathway_ (Reactome's own "entities ratio" is relative to the whole background, so we compute ours and label it).

## Run it

The desktop app needs Go 1.27 and [Wails](https://wails.io) v2 (no Node). The website and the tests use Node 22.12 or newer.

```bash
cd go && go run ./tools/prepare      # build the page into go/frontend/dist (no Node involved)
cd go && wails dev -tags webkit2_41  # run the desktop app (opens a window; drop the tag on macOS and Windows)
npm ci && npm run dev                # the web version at http://localhost:5173
```

## Test

```bash
cd go && go test -race ./internal/... ./cmd/...   # Go tests (no network, no window)
npm test                                          # unit tests of the page code (Vitest)
npm run test:e2e:web:hermetic                     # web end-to-end tests that need no live data (what CI runs)
npm run test:e2e:web:live                         # web tests that call the live services (run by hand)
cd go && go build -o build/e2eserver ./cmd/e2eserver && cd .. && PW_SKIP_WEBSERVER=1 npx playwright test --project=go --project=go-webkit   # desktop page, headless
npm run lint && npx prettier --check .
```

Tests never open an app window. Most live web tests call the public Reactome, UniProt and NCBI services; those can rate-limit (HTTP 429, which a browser reports as a CORS error).

## Build installers

See [`go/README.md`](go/README.md): `wails build`, then `go/scripts/package-macos.sh` / `package-linux.sh` (Windows uses NSIS). The release workflow does all of it on all three systems.

## Releases and automation (GitHub Actions)

| Workflow      | When                                  | What it does                                                                                                                                  |
| ------------- | ------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| `ci.yml`      | every pull request and push to `main` | lint, format check, unit tests, web build, hermetic web tests; Go format, vet, race-detector tests; the desktop page's headless tests         |
| `release.yml` | a tag like `v0.3.0`, or run by hand   | builds on macOS, Windows and Linux, packages, runs a smoke test, uploads the files; for a tag it also creates a release with `SHA256SUMS.txt` |

Release files: `PathwayScope-<version>-mac-universal.dmg`, `-win-x64-setup.exe`, `-win-x64-portable.zip`, `-linux-amd64.tar.gz`, `-linux-amd64.deb`, plus `SHA256SUMS.txt`. A manual run (Actions, Release, Run workflow) builds everything and keeps the files as private workflow artifacts without publishing.

### Cutting a release

1. Make sure `main` is green.
2. Add the notes to `CHANGELOG.md` and commit.
3. Tag and push (the version comes from the tag):
   ```bash
   git tag -a v0.3.0 -m "PathwayScope 0.3.0"
   git push origin v0.3.0
   ```
4. Watch Actions, then check the Releases page.

## Unsigned apps: what you will see and how to open them

The installers are **not code-signed and not notarized** (that needs paid developer certificates). Signing, notarization and auto-update are on the stretch list. The app is safe to inspect: the source is in this repository, and `SHA256SUMS.txt` lets you check your download.

**Windows (SmartScreen):** you will likely see "Windows protected your PC / unknown publisher". Click **More info**, then **Run anyway**.

**macOS (Gatekeeper):** the app has a valid _ad-hoc_ signature but no Apple Developer ID, so macOS will say it cannot verify the developer. Typical ways to open it:

1. Open the `.dmg`, drag PathwayScope to Applications, try to open it once.
2. Go to **System Settings → Privacy & Security**, scroll to the message about PathwayScope, click **Open Anyway** (on older macOS: right-click the app, choose **Open**, then **Open**).
3. Or, in Terminal: `xattr -dr com.apple.quarantine /Applications/PathwayScope.app`

(The exact wording depends on your macOS version. These steps were not tested on a downloaded copy.)

**Linux:** unpack the `.tar.gz` and run `PathwayScope`, or install the `.deb` with `sudo apt install ./PathwayScope-*.deb`. The app needs the system web view (WebKitGTK 4.1, package `libwebkit2gtk-4.1-0`) and GTK 3.

## Manual checklist after a release

Things automated tests cannot do (native dialogs, real keystrokes, other operating systems). Tick them off on each OS you have:

1. Download an installer from the Releases page and check it against `SHA256SUMS.txt` (`shasum -a 256 <file>` on a Mac).
2. Open it (see the unsigned-app steps above), launch the app, and confirm it opens on **Home**.
3. Look up **TP53** in Gene Explorer, run an enrichment analysis with a pasted gene list, open a pathway with a diagram.
4. On Home: see the TP53 card with a size, **Pin** it, create a **folder**, drag the card into it, then delete a second item and check the numbers.
5. **File → Save Session** and **Open Session** (native dialogs), and **File → Show Data Folder**.
6. Press Cmd/Ctrl+K, Cmd/Ctrl+Shift+H, Cmd/Ctrl+1 to 4 and Cmd/Ctrl+D.
7. Turn off your network and check that a cached gene and a saved analysis still open with the "Offline" banner.

## Security notes

- The page runs in the system web view (WKWebView, WebView2 or WebKitGTK) with a strict Content-Security-Policy (`default-src 'none'`, scripts and styles only from the app itself, no `eval`, no inline scripts, `connect-src 'self'`), no remote code, blocked navigation and no way to open new windows. The policy is defined once in Go (`go/internal/desktop/csp.go`) and tested.
- The page can call exactly nine functions (`fetchJson`, `saveFile`, `openExternal`, `getAppInfo`, `listCache`, `deleteCacheEntry`, `removeCacheOwner`, `setCachePinned`, `onMenuAction`). All arguments are validated again in the Go backend; a test pins the backend to exactly eight callable methods.
- Network access: the Go backend only talks to `reactome.org`, `rest.uniprot.org` and `eutils.ncbi.nlm.nih.gov` over https, GET and POST only (POST only to the Analysis Service), with size caps, timeouts, rate limiting and redirect re-checking. Links open in your browser only for an allowlist of hosts.
- Reactome's diagrams are SVG; they are sanitized (DOMPurify plus extra rules: no scripts, no foreign content, only embedded PNG data URLs) before being inlined.
- Your data stays on your device (see **Settings → Stored data** in the app, or File → Manage Stored Data). Gene symbols and lists you enter are sent to the public Reactome, UniProt and NCBI services to look them up, and nowhere else.

## Data attribution and licenses

PathwayScope's own code is MIT-licensed ([LICENSE](LICENSE)). The data it displays belongs to its providers:

- **Reactome**: released under [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) (confirmed on https://reactome.org/license on 3 Nov 2026; attribution is encouraged, not required). Please cite: Ragueneau E, Gong C, Sinquin P, et al. **The Reactome Knowledgebase 2026.** _Nucleic Acids Res._ 2026;54(D1):D673-D681 (published online Nov 2025). doi:[10.1093/nar/gkaf1223](https://doi.org/10.1093/nar/gkaf1223). Earlier version: Milacic M, et al. _The Reactome Pathway Knowledgebase 2024._ _Nucleic Acids Res._ 2024;52(D1):D672-D678. doi:[10.1093/nar/gkad1025](https://doi.org/10.1093/nar/gkad1025). Reactome's guidance for citing pathways, diagrams and downloads is at https://reactome.org/cite; diagrams shown in the app carry Reactome's own watermark.
- **UniProt**: all copyrightable parts of its databases are under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) (confirmed on https://www.uniprot.org/help/license on 3 Nov 2026). Please cite: The UniProt Consortium. **UniProt: the Universal Protein Knowledgebase in 2025.** _Nucleic Acids Res._ 2025;53(D1):D609-D617. doi:[10.1093/nar/gkae1010](https://doi.org/10.1093/nar/gkae1010).
- **NCBI / ClinVar**: NCBI's policies (https://www.ncbi.nlm.nih.gov/home/about/policies/, read on 3 Nov 2026) say information created by or for the US government is public domain and ask for acknowledgment; some contributed material may carry other terms. ClinVar's own data-use page was not reachable for automated checking (it sits behind a CAPTCHA), so **please read it yourself before redistributing ClinVar data**. Cite: Landrum MJ, et al. **ClinVar: improving access to variant interpretations and supporting evidence.** _Nucleic Acids Res._ 2018;46(D1):D1062-D1067. doi:[10.1093/nar/gkx1153](https://doi.org/10.1093/nar/gkx1153) (publication details checked against Crossref; ClinVar's recommended citation was not checked on its own page).
- **AlphaFold DB** and **gnomAD**: linked only, no data is used or stored. See their sites for terms.

Third-party software bundled into the app (licenses read from the installed packages): [Wails](https://wails.io) (MIT), [Go](https://go.dev) (BSD-3-Clause), [Cytoscape.js](https://js.cytoscape.org) (MIT; Franz M, et al. _Cytoscape.js 2023 update._ _Bioinformatics_ 2023;39(1). doi:[10.1093/bioinformatics/btad031](https://doi.org/10.1093/bioinformatics/btad031)), [Chart.js](https://www.chartjs.org) (MIT), [DOMPurify](https://github.com/cure53/DOMPurify) (MPL-2.0 OR Apache-2.0), [Vite](https://vite.dev) (MIT, build tool). The app icon and name are original; this project is not affiliated with or endorsed by Reactome, and does not use Reactome's logo or branding.

## Roadmap: five stretch features, ranked by impact versus effort

| #   | Feature                                                                                                                    | Impact                                | Effort      | Notes                                                                                                     |
| --- | -------------------------------------------------------------------------------------------------------------------------- | ------------------------------------- | ----------- | --------------------------------------------------------------------------------------------------------- |
| 1   | **Share gene links with VariantScope** (open `#/explorer/<gene>` deep links, and link out from VariantScope into this app) | medium                                | **low**     | The router already supports `#/explorer/<gene>`; this is mostly a link contract between the two projects. |
| 2   | **Compare two gene lists side by side** (shared and unique enriched pathways)                                              | **high**                              | medium      | All the data shapes already exist; needs a second session slot and an overlap view.                       |
| 3   | **Code signing, notarization and auto-update** (Go app)                                                                    | **high** (removes the scary warnings) | medium-high | Needs an Apple Developer account and a Windows signing certificate; CI already builds everything.         |
| 4   | **Expression fold-changes (GSEA-style)**: upload a gene + value table                                                      | **high**                              | high        | Reactome's Analysis Service also accepts expression data; needs a new input format and result view.       |
| 5   | **Species switching** (mouse, rat, ... via Reactome projection)                                                            | medium                                | medium      | The API already supports it; the UI and the human-only wording need to change.                            |

Not ranked: pathway-level ClinVar variant burden (high effort: many NCBI requests and careful interpretation).

## What I learned

> **TODO (for you): write this section in your own words before publishing.** Prompts: What surprised you about the data (aliases, unmapped genes, ties at the p-value floor)? What did testing against live services teach you (rate limits, CORS, tokens that expire)? What would you do differently? Which part can you explain best in an interview?

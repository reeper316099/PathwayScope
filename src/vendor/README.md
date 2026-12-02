# Vendored libraries

These files are committed so the app can be built and shipped **without Node**. Each is one self-contained, minified ES module built from the npm package pinned in `package.json`. Licences are in `licenses/`.

| File | Package | Version | Source |
| --- | --- | --- | --- |
| `chart.js` | chart.js | 4.6.1 | https://github.com/chartjs/Chart.js |
| `cytoscape.js` | cytoscape | 3.34.4 | https://github.com/cytoscape/cytoscape.js |
| `dompurify.js` | dompurify | 3.4.17 | https://github.com/cure53/DOMPurify |

Refresh with `node scripts/vendor-libs.mjs` after changing a version (developer tool; needs `npm ci`).

// Phase 1 benchmark, JavaScript side: builds deterministic inputs, writes them for the Go benchmarks, and times the ORIGINAL
// JavaScript functions on them (10 warm-up runs, then the median of N timed runs).
// Usage: node go/tools/bench-js.mjs <output-dir>
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.join(here, '..', '..');
const outDir = path.resolve(process.argv[2] ?? '.');
fs.mkdirSync(outDir, { recursive: true });
const core = (n) => import(pathToFileURL(path.join(root, 'src', 'core', `${n}.js`)).href);
const stats = await core('stats');
const geneList = await core('geneList');
const hier = await core('hierarchy');
const network = await core('network');
const exp = await core('export');
const lib = await core('library');

let seed = 2026;
const rnd = () => ((seed = (seed * 1664525 + 1013904223) % 4294967296) / 4294967296);
const pick = (a) => a[Math.floor(rnd() * a.length)];
const WORDS = ['cell', 'cycle', 'signal', 'repair', 'DNA', 'transcription', 'apoptosis', 'metabolism', 'transport', 'immune', 'receptor', 'kinase', 'regulation', 'mitotic', 'G1', 'phase', 'of', 'by', 'and', 'protein', 'pathway', 'response'];
const name = () => Array.from({ length: 2 + Math.floor(rnd() * 4) }, () => pick(WORDS)).join(' ');

// --- inputs ---
const symbols = Array.from({ length: 5000 }, (_, i) => `GENE${i}${pick(['', 'A', 'B', '-AS1'])}`);
for (let i = 0; i < 100; i += 1) symbols[Math.floor(rnd() * 5000)] = symbols[0]; // some duplicates
const geneText = symbols.join('\n');
const messyText = Array.from({ length: 20000 }, (_, i) => `"${pick(['TP53', 'BRCA1', 'gene'])}${i}"`).join(pick([',', ';', ' ', '\t']) === ',' ? ', ' : ' ');

let nextId = 1;
function makeNode(depth) {
  const id = `R-HSA-${nextId++}`;
  const kids = depth >= 5 ? [] : Array.from({ length: depth === 0 ? 8 : Math.floor(rnd() * 4) }, () => makeNode(depth + 1));
  return { stId: id, name: name(), type: depth === 0 ? 'TopLevelPathway' : 'Pathway', diagram: rnd() > 0.5, totalEntity: Math.floor(rnd() * 500), children: kids };
}
const hierRaw = Array.from({ length: 25 }, () => makeNode(0));
const countNodes = (n) => 1 + n.children.reduce((a, c) => a + countNodes(c), 0);
const hierNodeCount = hierRaw.reduce((a, n) => a + countNodes(n), 0);

const genePool = Array.from({ length: 2000 }, (_, i) => `G${i}`);
const rows = Array.from({ length: 500 }, (_, i) => {
  const fdr = pick([1e-16, 1e-9, 0.0004, 0.002, 0.03, 0.2, 0.9]);
  const found = 5 + Math.floor(rnd() * 40);
  return { stId: `R-HSA-${i}`, name: name(), entitiesFound: found, entitiesTotal: found + 100, ratio: found / (found + 100), pValue: fdr / 2, fdr, significance: stats.significanceBucket(fdr), foundIdentifiers: Array.from({ length: found }, () => pick(genePool)) };
});
const csvRows = Array.from({ length: 5000 }, (_, i) => ({ ...rows[i % 500], stId: `R-HSA-${i}`, foundIdentifiers: rows[i % 500].foundIdentifiers.slice(0, 10) }));

const library = lib.emptyLibrary();
const folderIds = Array.from({ length: 20 }, (_, i) => lib.createFolder(library, `Folder ${i}`, i > 10 ? library && Object.keys(library.folders)[i - 11] : null, new Date(2026, 0, 1, 0, 0, i)).id);
for (let i = 0; i < 2000; i += 1) {
  const it = lib.upsertItem(library, { type: 'gene', key: `GENE${i}`, label: `GENE${i}`, aliases: i % 10 === 0 ? [`ALIAS${i}`] : [] }, new Date(2026, 1, 1));
  for (let k = 0; k < 1 + Math.floor(rnd() * 3); k += 1) lib.addToFolder(library, it.id, pick(folderIds));
}
const entries = Array.from({ length: 30000 }, (_, i) => ({ key: `k${i}`, bytes: 500 + Math.floor(rnd() * 50000), kind: i % 500 === 0 ? 'shared' : 'gene', owners: Array.from({ length: Math.floor(rnd() * 3) }, () => `gene:${pick(['GENE', 'ALIAS'])}${Math.floor(rnd() * 2000)}`) }));

const pvals = Array.from({ length: 100000 }, () => 10 ** (-16 + rnd() * 16));
const session = { id: 'bench', createdAt: '2026-11-04T05:46:23.123Z', inputIdentifiers: symbols.slice(0, 1000), unmappedIdentifiers: [], parameters: { projectToHuman: true, includeInteractors: false, includeDisease: true, minSize: null, maxSize: null }, reactomeToken: 'MTc2NDYyMzIzMA==', rows: Array.from({ length: 20000 }, (_, i) => ({ ...rows[i % 500], stId: `R-HSA-${i}`, foundIdentifiers: null })), dataVersion: '96', backgroundEntities: null, pathwaysTested: null };
const sessionText = exp.serializeSession(session, new Date('2026-11-04T05:46:23.123Z'));

fs.writeFileSync(path.join(outDir, 'inputs.json'), JSON.stringify({ geneText, messyText, hierRaw, rows, csvRows, library: JSON.parse(JSON.stringify(library)), entries, pvals, sessionText, session }));

// --- timing ---
function time(label, fn, runs, note) {
  for (let i = 0; i < 10; i += 1) fn();
  const t = [];
  for (let i = 0; i < runs; i += 1) { const s = performance.now(); fn(); t.push(performance.now() - s); }
  t.sort((a, b) => a - b);
  const median = t[Math.floor(t.length / 2)];
  console.log(`${label.padEnd(28)} ${median.toFixed(3).padStart(10)} ms/op  (${note})`);
  return { label, ms: median, note };
}
const h = hier.buildHierarchy(hierRaw);
const results = [
  time('parseGeneList 5000', () => geneList.parseGeneList(geneText), 100, '5,000 identifiers, newline separated'),
  time('parseGeneList messy 20000', () => geneList.parseGeneList(messyText, { maxIdentifiers: 50000 }), 50, '20,000 quoted tokens'),
  time('buildHierarchy', () => hier.buildHierarchy(hierRaw), 50, `${hierNodeCount} nested nodes`),
  time('searchByName', () => hier.searchByName(h, 'cell cycle', { limit: 50 }), 100, 'two words over all pathways'),
  time('flattenVisible (all open)', () => hier.flattenVisible(h, new Set(h.nodes.keys())), 20, 'every node expanded'),
  time('buildNetwork top 50', () => network.buildNetwork(rows, { topN: 50 }), 100, '500 rows, 50 shown'),
  time('enrichmentToCsv 5000', () => exp.enrichmentToCsv(csvRows), 30, '5,000 rows'),
  time('formatPValue x100000', () => { for (const p of pvals) stats.formatPValue(p); }, 20, '100,000 values'),
  time('computeUsage', () => lib.computeUsage(library, entries, {}), 20, '2,000 items, 30,000 cache entries'),
  time('storageBreakdown', () => lib.storageBreakdown(library, entries, {}), 20, 'same data'),
  time('parseSession 20000 rows', () => exp.parseSession(sessionText), 10, `${(sessionText.length / 1e6).toFixed(1)} MB file`),
  time('serializeSession 20000', () => exp.serializeSession(session, new Date(0)), 10, '20,000 rows'),
];
fs.writeFileSync(path.join(outDir, 'js-results.json'), JSON.stringify({ node: process.version, results, hierNodeCount }, null, 1));

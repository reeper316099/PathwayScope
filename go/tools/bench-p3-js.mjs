// Phase 3 benchmark, JavaScript side: the ORIGINAL API clients on real recorded responses, with the network replaced by a function
// that returns the response text parsed (like the IPC reply). Writes the same bodies for the Go benchmarks.
//   node go/tools/bench-p3-js.mjs <output-dir> [<phase-1-inputs.json with hierRaw>]
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.join(here, '..', '..');
const outDir = path.resolve(process.argv[2]);
fs.mkdirSync(outDir, { recursive: true });
const imp = (rel) => import(pathToFileURL(path.join(root, rel)).href);
const content = await imp('src/core/reactomeContent.js');
const analysis = await imp('src/core/reactomeAnalysis.js');
const { cache } = await imp('src/core/http.js');
const fx = (n) => JSON.stringify(JSON.parse(fs.readFileSync(path.join(root, 'tests', 'fixtures', `${n}.json`), 'utf8')).data);

const result = JSON.parse(fx('analysis-result'));
const synth = (from, count) => Array.from({ length: count }, (_, i) => { const n = from + i; const b = result.pathways[n % result.pathways.length]; return { stId: `R-HSA-${900000 + n}`, name: `Synthetic pathway ${n}`, entities: { ...b.entities, found: 1 + (n % 7), total: 50 + (n % 90), fdr: Math.min(1, (n + 1) / 2000), pValue: Math.min(1, (n + 1) / 3000) } }; });
const bodies = {
  search: fx('search-TP53'), details: fx('pathway-R-HSA-69541'), participants: fx('participants-R-HSA-69541'), mapping: fx('mapping-P04637-pathways'),
  submit: JSON.stringify(result), page1: JSON.stringify({ pathwaysFound: 1120, pathways: synth(0, 500) }), page2: JSON.stringify({ pathwaysFound: 1120, pathways: synth(500, 500) }), page3: JSON.stringify({ pathwaysFound: 1120, pathways: synth(1000, 120) }),
  nf1: JSON.stringify(Array.from({ length: 500 }, (_, i) => ({ id: `U${i}` }))), nf2: JSON.stringify(Array.from({ length: 37 }, (_, i) => ({ id: `V${i}` }))), info: fx('database-info'),
};
const p1 = process.argv[3];
bodies.hierarchy = p1 ? JSON.stringify(JSON.parse(fs.readFileSync(p1, 'utf8')).hierRaw) : fx('hierarchy-subset');
fs.writeFileSync(path.join(outDir, 'bodies.json'), JSON.stringify(bodies));

// The "network": answers by URL pattern with the parsed body (what window.api.fetchJson hands back).
const answer = (url, opts) => {
  let name = null;
  if (opts.method === 'POST') name = 'submit';
  else if (url.includes('/search/query')) name = 'search';
  else if (url.includes('/data/query/')) name = 'details';
  else if (url.includes('/participants/')) name = 'participants';
  else if (url.includes('/mapping/')) name = 'mapping';
  else if (url.includes('eventsHierarchy')) name = 'hierarchy';
  else if (url.includes('database/info')) name = 'info';
  else if (url.includes('/notFound')) name = url.includes('page=1') ? 'nf1' : 'nf2';
  else if (url.includes('/token/')) name = url.includes('page=1') ? 'page1' : url.includes('page=2') ? 'page2' : 'page3';
  return { ok: true, data: JSON.parse(bodies[name]), cachedAt: null, fromCache: false, stale: false };
};
globalThis.window = { api: { fetchJson: async (url, opts) => answer(url, opts) } };

const results = [];
async function time(label, fn, n, runs, note) {
  for (let i = 0; i < 5; i += 1) for (let k = 0; k < Math.max(1, n / 10); k += 1) { cache.clear(); await fn(); }
  const t = [];
  for (let r = 0; r < runs; r += 1) { const s = performance.now(); for (let k = 0; k < n; k += 1) { cache.clear(); await fn(); } t.push(performance.now() - s); }
  t.sort((a, b) => a - b);
  const ms = t[Math.floor(t.length / 2)];
  console.log(`${label.padEnd(30)} ${ms.toFixed(2).padStart(9)} ms  (${note})`);
  results.push({ label, ms, note });
}
const P = 'R-HSA-69541';
await time('searchGene x1000', () => content.searchGene('TP53'), 1000, 7, '8 KB reply');
await time('getPathwayDetails x1000', () => content.getPathwayDetails(P), 1000, 7, '6.5 KB reply');
await time('getParticipants x500', () => content.getParticipants(P), 500, 7, '28 KB reply');
await time('getLowestPathways x500', () => content.getLowestPathwaysForGene('P04637'), 500, 7, '25 KB reply');
await time('getHierarchy x20', () => content.getHierarchy(), 20, 7, 'about 2,700 nested pathways');
await time('runAnalysis x50', () => analysis.runAnalysis(['TP53', 'KRAS'], undefined, { sessionId: 'bench' }), 50, 7, '1,120 result rows over 3 pages + 537 unmapped');
fs.writeFileSync(path.join(outDir, 'p3-js-results.json'), JSON.stringify({ node: process.version, results }, null, 1));
process.exit(0);

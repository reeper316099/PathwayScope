// Phase 2 benchmark, JavaScript side: times the ORIGINAL electron/validate.js, diskCache.js and remoteFetch.js against a local
// HTTPS server (no real network). Run with certificate checks off for the local server only:
//   NODE_TLS_REJECT_UNAUTHORIZED=0 node go/tools/bench-p2-js.mjs <scratch-dir>
import fs from 'node:fs';
import https from 'node:https';
import os from 'node:os';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.join(here, '..', '..');
const scratch = path.resolve(process.argv[2] ?? os.tmpdir());
fs.mkdirSync(scratch, { recursive: true });
const el = (n) => import(pathToFileURL(path.join(root, 'electron', `${n}.js`)).href);
const validate = await el('validate');
const { DiskCache, cacheKey } = await el('diskCache');
const { performFetch, RateLimiter } = await el('remoteFetch');

const BODY = JSON.stringify({ id: 1, pad: 'x'.repeat(5000) });
const results = [];
// Runs fn `runs` times (after one warm-up) and records the median wall time in ms.
async function time(label, fn, runs, note) {
  await fn();
  const t = [];
  for (let i = 0; i < runs; i += 1) { const s = performance.now(); await fn(); t.push(performance.now() - s); }
  t.sort((a, b) => a - b);
  const ms = t[Math.floor(t.length / 2)];
  console.log(`${label.padEnd(34)} ${ms.toFixed(2).padStart(10)} ms  (${note})`);
  results.push({ label, ms, note });
}

// --- validation ---
const cases = JSON.parse(fs.readFileSync(path.join(here, '..', 'testdata', 'vectors', 'p2-options.json'), 'utf8'));
await time('validateFetchRequest x120', () => { for (let r = 0; r < 100; r += 1) for (const c of cases) { try { validate.validateFetchRequest(c.url, c.optionsIsUndefined ? undefined : c.options); } catch { /* expected */ } } }, 15, '120 cases x 100 rounds = 12,000 calls');
const post = 'TP53\nBRCA1\n'.repeat(450);
await time('cacheKey x10000 (5 KB body)', () => { for (let i = 0; i < 10000; i += 1) cacheKey('POST', `https://reactome.org/AnalysisService/identifiers/projection?x=${i}`, post); }, 10, '10,000 SHA-256 keys');

// --- disk cache (2,000 entries of ~5 KB) ---
const N = 2000;
let dir;
const fresh = () => { dir = fs.mkdtempSync(path.join(scratch, 'jsc-')); return new DiskCache(dir); };
const keys = Array.from({ length: N }, (_, i) => cacheKey('GET', `https://reactome.org/x${i}`, ''));
const data = (i) => ({ id: i, pad: 'x'.repeat(5000) });
await time('disk write x2000', async () => { const c = fresh(); for (let i = 0; i < N; i += 1) await c.write(keys[i], { cachedAt: 1000 + i, status: 200, data: data(i) }, { label: `L${i}`, kind: 'gene', owners: [`gene:G${i % 50}`] }); fs.rmSync(dir, { recursive: true, force: true }); }, 5, '2,000 entries, 5 KB each, with description files');
{
  const c = fresh();
  for (let i = 0; i < N; i += 1) await c.write(keys[i], { cachedAt: 1000 + i, status: 200, data: data(i) }, { label: `L${i}`, kind: 'gene', owners: [`gene:G${i % 50}`] });
  await time('disk read x2000', async () => { for (let i = 0; i < N; i += 1) await c.read(keys[i]); }, 5, '2,000 reads');
  await time('disk list (2000 entries)', async () => { await c.list(); }, 5, 'reads 2,000 small description files');
  await time('disk removeOwner (40 entries)', async () => { const k = new DiskCache(dir); await k.removeOwner('gene:G7'); for (let i = 7; i < N; i += 50) await k.write(keys[i], { cachedAt: 1000 + i, status: 200, data: data(i) }, { label: `L${i}`, kind: 'gene', owners: ['gene:G7'] }); }, 5, 'scan 2,000 description files, delete 40');
  fs.rmSync(dir, { recursive: true, force: true });
}

// --- fetch pipeline against a local HTTPS server ---
const cert = path.join(scratch, 'cert.pem');
const keyf = path.join(scratch, 'key.pem');
if (!fs.existsSync(cert)) execFileSync('openssl', ['req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-keyout', keyf, '-out', cert, '-days', '2', '-subj', '/CN=127.0.0.1', '-addext', 'subjectAltName=IP:127.0.0.1'], { stdio: 'ignore' });
const server = https.createServer({ key: fs.readFileSync(keyf), cert: fs.readFileSync(cert) }, (req, res) => { res.setHeader('content-type', 'application/json'); res.end(BODY); });
await new Promise((r) => server.listen(0, '127.0.0.1', r));
const port = server.address().port;
const fetchImpl = (url, init) => fetch(url.replace('https://reactome.org', `https://127.0.0.1:${port}`), init);
const limiter = new RateLimiter({ 'reactome.org': 0 });
const mk = (i, ttl) => validate.validateFetchRequest(`https://reactome.org/ContentService/data/x${i}`, { cacheTtlSeconds: ttl, label: 'L', kind: 'gene', owners: ['gene:TP53'] });
const M = 300;
{
  const c = fresh();
  await time('fetch network x300 (sequential)', async () => { for (let i = 0; i < M; i += 1) await performFetch(mk(i, 0), { cache: c, limiter, fetchImpl }); }, 5, '300 requests, 5 KB JSON, no caching');
  await time('fetch network x300 (20 at once)', async () => { for (let b = 0; b < M; b += 20) await Promise.all(Array.from({ length: 20 }, (_, k) => performFetch(mk(b + k, 0), { cache: c, limiter, fetchImpl }))); }, 5, '300 requests in batches of 20');
  for (let i = 0; i < M; i += 1) await performFetch(mk(i, 3600), { cache: c, limiter, fetchImpl });
  await time('fetch cache hits x300', async () => { for (let i = 0; i < M; i += 1) await performFetch(mk(i, 3600), { cache: c, limiter, fetchImpl }); }, 5, '300 fresh cache hits');
  fs.rmSync(dir, { recursive: true, force: true });
}
server.close();
fs.writeFileSync(path.join(scratch, 'p2-js-results.json'), JSON.stringify({ node: process.version, results }, null, 1));
process.exit(0);

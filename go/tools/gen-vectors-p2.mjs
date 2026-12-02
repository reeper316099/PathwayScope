// Phase 2 vectors: runs the ORIGINAL electron/validate.js, electron/allowlist.js and electron/diskCache.js on many inputs and
// records the outputs the Go packages must reproduce. Run from the repo root:  node go/tools/gen-vectors-p2.mjs
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.join(here, '..', '..');
const out = path.join(here, '..', 'testdata', 'vectors');
fs.mkdirSync(out, { recursive: true });
const el = (n) => import(pathToFileURL(path.join(root, 'electron', `${n}.js`)).href);
const v = await el('validate');
const dc = await el('diskCache');
// Very long strings made of one repeated character are stored as {"$repeat":[character, count]} so the files stay small;
// the Go test loader expands them again.
const shrink = (key, value) => {
  if (typeof value === 'string' && value.length > 100_000) {
    const first = String.fromCodePoint(value.codePointAt(0));
    if (value === first.repeat([...value].length)) return { $repeat: [first, [...value].length] };
  }
  return value;
};
const save = (name, data) => fs.writeFileSync(path.join(out, `${name}.json`), JSON.stringify(data, shrink));

// Runs fn and records either its result or the error code and message.
const run = (fn) => { try { return { ok: true, value: fn() }; } catch (e) { return { ok: false, code: e.code ?? null, message: e.message }; } };
const fetchView = (r) => ({ href: r.url.href, hostname: r.url.hostname, pathname: r.url.pathname, search: r.url.search, method: r.method, label: r.label, kind: r.kind, owners: r.owners, headers: r.headers, body: r.body ?? null, cacheTtlSeconds: r.cacheTtlSeconds, timeoutMs: r.timeoutMs });

// ---------- URLs ----------
const R = 'https://reactome.org';
const urls = [
  `${R}/ContentService/search/query?query=TP53&species=Homo%20sapiens`, `${R}/`, R, `${R}?x=1`, `${R}#frag`, `${R}/a#b c`, `${R}/a?b c`, `${R}/a b`, `${R}/a"b<c>d`, `${R}/a?b'c"d<e>f`, `${R}/a#b'c"d<e>f\`g`,
  `${R}/a/b/../c`, `${R}/a/./b`, `${R}/a/b/..`, `${R}/a/b/.`, `${R}/../a`, `${R}/a/%2e%2e/b`, `${R}/a/%2E/b`, `${R}/a//b`, `${R}/a\\b`, `${R}/é`, `${R}/a?é=ü`, `${R}/a#é`, `${R}/%41%zz`, `${R}/a{b}c\`d|e^f~g`,
  'https://REACTOME.ORG/x', 'HTTPS://reactome.org/x', 'https://Rest.Uniprot.Org/uniprotkb/P04637', 'https://eutils.ncbi.nlm.nih.gov/entrez/eutils/esearch.fcgi?db=clinvar&term=TP53%5Bgene%5D',
  'https://reactome.org:443/x', 'https://reactome.org:0443/x', 'https://reactome.org:8443/x', 'https://reactome.org:80/x', 'https://reactome.org:/x', 'https://reactome.org:abc/x', 'https://reactome.org:99999/x', 'https://reactome.org:65535/x', 'https://reactome.org:65536/x', 'https://reactome.org:1/x', 'https://reactome.org:0/x', 'https://reactome.org:-1/x',
  'https://user@reactome.org/x', 'https://user:pass@reactome.org/x', 'https://:pass@reactome.org/x', 'https://@reactome.org/x', 'https://:@reactome.org/x', 'https://reactome.org@evil.com/x', 'https://evil.com#@reactome.org/x', 'https://reactome.org.evil.com/x', 'https://evilreactome.org/x', 'https://reactome.org.', 'https://www.reactome.org/x',
  'http://reactome.org/x', 'ftp://reactome.org/x', 'javascript:alert(1)', 'file:///etc/passwd', 'data:text/plain,hi', 'foo:bar', 'foo', '', ' ', '//reactome.org/x', '/x', 'reactome.org/x', 'https:', 'https://', 'https:///x', 'https:reactome.org/x', 'https:/reactome.org/x', 'https:\\\\reactome.org\\x',
  '  https://reactome.org/x  ', 'https://reactome.org/x\t\ny', 'https://reac\ntome.org/x', 'https://reactome.org/\u0001x', 'https://reactome .org/x', 'https://reactome%2eorg/x', 'https://reactome.org\\@evil.com/', 'https://evil.com\\@reactome.org/',
  `${R}/` + 'a'.repeat(4097), `${R}/` + 'a'.repeat(4000), `https://reactome.org/${'é'.repeat(2100)}`, 'https://[::1]/x', 'https://localhost/x', 'https://127.0.0.1/x', 'https://1.2.3.4/x', 'https://example.com/x', 'https://reactome.org?', 'https://reactome.org/a?', 'https://reactome.org/a#',
  'https://github.com/reeper316099/PathwayScope', 'https://doi.org/10.1/x', 'https://www.uniprot.org/uniprotkb/P04637/entry', 'https://pubmed.ncbi.nlm.nih.gov/123/', 'https://alphafold.ebi.ac.uk/entry/P04637', 'https://evil.example/x',
];
save('p2-urls', urls.map((url) => ({ url, fetch: run(() => fetchView(v.validateFetchRequest(url, {}))), external: run(() => v.validateExternalUrl(url)) })));
save('p2-nonstring-urls', [null, 5, {}, [], true].map((url) => ({ url, fetch: run(() => fetchView(v.validateFetchRequest(url, {}))) })));

// ---------- options ----------
const base = `${R}/ContentService/data/database/info`;
const post = `${R}/AnalysisService/identifiers/projection?pageSize=1`;
const optionCases = [
  [base, {}], [base, undefined], [base, null], [base, 'x'], [base, []], [base, { method: 'get' }], [base, { method: 'POST' }], [post, { method: 'POST' }], [post, { method: 'post', body: 'TP53' }], [post, { method: 'POST', body: 5 }], [post, { method: 'POST', body: 'x'.repeat(1_000_001) }], [post, { method: 'POST', body: 'é'.repeat(500_001) }], [post, { method: 'POST', body: 'x'.repeat(1_000_000) }],
  [post, { method: 'GET', body: 'x' }], [base, { method: 'PUT' }], [base, { method: 'DELETE' }], [base, { method: 5 }], [base, { method: ['post'] }], [base, { method: '' }], [`${R}/other`, { method: 'POST', body: 'x' }], ['https://rest.uniprot.org/x', { method: 'POST', body: 'x' }], [`${R}/AnalysisService/identifiers`, { method: 'POST', body: 'x' }], [`${R}/AnalysisService/identifiers/`, { method: 'POST', body: 'x' }], [`${R}/AnalysisService/identifiers/../x`, { method: 'POST', body: 'x' }],
  [base, { headers: { Accept: 'application/json' } }], [base, { headers: { accept: 'x'.repeat(200) } }], [base, { headers: { accept: 'x'.repeat(201) } }], [base, { headers: { Authorization: 'x' } }], [base, { headers: { Cookie: 'x' } }], [base, { headers: { accept: 5 } }], [base, { headers: { 'Content-Type': 'text/plain' } }], [base, { headers: { 'content-type': 'text/plain; charset=utf-8' } }], [base, { headers: { 'content-type': ' Application/JSON ;x' } }], [base, { headers: { 'content-type': 'text/html' } }], [base, { headers: { 'content-type': '' } }],
  [base, { headers: 'abc' }], [base, { headers: '' }], [base, { headers: ['a'] }], [base, { headers: [] }], [base, { headers: 5 }], [base, { headers: null }], [base, { headers: {} }],
  [base, { cacheTtlSeconds: 60 }], [base, { cacheTtlSeconds: '60' }], [base, { cacheTtlSeconds: ' 60 ' }], [base, { cacheTtlSeconds: '0x10' }], [base, { cacheTtlSeconds: '1e2' }], [base, { cacheTtlSeconds: '' }], [base, { cacheTtlSeconds: 'abc' }], [base, { cacheTtlSeconds: true }], [base, { cacheTtlSeconds: false }], [base, { cacheTtlSeconds: [] }], [base, { cacheTtlSeconds: [5] }], [base, { cacheTtlSeconds: [1, 2] }], [base, { cacheTtlSeconds: {} }], [base, { cacheTtlSeconds: -1 }], [base, { cacheTtlSeconds: 1.9 }], [base, { cacheTtlSeconds: 604800 }], [base, { cacheTtlSeconds: 604801 }], [base, { cacheTtlSeconds: 1e10 }], [base, { cacheTtlSeconds: 'Infinity' }], [base, { cacheTtlSeconds: '-Infinity' }], [base, { cacheTtlSeconds: null }], [base, { cacheTtlSeconds: '0b11' }], [base, { cacheTtlSeconds: '0o17' }], [base, { cacheTtlSeconds: '.5' }], [base, { cacheTtlSeconds: '5.' }], [base, { cacheTtlSeconds: '1_0' }], [base, { cacheTtlSeconds: 'NaN' }],
  [base, { timeoutMs: 1000 }], [base, { timeoutMs: 0 }], [base, { timeoutMs: -5 }], [base, { timeoutMs: '2500' }], [base, { timeoutMs: 120000 }], [base, { timeoutMs: 120001 }], [base, { timeoutMs: 1.5 }], [base, { timeoutMs: 'x' }], [base, { timeoutMs: null }], [base, {}], [post, { method: 'POST', body: 'x' }], [`${R}/AnalysisService/token/abc`, {}], [`${R}/analysisservice/token/abc`, {}],
  [base, { label: 'Hello' }], [base, { label: 'a\u0001b\nc' }], [base, { label: 'x'.repeat(200) }], [base, { label: '😀'.repeat(100) }], [base, { label: 5 }], [base, { label: null }],
  [base, { owners: ['gene:TP53', 'gene:TP53', 'pathway:R-HSA-1', 'bad', 5, 'gene:', 'analysis:' + 'a'.repeat(64), 'analysis:' + 'a'.repeat(65), 'gene:A B', 'gene:a.b_c:d-e'] }], [base, { owners: Array.from({ length: 12 }, (_, i) => `gene:G${i}`) }], [base, { owners: 'gene:TP53' }], [base, { owners: [] }],
  [base, { kind: 'gene' }], [base, { kind: 'shared' }], [base, { kind: 'nope' }], [base, { kind: 5 }],
  [base, { extra: 'ignored', cacheTtlSeconds: 5, timeoutMs: 3000, label: 'L', kind: 'analysis', owners: ['analysis:x'] }],
];
save('p2-options', optionCases.map(([url, options]) => ({ url, options: options === undefined ? null : options, optionsIsUndefined: options === undefined, fetch: run(() => fetchView(v.validateFetchRequest(url, options))) })));

// ---------- save / cache key / owner ----------
const saves = [null, 5, 'x', [], {}, { defaultName: 'a.csv', content: 'x' }, { defaultName: 'a.csv', content: 'x', encoding: 'base64' }, { defaultName: 'a.csv', content: 'x', encoding: 'latin1' }, { defaultName: 'a.csv', content: 'x', encoding: 5 }, { defaultName: 'a.csv', content: 'x', encoding: null }, { defaultName: 'My File (1).json', content: '' }, { defaultName: '../x', content: 'x' }, { defaultName: 'a/b', content: 'x' }, { defaultName: '', content: 'x' }, { defaultName: 'x'.repeat(100), content: 'x' }, { defaultName: 'x'.repeat(101), content: 'x' }, { defaultName: 'é.csv', content: 'x' }, { defaultName: 5, content: 'x' }, { defaultName: 'a.csv', content: 5 }, { defaultName: 'a.csv' }, { defaultName: 'a.csv', content: 'x'.repeat(50_000_001) }, { defaultName: 'a.csv', content: 'x'.repeat(50_000_000) }, { defaultName: 'a\nb', content: 'x' }];
save('p2-save', saves.map((req) => ({ req, result: run(() => v.validateSaveRequest(req)) })));
const keys = ['all', 'ALL', 'a'.repeat(64), 'A'.repeat(64), 'a'.repeat(63), 'a'.repeat(65), '', null, 5, 'g'.repeat(64), '0123456789abcdef'.repeat(4), 'a'.repeat(64) + '\n'];
save('p2-cachekeys', keys.map((key) => ({ key, result: run(() => v.validateCacheKey(key)) })));
const owners = ['gene:TP53', 'pathway:R-HSA-69541', 'analysis:abc-123', 'gene:', 'gene:a b', 'foo:bar', 'gene:' + 'x'.repeat(64), 'gene:' + 'x'.repeat(65), '', null, 5, 'gene:TP53\n', 'GENE:TP53', 'gene:é'];
save('p2-owners', owners.map((owner) => ({ owner, result: run(() => v.validateOwner(owner)) })));
const hashes = [['GET', `${R}/x`, ''], ['GET', `${R}/x`, undefined], ['POST', post, 'TP53\nBRCA1'], ['POST', post, 'é😀'], ['GET', '', ''], ['get', `${R}/x`, ''], ['POST', post, 'x'.repeat(100000)]];
save('p2-cachekey-hash', hashes.map(([m, u, b]) => ({ method: m, url: u, body: b ?? null, expected: dc.cacheKey(m, u, b) })));


// ---------- disk cache (scripted replay on a real temp folder) ----------
{
  const key = (i) => dc.cacheKey('GET', `https://reactome.org/x${i}`, '');
  const [k1, k2, k3, k4, k5, k6, k7, k8, k9] = [1, 2, 3, 4, 5, 6, 7, 8, 9].map(key);
  const missing = key(99);
  const many = Array.from({ length: 20 }, (_, i) => `gene:G${i}`);
  const ops = [
    ['write', k1, { cachedAt: 1000, status: 200, data: { a: 1 } }, { label: 'L1', kind: 'gene', owners: ['gene:TP53'] }],
    ['write', k2, { cachedAt: 2000, status: 200, data: [1, 2, { b: 'x' }] }, { label: 'L2', kind: 'pathway', owners: ['gene:TP53', 'pathway:R-HSA-1'] }],
    ['write', k3, { cachedAt: 3000, status: 200, data: 'plain text <b>&</b>' }, { label: null, kind: 'shared', owners: [] }],
    ['write', k4, { cachedAt: 4000, status: 200, data: null }, null],
    ['write', k5, { cachedAt: 5000, status: 200, data: { t: 'é😀 \u2028' } }, { label: 'unicode', kind: 'gene', owners: ['gene:ATM'] }],
    ['write', k6, { cachedAt: 6000, status: 200, data: { many: true } }, { label: 'many owners', kind: 'gene', owners: many }],
    ['write', k1, { cachedAt: 7000, status: 200, data: { a: 2, longer: 'value' } }, { label: 'L1 again', kind: 'gene', owners: ['gene:BRCA1'] }],
    ['read', k1], ['read', missing], ['readMeta', k2], ['readMeta', missing],
    ['setPinned', 'gene:TP53', true], ['setPinned', 'gene:TP53', true], ['setPinned', 'pathway:R-HSA-1', true], ['isPinned', ['gene:TP53']], ['isPinned', []], ['isPinned', ['nope']], ['isPinned', ['nope', 'pathway:R-HSA-1']],
    ['addOwners', k1, ['gene:ATM']], ['addOwners', k1, ['gene:ATM']], ['addOwners', missing, ['gene:A']], ['addOwners', k6, ['gene:EXTRA']],
    ['write', k9, { cachedAt: 5500, status: 200, data: { shared: true } }, { label: 'Shared with owner', kind: 'shared', owners: ['gene:SHARED', 'gene:OTHER'] }],
    ['list'],
    ['removeOwner', 'gene:SHARED'], ['removeOwner', 'gene:OTHER'], ['delete', k9],
    ['removeOwner', 'gene:TP53'], ['removeOwner', 'gene:BRCA1'], ['removeOwner', 'gene:ATM'], ['removeOwner', 'pathway:R-HSA-1'], ['removeOwner', 'gene:NOBODY'], ['isPinned', ['gene:TP53', 'pathway:R-HSA-1']],
    ['list'], ['delete', k4], ['delete', k4], ['delete', missing],
    ['rawWrite', `${k7}.json`, '{"cachedAt": 5, "status": 200, "data": 1}'], ['rawWrite', `${k8}.json`, 'not json'], ['rawWrite', `${k8}.meta`, '{bad'], ['rawWrite', `${k9}.json`, '{"status":200}'], ['rawWrite', `${k9}.meta`, '{"label":"No time","kind":"gene","cachedAt":9000,"bytes":14,"owners":["gene:Z"]}'],
    ['rawWrite', 'unrelated.txt', 'keep me'], ['rawWrite', `${key(50)}.json.123.tmp`, 'tmp'],
    ['read', k7], ['read', k8], ['read', k9], ['readMeta', k8], ['readMeta', k9], ['list'], ['removeOwner', 'gene:Z'],
    ['rawWrite', 'pins.state', 'garbage'], ['reopen'], ['isPinned', ['gene:TP53']], ['setPinned', 'gene:NEW', true], ['reopen'], ['isPinned', ['gene:NEW']],
    ['rawWrite', 'pins.state', '["gene:A","gene:A","gene:B"]'], ['reopen'], ['isPinned', ['gene:A']], ['setPinned', 'gene:A', false], ['reopen'], ['isPinned', ['gene:A']], ['isPinned', ['gene:B']],
    ['clear'], ['list'], ['clear'],
    ['reopenAt', 'does-not-exist'], ['list'], ['removeOwner', 'gene:A'], ['clear'], ['isPinned', ['gene:A']],
  ];
  const tmpRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'ps-cache-'));
  let dir = path.join(tmpRoot, 'cache');
  let cache = new dc.DiskCache(dir);
  const snapshot = () => {
    const state = {};
    for (const name of fs.existsSync(dir) ? fs.readdirSync(dir).sort() : []) {
      if (name.endsWith('.tmp')) continue;
      const text = fs.readFileSync(path.join(dir, name), 'utf8');
      try { state[name] = { json: JSON.parse(text) }; } catch { state[name] = { text }; }
    }
    return state;
  };
  const steps = [];
  for (const op of ops) {
    const [name, ...a] = op;
    let result = null;
    let error = null;
    try {
      switch (name) {
        case 'write': await cache.write(a[0], a[1], a[2] ?? undefined); break;
        case 'read': result = await cache.read(a[0]); break;
        case 'readMeta': result = await cache.readMeta(a[0]); break;
        case 'setPinned': await cache.setPinned(a[0], a[1]); break;
        case 'isPinned': result = await cache.isPinned(a[0]); break;
        case 'addOwners': await cache.addOwners(a[0], a[1]); break;
        case 'removeOwner': result = await cache.removeOwner(a[0]); break;
        case 'list': result = await cache.list(); break;
        case 'delete': result = await cache.delete(a[0]); break;
        case 'clear': result = await cache.clear(); break;
        case 'rawWrite': fs.mkdirSync(dir, { recursive: true }); fs.writeFileSync(path.join(dir, a[0]), a[1]); break;
        case 'reopen': cache = new dc.DiskCache(dir); break;
        case 'reopenAt': dir = path.join(tmpRoot, a[0]); cache = new dc.DiskCache(dir); break;
        default: throw new Error(`unknown op ${name}`);
      }
    } catch (e) { error = e.message; }
    // The list order for entries without a description depends on file times, so those entries are compared by key only.
    steps.push({ op, result, error, state: snapshot() });
  }
  fs.rmSync(tmpRoot, { recursive: true, force: true });
  save('p2-diskcache', { ops, steps });
}
console.log('phase 2 vectors written');

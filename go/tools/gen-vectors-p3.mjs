// Phase 3 vectors: runs the ORIGINAL API clients (src/core/reactome*.js, geneInfo.js) through the ORIGINAL main-process pipeline
// (validate.js + remoteFetch.js + diskCache.js) against REAL recorded responses (tests/fixtures), and records every result,
// every error and every request made. The Go clients must reproduce all of it.  Run from the repo root:
//   node go/tools/gen-vectors-p3.mjs
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.join(here, '..', '..');
const out = path.join(here, '..', 'testdata', 'vectors');
const imp = (rel) => import(pathToFileURL(path.join(root, rel)).href);
const { validateFetchRequest } = await imp('electron/validate.js');
const { performFetch, RateLimiter } = await imp('electron/remoteFetch.js');
const { DiskCache } = await imp('electron/diskCache.js');
const content = await imp('src/core/reactomeContent.js');
const analysis = await imp('src/core/reactomeAnalysis.js');
const geneInfo = await imp('src/core/geneInfo.js');
const { cache: rendererCache } = await imp('src/core/http.js');
const hier = await imp('src/core/hierarchy.js');

const save = (name, data) => fs.writeFileSync(path.join(out, `${name}.json`), JSON.stringify(data));
const FIXED_NOW = '2026-12-01T12:00:00.000Z';
const RealDate = Date;
globalThis.Date = class extends RealDate {
  constructor(...a) { if (a.length) super(...a); else super(FIXED_NOW); }
  static now() { return new RealDate(FIXED_NOW).getTime(); }
};

const fx = (name) => JSON.parse(fs.readFileSync(path.join(root, 'tests', 'fixtures', `${name}.json`), 'utf8')).data;
const C = 'https://reactome.org/ContentService';
const A = 'https://reactome.org/AnalysisService';
const enc = encodeURIComponent;

// ---------- bodies and routes ----------
const bodies = {};
const addBody = (name, value) => { bodies[name] = typeof value === 'string' ? value : JSON.stringify(value); return name; };
const route = (method, url, body, { status = 200, type = 'application/json' } = {}) => ({ method, url, body, status, type });

const result = fx('analysis-result');
const TOKEN = decodeURIComponent(result.summary.token);
const resultsUrl = (page, { disease = true, min, max, token = TOKEN } = {}) => {
  const q = new URLSearchParams({ pageSize: '500', page: String(page), sortBy: 'ENTITIES_FDR', order: 'ASC', resource: 'TOTAL', species: '9606', pValue: '1', includeDisease: String(disease) });
  if (min !== undefined) q.set('min', String(min));
  if (max !== undefined) q.set('max', String(max));
  return `${A}/token/${enc(token)}?${q}`;
};
const submitUrl = (projection = true, interactors = false) => `${A}/${projection ? 'identifiers/projection' : 'identifiers/'}?${new URLSearchParams({ interactors: String(interactors), pageSize: '1', page: '1', sortBy: 'ENTITIES_FDR', order: 'ASC', resource: 'TOTAL', species: '9606' })}`;
const notFoundUrl = (page, token = TOKEN) => `${A}/token/${enc(token)}/notFound?pageSize=500&page=${page}`;
const stdAnalysisRoutes = () => [
  route('POST', submitUrl(), addBody('analysis-result', result)),
  route('GET', resultsUrl(1), addBody('analysis-result', result)),
  route('GET', notFoundUrl(1), addBody('analysis-notfound', fx('analysis-notfound'))),
  route('GET', `${C}/data/database/info`, addBody('database-info', fx('database-info'))),
];

// A synthetic multi-page result built from real rows (stIds and names changed), used only to exercise paging.
const synthRows = (from, count) => Array.from({ length: count }, (_, i) => {
  const base = result.pathways[(from + i) % result.pathways.length];
  const n = from + i;
  return { stId: `R-HSA-${900000 + n}`, name: `Synthetic pathway ${n}`, entities: { ...base.entities, found: 1 + (n % 7), total: 50 + (n % 90), fdr: Math.min(1, (n + 1) / 2000), pValue: Math.min(1, (n + 1) / 3000) } };
});
const pagedRoutes = () => [
  route('POST', submitUrl(), addBody('analysis-result', result)),
  route('GET', resultsUrl(1), addBody('synth-page-1', { pathwaysFound: 1120, pathways: synthRows(0, 500) })),
  route('GET', resultsUrl(2), addBody('synth-page-2', { pathwaysFound: 1120, pathways: synthRows(500, 500) })),
  route('GET', resultsUrl(3), addBody('synth-page-3', { pathwaysFound: 1120, pathways: synthRows(1000, 120) })),
  route('GET', notFoundUrl(1), addBody('synth-nf-1', Array.from({ length: 500 }, (_, i) => ({ id: `U${i}` })))),
  route('GET', notFoundUrl(2), addBody('synth-nf-2', Array.from({ length: 37 }, (_, i) => ({ id: `V${i}` })))),
  route('GET', `${C}/data/database/info`, addBody('database-info', fx('database-info'))),
];

const svgBody = '<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>'; // synthetic: only its "<svg" shape matters
const search = (q) => `${C}/search/query?query=${enc(q)}&species=${enc('Homo sapiens')}&types=Protein&cluster=true`;
const P = 'R-HSA-69541';

const scenarios = [
  { name: 'gene search', routes: [route('GET', search('TP53'), addBody('search-TP53', fx('search-TP53'))), route('GET', search('HER2'), addBody('search-HER2-alias', fx('search-HER2-alias'))), route('GET', search('p53'), addBody('search-p53-ambiguous', fx('search-p53-ambiguous'))), route('GET', search('tp53'), addBody('search-TP53', fx('search-TP53'))), route('GET', search('NOSUCH'), '{}', { status: 404 }), route('GET', search('EMPTY'), addBody('search-empty', { results: [] })), route('GET', search('WEIRD'), addBody('search-weird', { results: [{ entries: [{ databaseName: 'UniProt', referenceIdentifier: 5, referenceName: 'x' }, { databaseName: 'UniProt', referenceIdentifier: 'P11111', referenceName: '<b>WEIRD</b>&amp;co', stId: 'R-HSA-1' }, { databaseName: 'Other', referenceIdentifier: 'P2', referenceName: 'WEIRD' }] }] })), route('GET', search('BOOM'), '{}', { status: 500 }), route('GET', search('MANY'), addBody('search-many', { results: [{ entries: Array.from({ length: 12 }, (_, i) => ({ stId: `R-HSA-${1000 + i}`, databaseName: 'UniProt', referenceIdentifier: 'P12345', referenceName: 'MANY' })) }, { entries: [{ stId: 'R-HSA-2000', databaseName: 'UniProt', referenceIdentifier: 'P99999', referenceName: 'OTHER' }] }] }))],
    calls: [['searchGene', 'TP53'], ['searchGene', '  tp53  '], ['searchGene', 'HER2'], ['searchGene', 'p53'], ['searchGene', 'NOSUCH'], ['searchGene', 'EMPTY'], ['searchGene', 'WEIRD'], ['searchGene', 'bad symbol!'], ['searchGene', ''], ['searchGene', 'a'.repeat(31)], ['searchGene', 'BOOM'], ['searchGene', 'MANY']] },
  { name: 'pathways of a gene', routes: [route('GET', `${C}/data/mapping/UniProt/P04637/pathways?species=9606`, addBody('mapping-P04637', fx('mapping-P04637-pathways'))), route('GET', `${C}/data/mapping/UniProt/Q00000/pathways?species=9606`, '{}', { status: 404 }), route('GET', `${C}/data/mapping/UniProt/Q11111/pathways?species=9606`, addBody('obj', { not: 'an array' }))],
    calls: [['getLowestPathwaysForGene', 'P04637'], ['getLowestPathwaysForGene', 'Q00000'], ['getLowestPathwaysForGene', 'bad!'], ['getLowestPathwaysForGene', 'ab']] },
  { name: 'pathway details and participants', routes: [route('GET', `${C}/data/query/${P}`, addBody('pathway', fx('pathway-R-HSA-69541'))), route('GET', `${C}/data/query/R-HSA-1`, '{}', { status: 404 }), route('GET', `${C}/data/query/R-HSA-2`, addBody('pathway-odd', { stId: 'R-HSA-2', displayName: '<i>Two</i> summations', summation: [{ text: '<p>First</p>' }, { text: '' }, { text: 'Second &amp; more' }], hasEvent: [{ stId: 'R-HSA-3', displayName: 'Sub', schemaClass: 'Pathway' }, { stId: 'R-HSA-4', displayName: 'Rx', schemaClass: 'Reaction' }, { stId: 'R-HSA-5', displayName: 'Top', schemaClass: 'TopLevelPathway' }], literatureReference: [{ title: 'T', journal: 'J', year: 2020, pubMedIdentifier: 123 }, { displayName: 'D only' }, { title: 5, year: 'x', pubMedIdentifier: 1.5 }], speciesName: 'Homo sapiens', releaseDate: '2026-01-01', hasDiagram: true })), route('GET', `${C}/data/participants/${P}/referenceEntities`, addBody('participants', fx('participants-R-HSA-69541'))), route('GET', `${C}/data/participants/R-HSA-1/referenceEntities`, addBody('participants-weird', [{ databaseName: 'UniProt', identifier: 'P1', name: ['G1'], description: ['recommendedName: Some protein ecNumber 1.2.3.4'] }, { databaseName: 'UniProt', identifier: 'P1', name: ['DUP'] }, { databaseName: 'ChEBI', identifier: 'CHEBI:1', name: ['water'], moleculeType: 'SmallMolecule' }, { identifier: 'X' }, { databaseName: 'UniProt', identifier: 'P2', name: [], description: 'recommendedName: Plain name' }, { databaseName: 'UniProt', identifier: 'P3', name: ['G3'], description: 5 }]))],
    calls: [['getPathwayDetails', P], ['getPathwayDetails', 'R-HSA-2'], ['getPathwayDetails', 'R-HSA-1'], ['getPathwayDetails', 'bad'], ['getParticipants', P], ['getParticipants', 'R-HSA-1'], ['getParticipants', 'x']] },
  { name: 'hierarchy, diagram, interactors, release', routes: [route('GET', `${C}/data/eventsHierarchy/9606`, addBody('hierarchy', fx('hierarchy-subset'))), route('GET', `${C}/exporter/diagram/${P}.svg`, addBody('svg', svgBody), { type: 'image/svg+xml' }), route('GET', `${C}/exporter/diagram/${P}.svg?token=${enc(TOKEN)}&resource=TOTAL`, addBody('svg', svgBody), { type: 'image/svg+xml' }), route('GET', `${C}/exporter/diagram/R-HSA-2.svg`, addBody('notsvg', 'plain text', ), { type: 'text/plain' }), route('GET', `${C}/interactors/static/molecule/P38398/summary`, addBody('int-summary', fx('interactors-summary-P38398'))), route('GET', `${C}/interactors/static/molecule/P38398/details?pageSize=5&page=1`, addBody('int-details', fx('interactors-P38398'))), route('GET', `${C}/interactors/static/molecule/P38398/details?pageSize=25&page=1`, addBody('int-details', fx('interactors-P38398'))), route('GET', `${C}/interactors/static/molecule/Q00000/summary`, '{}', { status: 404 }), route('GET', `${C}/interactors/static/molecule/Q00000/details?pageSize=25&page=1`, '{}', { status: 404 }), route('GET', `${C}/data/database/info`, addBody('database-info', fx('database-info')))],
    calls: [['getHierarchy'], ['getDiagramSvg', P], ['getDiagramSvg', P, { token: TOKEN }], ['getDiagramSvg', 'R-HSA-2'], ['getDiagramSvg', 'bad'], ['getInteractors', 'P38398', { pageSize: 5 }], ['getInteractors', 'P38398'], ['getInteractors', 'Q00000'], ['getInteractors', 'x'], ['getDatabaseInfo']] },
  { name: 'release info edge cases', routes: [route('GET', `${C}/data/database/info`, addBody('info-odd', { releaseNumber: '97', releaseDate: 5 }))], calls: [['getDatabaseInfo']] },
  { name: 'release info missing', routes: [route('GET', `${C}/data/database/info`, '{}', { status: 500 })], calls: [['getDatabaseInfo']] },
  { name: 'example gene list', routes: [route('GET', `${C}/data/query/${P}`, addBody('pathway', fx('pathway-R-HSA-69541'))), route('GET', `${C}/data/participants/${P}/referenceEntities`, addBody('participants', fx('participants-R-HSA-69541'))), route('GET', `${C}/data/database/info`, addBody('database-info', fx('database-info')))], calls: [['getExampleGeneList', P]] },
  { name: 'example gene list without release info', routes: [route('GET', `${C}/data/query/${P}`, addBody('pathway', fx('pathway-R-HSA-69541'))), route('GET', `${C}/data/participants/${P}/referenceEntities`, addBody('participants', fx('participants-R-HSA-69541'))), route('GET', `${C}/data/database/info`, '{}', { status: 404 })], calls: [['getExampleGeneList', P]] },
  { name: 'uniprot and clinvar', routes: [route('GET', 'https://rest.uniprot.org/uniprotkb/P04637?fields=accession,gene_primary,protein_name&format=json', addBody('uniprot', fx('uniprot-P04637'))), route('GET', 'https://rest.uniprot.org/uniprotkb/P99999?fields=accession,gene_primary,protein_name&format=json', addBody('uniprot-submission', { primaryAccession: 'P99999', proteinDescription: { submissionNames: [{ fullName: { value: 'Submitted name' } }] } })), route('GET', 'https://rest.uniprot.org/uniprotkb/Q00000?fields=accession,gene_primary,protein_name&format=json', '{}'), route('GET', 'https://rest.uniprot.org/uniprotkb/Q11111?fields=accession,gene_primary,protein_name&format=json', '{}', { status: 404 }),
    route('GET', `https://eutils.ncbi.nlm.nih.gov/entrez/eutils/esearch.fcgi?db=clinvar&term=${enc('TP53[gene] AND "clinsig pathogenic"[Properties]')}&retmode=json&retmax=0`, addBody('clinvar', fx('clinvar-TP53-pathogenic-count'))), route('GET', `https://eutils.ncbi.nlm.nih.gov/entrez/eutils/esearch.fcgi?db=clinvar&term=${enc('NOPE[gene] AND "clinsig pathogenic"[Properties]')}&retmode=json&retmax=0`, addBody('clinvar-bad', { esearchresult: { count: 'many' } })), route('GET', `https://eutils.ncbi.nlm.nih.gov/entrez/eutils/esearch.fcgi?db=clinvar&term=${enc('NEG[gene] AND "clinsig pathogenic"[Properties]')}&retmode=json&retmax=0`, addBody('clinvar-neg', { esearchresult: { count: '-1' } })), route('GET', `https://eutils.ncbi.nlm.nih.gov/entrez/eutils/esearch.fcgi?db=clinvar&term=${enc('ZERO[gene] AND "clinsig pathogenic"[Properties]')}&retmode=json&retmax=0`, addBody('clinvar-zero', { esearchresult: { count: '0' } }))],
    calls: [['getProteinInfo', 'P04637'], ['getProteinInfo', 'P99999'], ['getProteinInfo', 'Q00000'], ['getProteinInfo', 'Q11111'], ['getProteinInfo', 'x'], ['getClinvarPathogenicCount', 'TP53'], ['getClinvarPathogenicCount', 'NOPE'], ['getClinvarPathogenicCount', 'NEG'], ['getClinvarPathogenicCount', 'ZERO'], ['getClinvarPathogenicCount', 'bad symbol']] },
  { name: 'analysis steps', routes: [...stdAnalysisRoutes(), route('GET', `${A}/token/${enc(TOKEN)}/found/entities/${result.pathways[0].stId}`, addBody('analysis-found', fx('analysis-found-entities'))), route('GET', `${A}/token/${enc(TOKEN)}/found/entities/R-HSA-404`, '{}', { status: 404 })],
    calls: [['submitAnalysis', ['TP53', 'BRCA1'], {}], ['submitAnalysis', ['TP53'], { projectToHuman: false, includeInteractors: true }], ['fetchAllResults', TOKEN, {}], ['fetchAllResults', 'bad token!', {}], ['fetchUnmapped', TOKEN], ['fetchFoundDetails', TOKEN, result.pathways[0].stId], ['fetchFoundDetails', TOKEN, 'R-HSA-404'], ['fetchFoundDetails', 'bad token!', 'R-HSA-1'], ['fetchFoundIdentifiers', TOKEN, result.pathways[0].stId]] },
  { name: 'full analysis run', routes: stdAnalysisRoutes(), calls: [['runAnalysis', ['TP53', 'BRCA1', 'EGFR', 'MTOR', 'ATM', 'CHEK2', 'KRAS', 'NOTAGENE', 'her2'], {}]] },
  { name: 'full analysis run with filters', routes: [route('POST', submitUrl(false, true), addBody('analysis-result', result)), route('GET', resultsUrl(1, { disease: false, min: 10, max: 300 }), addBody('analysis-result', result)), route('GET', notFoundUrl(1), addBody('analysis-notfound', fx('analysis-notfound'))), route('GET', `${C}/data/database/info`, '{}', { status: 404 })], calls: [['runAnalysis', ['TP53', 'KRAS'], { projectToHuman: false, includeInteractors: true, includeDisease: false, minSize: 10, maxSize: 300 }]] },
  { name: 'analysis paging', routes: pagedRoutes(), calls: [['runAnalysis', ['A', 'B'], {}]] },
  { name: 'analysis submit failures', routes: [route('POST', submitUrl(), addBody('no-token', { summary: {} })), route('GET', `${C}/data/database/info`, '{}')], calls: [['runAnalysis', ['A'], {}]] },
  { name: 'analysis expired token', routes: [route('POST', submitUrl(), addBody('analysis-result', result)), route('GET', resultsUrl(1), '{}', { status: 404 }), route('GET', notFoundUrl(1), addBody('analysis-notfound', fx('analysis-notfound'))), route('GET', `${C}/data/database/info`, addBody('database-info', fx('database-info')))], calls: [['runAnalysis', ['A'], {}]] },
  { name: 'refresh: token alive', routes: [route('GET', `${A}/token/${enc(TOKEN)}?pageSize=1&page=1&species=9606`, addBody('analysis-result', result))], calls: [['refreshSessionIfExpired', 'session']] },
  { name: 'refresh: token expired triggers re-run', routes: [route('GET', `${A}/token/${enc(TOKEN)}?pageSize=1&page=1&species=9606`, '{}', { status: 404 }), ...stdAnalysisRoutes()], calls: [['refreshSessionIfExpired', 'session']] },
  { name: 'refresh: malformed token triggers re-run', routes: stdAnalysisRoutes(), calls: [['refreshSessionIfExpired', 'session-badtoken']] },
  { name: 'refresh: offline keeps stored rows', routes: [], calls: [['refreshSessionIfExpired', 'session']] },
  { name: 'refresh: server error is reported', routes: [route('GET', `${A}/token/${enc(TOKEN)}?pageSize=1&page=1&species=9606`, '{}', { status: 502 })], calls: [['refreshSessionIfExpired', 'session']] },
];

const storedSession = {
  id: 'stored-session', createdAt: '2026-01-01T00:00:00.000Z', inputIdentifiers: ['TP53', 'BRCA1'], unmappedIdentifiers: [], parameters: { projectToHuman: true, includeInteractors: false, includeDisease: true, minSize: null, maxSize: null },
  reactomeToken: TOKEN, rows: [], dataVersion: '97', backgroundEntities: null, pathwaysTested: null,
};
const sessions = { session: storedSession, 'session-badtoken': { ...storedSession, reactomeToken: 'not a token!' } };

// ---------- run one scenario through the original JS stack ----------
const errView = (e) => ({ name: e.name, message: e.message, kind: e.kind ?? null, status: e.status ?? null });
const plain = (v) => (v === undefined ? null : JSON.parse(JSON.stringify(v)));
async function runScenario(sc) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'ps-p3-'));
  const cache = new DiskCache(path.join(dir, 'cache'));
  const limiter = new RateLimiter({ 'reactome.org': 0, 'rest.uniprot.org': 0, 'eutils.ncbi.nlm.nih.gov': 0 });
  const table = new Map(sc.routes.map((r) => [`${r.method} ${r.url}`, r]));
  const requests = [];
  const fetchImpl = async (url, init) => {
    const key = `${init.method} ${url}`;
    requests.push({ method: init.method, url, body: init.body ?? null });
    const r = table.get(key);
    if (!r) throw new TypeError('fetch failed');
    return new Response(r.body === '{}' && r.status !== 200 ? '{}' : bodies[r.body] ?? r.body, { status: r.status, headers: { 'content-type': r.type } });
  };
  globalThis.window = { api: { fetchJson: async (url, options) => { try { return await performFetch(validateFetchRequest(url, options), { cache, limiter, fetchImpl }); } catch (e) { return { ok: false, error: e.message, code: e.code ?? 'internal' }; } } } };
  rendererCache.clear();
  const results = [];
  for (const [fn, ...args] of sc.calls) {
    let result;
    try {
      let v;
      const options = { sessionId: 'fixed-session-id' };
      switch (fn) {
        case 'searchGene': v = await content.searchGene(args[0]); break;
        case 'getLowestPathwaysForGene': v = await content.getLowestPathwaysForGene(args[0]); break;
        case 'getPathwayDetails': v = await content.getPathwayDetails(args[0]); break;
        case 'getParticipants': v = await content.getParticipants(args[0]); break;
        case 'getHierarchy': { const h = await content.getHierarchy(); v = { nodes: [...h.nodes.values()], topLevelStIds: h.topLevelStIds }; break; }
        case 'getDiagramSvg': v = await content.getDiagramSvg(args[0], args[1] ?? {}); break;
        case 'getInteractors': v = await content.getInteractors(args[0], args[1] ?? {}); break;
        case 'getDatabaseInfo': { const r = await content.getDatabaseInfo(); v = { ...r, cachedAt: r.cachedAt }; break; }
        case 'getExampleGeneList': v = await content.getExampleGeneList(args[0]); break;
        case 'getProteinInfo': v = await geneInfo.getProteinInfo(args[0]); break;
        case 'getClinvarPathogenicCount': v = await geneInfo.getClinvarPathogenicCount(args[0]); break;
        case 'submitAnalysis': { const r = await analysis.submitAnalysis(args[0], { ...analysis.DEFAULT_PARAMETERS, ...args[1] }); v = { token: r.summary.token, pathwaysFound: r.pathwaysFound ?? null }; break; }
        case 'fetchAllResults': v = await analysis.fetchAllResults(args[0], { ...analysis.DEFAULT_PARAMETERS, ...args[1] }); break;
        case 'fetchUnmapped': v = await analysis.fetchUnmapped(args[0]); break;
        case 'fetchFoundDetails': v = await analysis.fetchFoundDetails(args[0], args[1]); break;
        case 'fetchFoundIdentifiers': v = await analysis.fetchFoundIdentifiers(args[0], args[1]); break;
        case 'runAnalysis': v = await analysis.runAnalysis(args[0], { ...analysis.DEFAULT_PARAMETERS, ...args[1] }, options); break;
        case 'refreshSessionIfExpired': v = await analysis.refreshSessionIfExpired(sessions[args[0]]); break;
        default: throw new Error(`unknown call ${fn}`);
      }
      result = { ok: true, value: plain(v) };
    } catch (e) { result = { ok: false, error: errView(e) }; }
    results.push({ call: [fn, ...args], ...result });
  }
  fs.rmSync(dir, { recursive: true, force: true });
  return { name: sc.name, routes: sc.routes, calls: sc.calls, results, requests: requests.map((r) => ({ ...r })).sort((a, b) => (a.method + a.url).localeCompare(b.method + b.url)) };
}

const done = [];
for (const sc of scenarios) { done.push(await runScenario(sc)); console.log('scenario', sc.name, done.at(-1).requests.length, 'requests'); }
fs.writeFileSync(path.join(out, 'p3-scenarios.json'), JSON.stringify({ bodies, sessions, scenarios: done, fixedNow: FIXED_NOW }));

// ---------- text helpers ----------
{
  const html = ['plain', '<b>bold</b> text', 'a<br>b<br/>c<BR />d', '<p>one</p><p>two</p>', 'x &amp; y &lt; z &gt; w &quot;q&quot; &#39;s&#39; &nbsp;n &apos;a&apos;', '&amp;amp; &unknown; &AMP;', 'tab\t\tand  spaces   here', 'lines\n\n\n\nmany\n\n\n', '  padded  ', '', '<span class="x">hi</span><a href="y">link</a>', 'a < b and c > d', '<unclosed', 'x<br\t/>y', 'x<br\u00a0>y', '\u00a0 nbsp trim \u2003', 'é <i>ü</i> 😀', '<script>alert(1)</script>ok', 'a<br>\n\n\n<br>b'];
  save('p3-text', {
    stripHtml: html.map((input) => ({ input, expected: content.stripHtml(input) })),
    symbols: ['TP53', ' tp53 ', 'a b', '', 'A'.repeat(30), 'A'.repeat(31), 'HLA-A', '-x', 'x@y', 'é', 'a\u00a0'].map((input) => ({ input, expected: content.isValidSymbolInput(input) })),
    proteinName: [['recommendedName: Cellular tumor antigen p53'], 'recommendedName: Serine-protein kinase ATM ecNumber 2.7.11.1', 'recommendedName: X alternativeName: Y', 'recommendedName:  Spaced   name  shortName: Z', 'recommendedName: A includes: B', 'recommendedName: A contains: B', 'RECOMMENDEDNAME: Upper', 'no pattern here', 'recommendedName:', 'recommendedName: Line one\nrecommendedName: line two', '', 5, null, [], [5], 'x recommendedName: Mid'].map((input) => ({ input, expected: content.proteinNameFromDescription(input) })),
    background: [null, {}, { total: 1575, ratio: 0.0967741935483871 }, { total: 0, ratio: 1 }, { total: 10, ratio: 0 }, { total: 10, ratio: 0.3 }, { total: 100, ratio: 0.0033 }, { total: -5, ratio: 0.5 }, { total: 'x', ratio: 1 }, { total: 7, ratio: 1e-320 }].map((input) => ({ input, expected: analysis.deriveBackgroundSize(input) })),
    tokens: ['MjAyNjExMDQwMzQ0MzBfNTM4NQ==', 'abc', 'abcdefgh', 'abcdefgh=', 'abcdefgh==', 'abcdefgh===', 'abc+/defg', 'abc def gh', 'a'.repeat(100), 'a'.repeat(101), '', null, 5].map((input) => ({ input, expected: analysis.isWellFormedToken(input) })),
    mapping: [{ inputIdentifiers: ['a', 'b', 'c'], unmappedIdentifiers: ['c'] }, { inputIdentifiers: [], unmappedIdentifiers: [] }, { inputIdentifiers: ['a'], unmappedIdentifiers: ['x', 'y'] }].map((input) => ({ input, expected: analysis.summarizeMapping(input) })),
    rows: result.pathways.map((p) => ({ input: p, expected: analysis.toEnrichmentRow(p) })),
    uri: ['plain', 'a b', 'TP53[gene] AND "clinsig pathogenic"[Properties]', "x!y~z*q'(w)", 'é😀', '%', 'a/b?c=d&e', '+', 'AZaz09-_.', '\u0000', '\n'].map((input) => ({ input, encoded: encodeURIComponent(input), form: new URLSearchParams({ k: input }).toString().slice(2) })),
    decode: ['plain', '%41%42', 'a%20b', '%C3%A9', '%F0%9F%98%80', '%', '%4', '%zz', '%C3', '%FF', 'MjAyNjExMDQwMzQ0MzBfNTM4NQ%3D%3D', '%25', ''].map((input) => { try { return { input, ok: true, expected: decodeURIComponent(input) }; } catch { return { input, ok: false }; } }),
  });
}
console.log('phase 3 vectors written');
process.exit(0);

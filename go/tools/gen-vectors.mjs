// Generates go/testdata/vectors/*.json by running the ORIGINAL JavaScript modules on many inputs.
// The Go tests must reproduce these outputs exactly. Run from the repo root:  node go/tools/gen-vectors.mjs
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.join(here, '..', '..');
const out = path.join(here, '..', 'testdata', 'vectors');
fs.mkdirSync(out, { recursive: true });
const core = (name) => import(pathToFileURL(path.join(root, 'src', 'core', `${name}.js`)).href);
const save = (name, data) => fs.writeFileSync(path.join(out, `${name}.json`), JSON.stringify(data));

// Small deterministic random generator so the vectors are reproducible.
let seed = 12345;
const rnd = () => ((seed = (seed * 1664525 + 1013904223) % 4294967296) / 4294967296);
const pick = (a) => a[Math.floor(rnd() * a.length)];

const stats = await core('stats');
const summary = await core('summary');
const links = await core('links');
const describe = await core('describe');
const geneList = await core('geneList');
const network = await core('network');
const exp = await core('export');
const hier = await core('hierarchy');
const lib = await core('library');

// ---------- stats ----------
{
  const ps = [0, 1e-300, 1e-20, 1e-16, 9.9e-16, 1e-15, 1.0000001e-15, 5e-10, 1.234e-5, 9.99e-4, 0.001, 0.00125, 0.00999, 0.01, 0.0125, 0.0996, 0.09995, 0.1, 0.125, 0.135, 0.5, 0.995, 0.9995, 0.99999, 1, 1.0000001, 2, -1];
  for (let i = 0; i < 400; i += 1) ps.push(10 ** (-16 + rnd() * 16));
  for (let i = 0; i < 100; i += 1) ps.push(Math.round(rnd() * 1000) / 1000);
  const pairs = [[7, 86], [0, 10], [10, 10], [1, 3], [2, 3], [5, 0], [-1, 5], [1, 8], [3, 8], [1, 16], [48, 50], [49, 50], [1, 1000], [999, 1000]];
  for (let i = 0; i < 100; i += 1) pairs.push([Math.floor(rnd() * 200), Math.floor(rnd() * 400) + 1]);
  save('stats', {
    pvalues: ps.map((p) => ({ p, fmt: stats.formatPValue(p), neg: stats.negLog10(p), bucket: stats.significanceBucket(p) })),
    pairs: pairs.map(([a, b]) => ({ a, b, ratio: stats.foundRatio(a, b), found: stats.formatFoundTotal(a, b), share: stats.formatShare(a, b) })),
    legend: stats.SIGNIFICANCE_LEGEND,
  });
}

// ---------- rows (shared by network, summary, export) ----------
const names = ['Cell Cycle', 'cell cycle checkpoints', 'Apoptosis', 'apoptosis', 'Signal Transduction', 'DNA Repair', 'Äpfel pathway', 'Zeta', 'zeta 2', 'p53-Dependent G1 DNA Damage Response', 'TP53 Regulates Transcription of Cell Death Genes', 'Mitotic G1 phase and G1/S transition', 'Gene expression (Transcription)', '  odd name', 'Name_with_underscore', 'Ünder', 'Beta-catenin', 'beta catenin'];
function makeRows(n, withGenes = true) {
  const genes = ['TP53', 'BRCA1', 'BRCA2', 'ATM', 'MDM2', 'CDKN1A', 'Egfr', 'egfr', 'KRAS', 'PTEN', 'RB1', 'MYC'];
  const rows = [];
  for (let i = 0; i < n; i += 1) {
    const fdr = pick([1e-16, 1e-16, 1e-9, 0.0004, 0.002, 0.03, 0.2, 0.9, 1e-16]);
    const found = Math.floor(rnd() * 30);
    const total = found + Math.floor(rnd() * 200) + 1;
    const g = withGenes && rnd() > 0.2 ? Array.from({ length: Math.min(found, 8) }, () => pick(genes)) : null;
    rows.push({ stId: `R-HSA-${100 + i}`, name: pick(names), entitiesFound: found, entitiesTotal: total, ratio: found / total, pValue: fdr / 2, fdr, significance: stats.significanceBucket(fdr) ?? 'none', foundIdentifiers: g });
  }
  return rows;
}
const rowSets = [makeRows(0), makeRows(1), makeRows(5), makeRows(12), makeRows(40), makeRows(25, false)];
// Rows that tie on everything but the name, to exercise locale ordering.
rowSets.push(names.map((name, i) => ({ stId: `R-HSA-${900 + i}`, name, entitiesFound: 3, entitiesTotal: 9, ratio: 1 / 3, pValue: 1e-16, fdr: 1e-16, significance: 'strong', foundIdentifiers: ['A', 'b', 'a'] })));

save('network', rowSets.flatMap((rows) => [3, 10, 0, 100].map((topN) => ({ rows, topN, expected: network.buildNetwork(rows, { topN }) }))));
save('sortrows', rowSets.map((rows) => ({ rows, expected: [...rows].sort(stats.compareRows).map((r) => r.stId) })));

// ---------- summary ----------
{
  const cases = [];
  for (const rows of rowSets) {
    for (const [inputN, unmappedN, tested] of [[50, 2, 321], [50, 20, null], [0, 0, null], [10, 3, 5]]) {
      const session = { id: 'x', createdAt: '2026-01-01T00:00:00.000Z', inputIdentifiers: Array.from({ length: inputN }, (_, i) => `G${i}`), unmappedIdentifiers: Array.from({ length: unmappedN }, (_, i) => `U${i}`), rows, pathwaysTested: tested };
      for (const cutoff of [undefined, 0.01, 0.001, 0.2]) cases.push({ session, cutoff: cutoff ?? 0.05, expected: summary.buildInterpretation(session, cutoff === undefined ? {} : { fdrCutoff: cutoff }) });
    }
  }
  save('summary', cases);
}

// ---------- links ----------
{
  const inputs = ['TP53', 'tp53', 'HLA-A', 'a b', '', 'X'.repeat(30), 'X'.repeat(31), 'C1orf112', 'P04637', 'P0', 'R-HSA-69541', 'R-HSA-', 'R-HSA-69541.1', 'A@B', 'a/b', 'é', 'AB-CD', "x'y", 'x&y=z', 'x y'];
  save('links', inputs.map((input) => ({ input, clinvar: links.links.clinvar(input), alphafold: links.links.alphafold(input), uniprot: links.links.uniprot(input), gnomad: links.links.gnomad(input), reactomePathway: links.links.reactomePathway(input), reactomeGene: links.links.reactomeGene(input) })));
}

// ---------- describe ----------
{
  const R = 'https://reactome.org/ContentService';
  const urls = [
    ['GET', `${R}/search/query?query=TP53&species=Homo%20sapiens`], ['GET', `${R}/search/query`], ['GET', `${R}/search/query?query=${encodeURIComponent('a b&c')}`],
    ['GET', `${R}/data/mapping/UniProt/P04637/pathways`], ['GET', `${R}/interactors/static/molecule/P04637/summary`], ['GET', `${R}/interactors/static/molecule/P04637/details`],
    ['GET', `${R}/data/query/R-HSA-69541`], ['GET', `${R}/data/participants/R-HSA-69541/participatingPhysicalEntities`], ['GET', `${R}/data/eventsHierarchy/9606`],
    ['GET', 'https://reactome.org/ContentService/exporter/diagram/R-HSA-69541.svg'], ['GET', 'https://reactome.org/ContentService/exporter/diagram/R-HSA-69541.svg?token=abc'],
    ['GET', `${R}/data/database/info`], ['POST', 'https://reactome.org/AnalysisService/identifiers/projection', 'TP53\nBRCA1\n#c\n\n  \nATM\r\nMDM2'], ['POST', 'https://reactome.org/AnalysisService/identifiers/projection', 'TP53'], ['POST', 'https://reactome.org/AnalysisService/identifiers/', ''],
    ['GET', 'https://reactome.org/AnalysisService/token/MyToken123/found/entities/R-HSA-69541'], ['GET', 'https://reactome.org/AnalysisService/token/MyToken123/notFound'], ['GET', 'https://reactome.org/AnalysisService/token/MyToken123'],
    ['GET', 'https://rest.uniprot.org/uniprotkb/P04637'], ['GET', 'https://rest.uniprot.org/uniprotkb/search?q=x'],
    ['GET', 'https://eutils.ncbi.nlm.nih.gov/entrez/eutils/esearch.fcgi?db=clinvar&term=TP53%5Bgene%5D+AND+pathogenic'], ['GET', 'https://eutils.ncbi.nlm.nih.gov/entrez/eutils/esearch.fcgi?db=clinvar&term=nothing'],
    ['GET', 'https://example.com/x'], ['POST', 'https://reactome.org/other'], ['GET', 'not a url'], ['GET', ''], ['GET', `${R}/data/query/R-HSA-1\u0001\u0002`], ['GET', `https://reactome.org/search/query?query=${encodeURIComponent('x'.repeat(200))}`],
  ];
  save('describe', urls.map(([method, url, body]) => ({ method, url, body: body ?? '', expected: describe.describeRequest(method, url, body ?? '') })));
}

// ---------- geneList ----------
{
  const texts = [
    'TP53, BRCA1; ATM\nMDM2\tKRAS', 'TP53\nBRCA1\nBRCA1\ntp53', 'Gene\nTP53\nBRCA1', 'gene symbol\nTP53', 'Gene,logFC\nTP53,2.5\nBRCA1,-1.2', 'TP53\t2.5\nBRCA1\t-1.2', 'TP53,2.5\nBRCA1,-1.2',
    '# comment\nTP53\nBRCA1', '﻿TP53\nBRCA1', '"TP53", \'BRCA1\', “ATM”', 'P04637 ENSG00000141510 7157 TP53', 'ENSG00000141510.12, ENST00000269305, ENSP00000269305', 'H2BC21 H2AC6 H4C3 H1-0', 'Q9Y6K9 A0A024R161 P04637-2',
    '', '   ', Array.from({ length: 5001 }, (_, i) => `G${i}`).join('\n'), 'TP53 !!bad @@ ## $$ BRCA1', 'x y z', 'TP53\r\nBRCA1\r\n', 'TP53\rBRCA1\r', ',,;;TP53,,', '123 456 TP53', 'Entrez\n7157\n672', 'symbols;TP53;BRCA1', 'GENE_ID\nTP53', 'Ensembl gene id\nENSG00000141510', 'name\tvalue\nTP53\tx\nBRCA1\ty', 'A,B\nC,D', 'TP53\nBRCA1\n\n\n', '1.5e-3 TP53', 'a\tb\tc\n1\t2\t3\n4\t5', "'\"'", '😀 TP53', 'TP53@', 'ZNF1.2 A-B A_B', 'Uniprot\nP04637',
    'A\t1\nB\t2\nC\t3\nD\t4\nE\tx', 'A\t1\nB\t2\nC\t3\nD\tx\nE\ty', 'G1\t1\t2\nG2\t3\t4\nG3\t5\tx', 'G1\t1\t2\t3\nG2\t3\t4\t5\nG3\t5\t6\tx\nG4\t1\t1\t1\nG5\t2\t2\t2\nG6\t1\t2\t3\nG7\t1\t2\t3\nG8\t1\t2\t3\nG9\t1\t2\tz',
  ];
  for (let i = 0; i < 300; i += 1) {
    const toks = Array.from({ length: 1 + Math.floor(rnd() * 15) }, () => pick(['TP53', 'brca1', 'P04637', 'ENSG00000141510', '7157', 'x!y', 'H2BC21', 'Gene', 'MYC', '"KRAS"', '0.5', '-3', 'A@1', 'ATM', 'tp53', 'genes', 'ids']));
    texts.push(toks.join(pick(['\n', ',', ' ', ';', '\t', '\r\n', ', ', ' \n '])));
  }
  save('genelist', texts.flatMap((text) => [5000, 5].map((max) => {
    const r = geneList.parseGeneList(text, { maxIdentifiers: max });
    return { text, max, expected: { ...r, detectedTypes: Object.entries(r.detectedTypes).map(([type, count]) => ({ type, count })) } };
  })));
  save('genelist-types', ['TP53', 'P04637', 'q9y6k9', 'ENSG00000141510', 'ensg00000141510.2', '7157', '1234567890', 'H2BC21', 'a.b', '1a', 'A0A024R161', 'ENSMUSG00000059552', 'x'.repeat(40), 'O00000', 'o00000'].map((id) => ({ id, expected: geneList.detectIdentifierType(id) })));
}

// ---------- export / CSV ----------
{
  const cells = ['plain', 'a,b', 'say "hi"', 'line\nbreak', 'cr\rhere', '=SUM(A1)', '+1', '-1', '@x', '\tx', ' =x', '', null, 0, 1.5, -2, 1e-7, 1e21, 123456789.123, 0.1 + 0.2, 'é', '😀'];
  save('csvcells', cells.map((value) => ({ value, expected: exp.csvCell(value) })));
  save('csv', rowSets.map((rows) => ({ rows, expected: exp.enrichmentToCsv(rows) })));
}

// ---------- sessions ----------
{
  const rows = rowSets[3];
  const good = { id: 'sess-1', createdAt: '2026-11-04T05:46:23.123Z', inputIdentifiers: ['TP53', 'BRCA1'], unmappedIdentifiers: ['X1'], parameters: { projectToHuman: true, includeInteractors: false, includeDisease: true, minSize: null, maxSize: 500 }, reactomeToken: 'MTc2NDYyMzIzMA==', rows, dataVersion: '96', backgroundEntities: 12345, pathwaysTested: 321 };
  const file = (s, extra = {}) => JSON.stringify({ format: 'pathwayscope-session', version: 1, savedAt: '2026-11-04T05:46:23.123Z', session: s, ...extra });
  const mut = (f) => { const s = JSON.parse(JSON.stringify(good)); f(s); return s; };
  const texts = [
    file(good), exp.serializeSession(good, new Date('2026-11-04T05:46:23.123Z')), '', '{', 'null', '[]', '{}', file(good, { format: 'x' }), file(good, { version: 2 }), file(good, { version: '1' }), file(good, { version: undefined }),
    JSON.stringify({ format: 'pathwayscope-session', version: 1 }), JSON.stringify({ format: 'pathwayscope-session', version: 1, session: [] }),
    file(mut((s) => { s.id = ''; })), file(mut((s) => { s.id = 'x'.repeat(100); })), file(mut((s) => { s.createdAt = 'nope'; })), file(mut((s) => { s.createdAt = '2026-11-04'; })),
    file(mut((s) => { s.inputIdentifiers = 'x'; })), file(mut((s) => { s.inputIdentifiers = [1]; })), file(mut((s) => { s.unmappedIdentifiers = ['y'.repeat(500)]; })),
    file(mut((s) => { s.parameters = []; })), file(mut((s) => { delete s.parameters.includeDisease; })), file(mut((s) => { s.parameters.minSize = -1; })), file(mut((s) => { delete s.parameters.minSize; })), file(mut((s) => { s.parameters.maxSize = 5.0; })), file(mut((s) => { s.parameters.maxSize = 5.5; })),
    file(mut((s) => { s.reactomeToken = null; })), file(mut((s) => { s.reactomeToken = 'bad token!'; })), file(mut((s) => { delete s.reactomeToken; })), file(mut((s) => { s.dataVersion = null; })), file(mut((s) => { s.dataVersion = 5; })),
    file(mut((s) => { s.rows = 'x'; })), file(mut((s) => { s.rows = [5]; })), file(mut((s) => { s.rows[0].stId = 'bad'; })), file(mut((s) => { s.rows[0].name = 5; })), file(mut((s) => { s.rows[0].entitiesFound = -1; })), file(mut((s) => { s.rows[0].entitiesFound = 1.5; })),
    file(mut((s) => { s.rows[0].ratio = 'x'; })), file(mut((s) => { s.rows[0].significance = 'huge'; })), file(mut((s) => { s.rows[0].significance = 'weak'; s.rows[0].fdr = 1e-9; })), file(mut((s) => { s.rows[0].foundIdentifiers = null; })), file(mut((s) => { delete s.rows[0].foundIdentifiers; })), file(mut((s) => { s.rows[0].foundIdentifiers = [1]; })),
    file(mut((s) => { s.backgroundEntities = null; })), file(mut((s) => { delete s.backgroundEntities; delete s.pathwaysTested; })), file(mut((s) => { s.backgroundEntities = -1; })), file(mut((s) => { s.pathwaysTested = 'x'; })), file(mut((s) => { s.rows = []; })),
    file(mut((s) => { s.extra = 'ignored'; })),
  ];
  save('sessions', texts.map((text) => { try { return { text, ok: true, expected: exp.parseSession(text) }; } catch (e) { return { text, ok: false, error: e.message }; } }));
  save('serialize', [good, mut((s) => { s.rows = []; s.inputIdentifiers = []; s.reactomeToken = null; s.pathwaysTested = null; }), mut((s) => { s.rows[0].foundIdentifiers = null; s.rows[1].name = 'a <b> & "c"'; })].map((s) => ({ session: s, expected: exp.serializeSession(s, new Date('2026-11-04T05:46:23.123Z')) })));
}

// ---------- hierarchy ----------
{
  const fixture = JSON.parse(fs.readFileSync(path.join(root, 'tests', 'fixtures', 'hierarchy-subset.json'), 'utf8'));
  const N = (id, name, type, children, extra = {}) => ({ stId: id, name, type, children, ...extra });
  const shared = N('R-HSA-30', 'Shared child', 'Pathway', [N('R-HSA-31', 'Leaf one', 'Pathway', [N('R-HSA-900', 'A reaction', 'Reaction', [])], { diagram: true, totalEntity: 17 })]);
  const synthetic = [
    N('R-HSA-1', 'Alpha process', 'TopLevelPathway', [N('R-HSA-10', 'Cell cycle', 'Pathway', [shared]), N('R-HSA-11', 'cell Death', 'Pathway', [shared, N('R-HSA-12', 'Apoptosis', 'Pathway', [])]), N('R-HSA-901', 'rxn', 'Reaction', []), N('R-HSA-13', 'Apoptotic cell clearance', 'Pathway', []), N('R-HSA-14', 'Intracellular signaling', 'Pathway', []), N('R-HSA-15', 'Cell', 'Pathway', [])], { diagram: true, totalEntity: 100 }),
    N('R-HSA-2', 'Beta process', 'TopLevelPathway', [shared, N('R-HSA-20', 'Cell (cycle) arrest', 'CellLineagePath', [])]),
    N('R-HSA-3', 'Not a pathway', 'Reaction', []),
    N('R-HSA-4', 'Empty top', 'TopLevelPathway', []),
  ];
  const inputs = { fixture: Array.isArray(fixture) ? fixture : [fixture], synthetic };
  const result = {};
  for (const [label, raw] of Object.entries(inputs)) {
    const h = hier.buildHierarchy(raw);
    const ids = [...h.nodes.keys()];
    const nodes = [...h.nodes.values()];
    const words = ['cell', 'cycle', 'cell cycle', 'process', 'a', 'zzz', '  ', 'CELL  death', 'apop', 'shared child', 'leaf', ...nodes.slice(0, 6).map((n) => n.name.split(' ')[0])];
    const expandedSets = [[], ids.slice(0, 3), ids, ids.filter((_, i) => i % 2 === 0)];
    const only = [null, ids.slice(2, 5), []];
    result[label] = {
      raw,
      nodes: nodes.map((n) => ({ ...n })),
      topLevelStIds: h.topLevelStIds,
      queries: ids.slice(0, 25).map((id) => ({ id, ancestors: [...hier.getAncestors(h, id)], descendants: [...hier.getDescendants(h, id)], paths: hier.getPathsToTop(h, id), paths2: hier.getPathsToTop(h, id, 1), top: hier.getTopLevelAncestors(h, id) })),
      missing: { ancestors: [...hier.getAncestors(h, 'nope')], top: hier.getTopLevelAncestors(h, 'nope'), paths: hier.getPathsToTop(h, 'nope') },
      search: words.flatMap((q) => [50, 2].map((limit) => ({ q, limit, ids: hier.searchByName(h, q, { limit }).map((n) => n.stId) }))),
      expand: [ids.slice(0, 2), ids.slice(-3), []].map((m) => ({ m, open: [...hier.expandToMatches(h, m)] })),
      flatten: expandedSets.flatMap((e) => only.flatMap((o) => [undefined, ids.slice(0, 1)].map((roots) => ({ expanded: e, only: o, roots: roots ?? null, rows: hier.flattenVisible(h, new Set(e), { ...(roots ? { rootStIds: roots } : {}), onlyStIds: o ? new Set(o) : null }) })))),
    };
  }
  save('hierarchy', result);
}

// ---------- library (replayed operation scripts) ----------
{
  // Deterministic folder ids: Math.random is replaced by a counter-based sequence; the Go side replays the same suffixes.
  let counter = 0;
  const realRandom = Math.random;
  Math.random = () => { counter += 1; return (counter * 0.01234567) % 1; };
  const nowAt = (i) => new Date(Date.UTC(2026, 0, 1, 0, 0, i));
  const entries = [
    { key: 'k1', bytes: 100, kind: 'gene', owners: ['gene:TP53'] }, { key: 'k2', bytes: 200, kind: 'gene', owners: ['gene:TP53', 'pathway:R-HSA-69541'] }, { key: 'k3', bytes: 300, kind: 'pathway', owners: ['pathway:R-HSA-69541'] },
    { key: 'k4', bytes: 4000, kind: 'shared', owners: [] }, { key: 'k5', bytes: 50, kind: 'other', owners: [] }, { key: 'k6', bytes: 60, kind: 'gene', owners: ['gene:HER2'] }, { key: 'k7', bytes: 70, kind: 'analysis', owners: ['analysis:s1'] }, { key: 'k8', bytes: 80, kind: 'gene', owners: ['gene:NOPE'] }, { key: 'k9', bytes: 90, kind: 'gene' },
  ];
  const sessionBytes = { 'analysis:s1': 1000, 'gene:TP53': 7, 'analysis:gone': 5 };
  const ops = [
    ['upsert', { type: 'gene', key: 'tp53', label: 'TP53' }], ['upsert', { type: 'gene', key: 'erbb2', label: 'ERBB2', aliases: ['her2', 'HER2', 'neu', 'bad alias!', 'ERBB2'] }],
    ['upsert', { type: 'pathway', key: 'R-HSA-69541', label: 'Cell Cycle' }], ['upsert', { type: 'gene', key: 'tp53', label: '' }], ['upsert', { type: 'bad', key: 'x', label: 'x' }], ['upsert', { type: 'gene', key: 'a b', label: 'x' }],
    ['upsert', { type: 'analysis', key: 's1', label: 'Analysis of 3 genes', createdAt: '2026-02-02T00:00:00.000Z' }],
    ['folder', 'Cancer', null], ['folder', '  cancer ', null], ['folder', 'Sub', '$0'], ['folder', 'Deep', '$1'], ['folder', 'x'.repeat(61), null], ['folder', '', null], ['folder', 'a\u0001b', null], ['folder', 'Other', null], ['folder', 'Orphan', 'nope'],
    ['add', 'gene:TP53', '$0'], ['add', 'gene:TP53', '$2'], ['add', 'gene:TP53', '$2'], ['add', 'gene:ERBB2', '$3'], ['add', 'pathway:R-HSA-69541', '$0'], ['add', 'nope', '$0'], ['add', 'gene:TP53', 'nope'],
    ['rename', '$0', 'Oncology'], ['rename', '$3', 'oncology'], ['rename', '$3', 'Other2'], ['rename', 'nope', 'x'],
    ['move', '$3', '$0'], ['move', '$0', '$2'], ['move', '$2', '$0'], ['move', '$2', null], ['move', '$0', '$3'], ['move', '$3', 'nope'],
    ['pin', 'gene:TP53', true], ['pin', 'gene:NOPE', true], ['pin', 'gene:TP53', false], ['pin', 'pathway:R-HSA-69541', true],
    ['usage', null], ['folderUsage', '$0'], ['folderUsage', '$2'], ['breakdown', null], ['find', 'gene:HER2'], ['find', 'gene:TP53'], ['find', 'gene:NOPE'], ['owners', 'gene:ERBB2'],
    ['contents', null], ['contents', '$0'], ['contents', '$2'], ['tree', '$0'], ['path', '$2'], ['descendants', '$0'],
    ['removeFrom', 'gene:TP53', '$2'], ['deleteFolder', '$2'], ['deleteFolder', 'nope'], ['deleteFolder', '$0'], ['removeItem', 'pathway:R-HSA-69541'], ['removeItem', 'nope'],
    ['sync', [{ id: 's1', label: '3 genes', createdAt: '2026-03-03T00:00:00.000Z' }, { id: 's2', label: '9 genes', createdAt: '2026-03-04T00:00:00.000Z' }]], ['sync', []],
    ['history', [{ type: 'gene', key: 'brca1', label: 'Gene BRCA1', at: '2026-04-01T00:00:00.000Z' }, { type: 'pathway', key: 'R-HSA-1', label: 'Pathway one', at: '2026-04-02T00:00:00.000Z' }, { type: 'analysis', key: 'x', label: 'x', at: '2026-04-03T00:00:00.000Z' }, { type: 'gene', key: 'tp53', label: 'Gene TP53', at: '2026-04-04T00:00:00.000Z' }, { type: 'gene', key: 'bad key', label: 'x', at: '2026-04-05T00:00:00.000Z' }]],
  ];

  // Replays the operation list on the JS library; "$N" means "the id of the Nth folder created so far".
  const l = lib.emptyLibrary();
  const folderIds = [];
  const suffixes = [];
  const resolve = (x) => (typeof x === 'string' && x.startsWith('$') ? folderIds[Number(x.slice(1))] ?? 'unresolved' : x);
  const steps = ops.map((op, i) => {
    const [name, ...args] = op.map(resolve);
    let result = null;
    let error = null;
    try {
      const now = nowAt(i);
      switch (name) {
        case 'upsert': result = JSON.parse(JSON.stringify(lib.upsertItem(l, args[0], now))); break;
        case 'folder': { const f = lib.createFolder(l, args[0], args[1], now); folderIds.push(f.id); suffixes.push(f.id.split('-')[2]); result = JSON.parse(JSON.stringify(f)); break; }
        case 'add': lib.addToFolder(l, args[0], args[1]); break;
        case 'removeFrom': lib.removeFromFolder(l, args[0], args[1]); break;
        case 'rename': lib.renameFolder(l, args[0], args[1]); break;
        case 'move': lib.moveFolder(l, args[0], args[1]); break;
        case 'pin': lib.setPinned(l, args[0], args[1]); break;
        case 'deleteFolder': result = lib.deleteFolder(l, args[0]); break;
        case 'removeItem': result = JSON.parse(JSON.stringify(lib.removeItem(l, args[0]) ?? null)); break;
        case 'usage': { const u = lib.computeUsage(l, entries, sessionBytes); result = { items: u.items, shared: u.shared, unsorted: u.unsorted, entryBytes: Object.fromEntries(u.entryBytes), totalBytes: u.totalBytes, itemTotals: Object.fromEntries(Object.keys(u.items).map((id) => [id, u.itemTotal(id)])) }; break; }
        case 'folderUsage': result = lib.folderUsage(l, lib.computeUsage(l, entries, sessionBytes), args[0]); break;
        case 'breakdown': result = lib.storageBreakdown(l, entries, sessionBytes); break;
        case 'find': result = lib.findItemByOwner(l, args[0])?.id ?? null; break;
        case 'owners': result = lib.ownersOf(l.items[args[0]]); break;
        case 'contents': { const c = lib.listContents(l, args[0]); result = { folders: c.folders.map((f) => f.id), items: c.items.map((x) => x.id) }; break; }
        case 'tree': result = [...lib.itemIdsInFolderTree(l, args[0])]; break;
        case 'path': result = lib.folderPath(l, args[0]).map((f) => f.id); break;
        case 'descendants': result = lib.folderAndDescendants(l, args[0]); break;
        case 'sync': lib.syncSessions(l, args[0]); break;
        case 'history': lib.importHistory(l, args[0], now); break;
        default: throw new Error(`unknown op ${name}`);
      }
    } catch (e) { error = e.message; }
    return { op, result, error, state: JSON.parse(JSON.stringify(l)) };
  });
  const finalState = steps.at(-1).state;
  const parseInputs = [
    JSON.stringify(finalState), '', '{', 'null', '[]', '{}', JSON.stringify({ version: 2, items: {}, folders: {} }), JSON.stringify({ version: 1, items: null, folders: {} }), JSON.stringify({ version: 1, items: [], folders: {} }),
    JSON.stringify({ version: 1, items: {}, folders: { a: { id: 'a', name: 'A', parentId: 'missing', createdAt: 5 }, b: { id: 'b', name: 'B', parentId: null }, c: { id: 'x', name: 'C', parentId: null }, d: { id: 'd', name: 'D' }, e: { id: 'e', name: 'x'.repeat(100), parentId: 'b' } } }),
    JSON.stringify({ version: 1, folders: { b: { id: 'b', name: 'B', parentId: null } }, items: { 'gene:A': { id: 'gene:A', type: 'gene', key: 'A', label: 'x'.repeat(300), aliases: ['x', 5, 'y', ...'abcdefghijkl'.split('')], pinned: 'yes', folderIds: ['b', 'zzz', 3] }, 'gene:B': { id: 'gene:B', type: 'gene', label: 'B', pinned: true }, 'bad:C': { id: 'bad:C', type: 'gene', label: 'C' }, 'gene:D': { id: 'gene:D', type: 'nope', label: 'D' }, 'gene:E': { id: 'gene:E', type: 'gene', key: 5, label: 7 }, 'gene:F': { id: 'gene:G', type: 'gene', label: 'F' } } }),
  ];
  const parses = parseInputs.map((text) => ({ text, expected: JSON.parse(JSON.stringify(lib.parseLibrary(text))) }));
  Math.random = realRandom;
  save('library', { ops, steps, suffixes, entries, sessionBytes, parses });
}
console.log('vectors written to', out);

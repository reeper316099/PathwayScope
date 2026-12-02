// Builds the Phase 1 comparison table from the JS timings and one or more `go test -bench` outputs.
// Usage: node go/tools/bench-compare.mjs <js-results.json> <go-output.txt> [<go-output-2.txt> ...]
import fs from 'node:fs';

const [jsFile, ...goFiles] = process.argv.slice(2);
const js = JSON.parse(fs.readFileSync(jsFile, 'utf8'));
const pairs = [
  ['parseGeneList 5000', 'ParseGeneList5000'], ['parseGeneList messy 20000', 'ParseGeneListMessy20000'], ['buildHierarchy', 'BuildHierarchy'], ['searchByName', 'SearchByName'],
  ['flattenVisible (all open)', 'FlattenVisibleAllOpen'], ['buildNetwork top 50', 'BuildNetworkTop50'], ['enrichmentToCsv 5000', 'EnrichmentToCSV5000'], ['formatPValue x100000', 'FormatPValue100000'],
  ['computeUsage', 'ComputeUsage'], ['storageBreakdown', 'StorageBreakdown'], ['parseSession 20000 rows', 'ParseSession20000'], ['serializeSession 20000', 'SerializeSession20000'],
];
const median = (a) => [...a].sort((x, y) => x - y)[Math.floor(a.length / 2)];
// Reads a Go benchmark output file into { name: { ms, bytes, allocs } } using the median of the repeated runs.
function readGo(file) {
  const runs = {};
  for (const line of fs.readFileSync(file, 'utf8').split('\n')) {
    const m = line.match(/^Benchmark(\w+?)-\d+\s+\d+\s+([\d.]+) ns\/op\s+(\d+) B\/op\s+(\d+) allocs\/op/);
    if (m) (runs[m[1]] ??= []).push({ ms: Number(m[2]) / 1e6, bytes: Number(m[3]), allocs: Number(m[4]) });
  }
  return Object.fromEntries(Object.entries(runs).map(([k, v]) => [k, { ms: median(v.map((r) => r.ms)), bytes: median(v.map((r) => r.bytes)), allocs: median(v.map((r) => r.allocs)), n: v.length }]));
}
const goRuns = goFiles.map(readGo);
const fmt = (ms) => (ms >= 100 ? ms.toFixed(0) : ms >= 10 ? ms.toFixed(1) : ms >= 1 ? ms.toFixed(2) : ms.toFixed(3));
const mb = (b) => (b / 1e6).toFixed(1);
console.log(`| Operation | JavaScript (Node ${js.node}) | ${goFiles.map((f, i) => `Go run ${i + 1}`).join(' | ')} | Speed-up (Go run ${goFiles.length} vs JS) | Go memory per op (run ${goFiles.length}) |`);
console.log(`| --- | ---: | ${goFiles.map(() => '---:').join(' | ')} | ---: | ---: |`);
for (const [jsName, goName] of pairs) {
  const j = js.results.find((r) => r.label === jsName);
  const gs = goRuns.map((r) => r[goName]);
  const last = gs.at(-1);
  console.log(`| ${jsName} (${j.note}) | ${fmt(j.ms)} ms | ${gs.map((g) => `${fmt(g.ms)} ms`).join(' | ')} | ${(j.ms / last.ms).toFixed(1)}x | ${mb(last.bytes)} MB, ${last.allocs} allocs |`);
}

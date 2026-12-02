// Builds the Phase 2 comparison table. Usage: node go/tools/bench-compare-p2.mjs <js-results.json> <go-output.txt>...
// (later Go output files override earlier ones for the same benchmark).
import fs from 'node:fs';
const [jsFile, ...goFiles] = process.argv.slice(2);
const js = JSON.parse(fs.readFileSync(jsFile, 'utf8')).results;
const runs = {};
for (const f of goFiles) {
  const mine = {};
  for (const l of fs.readFileSync(f, 'utf8').split('\n')) {
    const m = l.match(/^Benchmark(\w+?)-\d+\s+\d+\s+([\d.]+) ns\/op\s+(\d+) B\/op\s+(\d+) allocs\/op/);
    if (m) (mine[m[1]] ??= []).push({ ms: +m[2] / 1e6, b: +m[3], a: +m[4] });
  }
  Object.assign(runs, mine);
}
const med = (a) => [...a].sort((x, y) => x - y)[Math.floor(a.length / 2)];
const pairs = [['validateFetchRequest x120', 'ValidateFetchRequest120x100'], ['cacheKey x10000 (5 KB body)', 'CacheKey10000'], ['disk write x2000', 'DiskWrite2000'], ['disk read x2000', 'DiskReadWarm2000'], ['disk list (2000 entries)', 'DiskList2000'], ['disk removeOwner (40 entries)', 'DiskRemoveOwner'], ['fetch network x300 (sequential)', 'FetchNetwork300Sequential'], ['fetch network x300 (20 at once)', 'FetchNetwork300Batches20'], ['fetch cache hits x300', 'FetchCacheHits300']];
console.log('| Operation | JavaScript | Go | Go vs JS | Go memory per op |\n| --- | ---: | ---: | ---: | ---: |');
for (const [j, g] of pairs) {
  const J = js.find((r) => r.label === j);
  const G = runs[g];
  const ms = med(G.map((r) => r.ms));
  console.log(`| ${j} (${J.note}) | ${J.ms.toFixed(1)} ms | ${ms.toFixed(1)} ms | ${(J.ms / ms).toFixed(1)}x | ${(med(G.map((r) => r.b)) / 1e6).toFixed(1)} MB, ${med(G.map((r) => r.a))} allocs |`);
}

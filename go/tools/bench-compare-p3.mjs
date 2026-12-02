// Builds the Phase 3 comparison table. Usage: node go/tools/bench-compare-p3.mjs <js-results.json> <go-run1.txt> [<go-run2.txt> ...]
import fs from 'node:fs';
const [jsFile, ...goFiles] = process.argv.slice(2);
const js = JSON.parse(fs.readFileSync(jsFile, 'utf8')).results;
const med = (a) => [...a].sort((x, y) => x - y)[Math.floor(a.length / 2)];
const read = (f) => { const runs = {}; for (const l of fs.readFileSync(f, 'utf8').split('\n')) { const m = l.match(/^Benchmark(\w+?)-\d+\s+\d+\s+([\d.]+) ns\/op\s+(\d+) B\/op\s+(\d+) allocs\/op/); if (m) (runs[m[1]] ??= []).push({ ms: +m[2] / 1e6, b: +m[3], a: +m[4] }); } return runs; };
const all = goFiles.map(read);
const pairs = [['searchGene x1000', 'SearchGene1000'], ['getPathwayDetails x1000', 'PathwayDetails1000'], ['getParticipants x500', 'Participants500'], ['getLowestPathways x500', 'LowestPathways500'], ['getHierarchy x20', 'GetHierarchy20'], ['runAnalysis x50', 'RunAnalysis50']];
console.log(`| Operation | JavaScript | ${goFiles.map((_, i) => `Go run ${i + 1}`).join(' | ')} | Go (last) vs JS | Go memory per op (last) |\n| --- | ---: | ${goFiles.map(() => '---:').join(' | ')} | ---: | ---: |`);
for (const [j, g] of pairs) {
  const J = js.find((r) => r.label === j);
  const ms = all.map((r) => med(r[g].map((x) => x.ms)));
  const last = all.at(-1)[g];
  console.log(`| ${j} (${J.note}) | ${J.ms.toFixed(1)} ms | ${ms.map((m) => `${m.toFixed(1)} ms`).join(' | ')} | ${(J.ms / ms.at(-1)).toFixed(2)}x | ${(med(last.map((x) => x.b)) / 1e6).toFixed(1)} MB, ${med(last.map((x) => x.a))} allocs |`);
}

// Refreshes src/vendor/: one self-contained, minified ES module per third-party library, built from the npm packages pinned in
// package.json. DEVELOPER TOOL ONLY (needs Node and `npm ci`): the app itself is built and shipped without Node, because the
// output of this script is committed. Run after changing a library version:  node scripts/vendor-libs.mjs
import { build } from 'vite';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const out = path.join(root, 'src', 'vendor');
const pkg = JSON.parse(fs.readFileSync(path.join(root, 'package.json'), 'utf8'));
const libs = [
  { name: 'chart.js', file: 'chart', source: 'https://github.com/chartjs/Chart.js' },
  { name: 'cytoscape', file: 'cytoscape', source: 'https://github.com/cytoscape/cytoscape.js' },
  { name: 'dompurify', file: 'dompurify', source: 'https://github.com/cure53/DOMPurify' },
];

fs.mkdirSync(path.join(out, 'licenses'), { recursive: true });
for (const lib of libs) {
  await build({
    configFile: false,
    logLevel: 'warn',
    root,
    build: {
      lib: {
        entry: path.join(root, 'scripts', 'vendor-entries', `${lib.file}.js`),
        formats: ['es'],
        fileName: () => `${lib.file}.js`,
      },
      outDir: out,
      emptyOutDir: false,
      minify: true,
      target: 'es2022',
      sourcemap: false,
      copyPublicDir: false,
    },
  });
  const dir = path.join(root, 'node_modules', lib.name);
  const licence = fs.readdirSync(dir).find((f) => /^licen[cs]e/i.test(f));
  if (licence)
    fs.copyFileSync(path.join(dir, licence), path.join(out, 'licenses', `${lib.file}-${licence}`));
  lib.version = JSON.parse(fs.readFileSync(path.join(dir, 'package.json'), 'utf8')).version;
  if (lib.version !== pkg.devDependencies[lib.name])
    throw new Error(`${lib.name}: installed ${lib.version} differs from package.json`);
}
fs.writeFileSync(
  path.join(out, 'README.md'),
  `# Vendored libraries\n\nThese files are committed so the app can be built and shipped **without Node**. Each is one self-contained, minified ES module built from the npm package pinned in \`package.json\`. Licences are in \`licenses/\`.\n\n| File | Package | Version | Source |\n| --- | --- | --- | --- |\n${libs.map((l) => `| \`${l.file}.js\` | ${l.name} | ${l.version} | ${l.source} |`).join('\n')}\n\nRefresh with \`node scripts/vendor-libs.mjs\` after changing a version (developer tool; needs \`npm ci\`).\n`,
);
console.log('vendored:', libs.map((l) => `${l.name}@${l.version}`).join(', '));

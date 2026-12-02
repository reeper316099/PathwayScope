// Go-app e2e helpers. The tests drive the REAL web page against the REAL Go backend (go/cmd/e2eserver) in headless Chrome: no
// window ever opens. The real Reactome, UniProt and NCBI are replaced by recorded real responses (tests/fixtures).
import { expect } from '@playwright/test';
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

const root = path.resolve(import.meta.dirname, '..', '..', '..');
// The Go folder (PS_GO_DIR lets the tests run from a copy of the repository that has no go/ folder).
const goDir = process.env.PS_GO_DIR ?? path.join(root, 'go');
const serverBinary = process.env.PS_E2E_SERVER ?? path.join(goDir, 'build', 'e2eserver');

// Creates a fresh temporary data folder.
export const newDataDir = () => fs.mkdtempSync(path.join(os.tmpdir(), 'ps-go-e2e-'));

// Starts the harness server on a free loopback port and returns { url, dataDir, stop }.
export async function startServer(dataDir = newDataDir()) {
  const child = spawn(
    serverBinary,
    ['-data', dataDir, '-web', path.join(goDir, 'frontend', 'dist'), '-fixtures', path.join(root, 'tests', 'fixtures')],
    { stdio: ['ignore', 'pipe', 'pipe'] },
  );
  let stderr = '';
  child.stderr.on('data', (d) => (stderr += d));
  const url = await new Promise((resolve, reject) => {
    let out = '';
    child.stdout.on('data', (d) => {
      out += d;
      const m = out.match(/READY (http:\/\/\S+)/);
      if (m) resolve(m[1]);
    });
    child.on('exit', (code) => reject(new Error(`e2e server exited (${code}): ${stderr}`)));
    setTimeout(() => reject(new Error('e2e server did not start')), 15_000);
  });
  return { url, dataDir, stop: () => child.kill() };
}

// Collects console and page errors of a page into the returned array.
export function watch(page) {
  const errors = [];
  page.on('console', (m) => m.type() === 'error' && errors.push(`console.error: ${m.text()}`));
  page.on('pageerror', (e) => errors.push(`pageerror: ${e.message}`));
  return errors;
}

// Opens the app at a hash and waits until the page has finished loading its data status.
export async function open(page, server, hash = '') {
  await page.goto(`${server.url}/${hash}`);
  await page.waitForFunction(() => !document.getElementById('data-status').textContent.includes('loading'), null, {
    timeout: 30_000,
  });
}

// Reads JSON from a harness endpoint.
export const harness = async (server, endpoint) => (await fetch(`${server.url}${endpoint}`)).json();

// Reads every cached entry's description file from disk.
export function metas(server) {
  const dir = path.join(server.dataDir, 'pathwayscope-data-cache');
  if (!fs.existsSync(dir)) return [];
  const out = [];
  for (const f of fs.readdirSync(dir).filter((n) => n.endsWith('.meta'))) {
    try {
      out.push({ key: f.slice(0, -5), ...JSON.parse(fs.readFileSync(path.join(dir, f), 'utf8')) });
    } catch {
      // being rewritten while we read: skip
    }
  }
  return out;
}

// Reads the pinned owners from disk.
export function pins(server) {
  const file = path.join(server.dataDir, 'pathwayscope-data-cache', 'pins.state');
  return fs.existsSync(file) ? JSON.parse(fs.readFileSync(file, 'utf8')) : [];
}

// Looks up a gene and waits until its card and interactors have loaded.
export async function lookup(page, gene, title = gene) {
  await page.evaluate((g) => {
    location.hash = `#/explorer/${g}`;
  }, gene);
  await expect(page.locator('.gene-title')).toHaveText(title, { timeout: 30_000 });
  await expect(page.locator('.gene-card')).toContainText(/ClinVar: [\d,]+ records/, { timeout: 30_000 });
  await page.waitForTimeout(400);
}

// Runs an enrichment analysis and waits for the results.
export async function runEnrichment(page, text) {
  await page.click('a[data-mode=enrichment]');
  await page.locator('#gene-list').fill(text);
  await page.getByRole('button', { name: 'Run enrichment analysis' }).click();
  await page.locator('.results .facts').waitFor({ timeout: 30_000 });
}

export { expect };

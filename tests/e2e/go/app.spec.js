// Go app e2e (headless, no window): the real web page against the real Go backend, with recorded real API responses.
// Disk contents are checked after actions, like the Electron suite does.
import fs from 'node:fs';
import path from 'node:path';
import { test } from '@playwright/test';

// WebKit (the engine of the macOS and Linux web views) logs a Content-Security-Policy complaint when the page sets styles from
// JavaScript, although it applies them; a test below proves the styles really are applied. Chromium must stay completely quiet.
const cspNoise = (list) => list.filter((e) => !/Refused to apply a stylesheet because its hash/.test(e) || !test.info().project.name.includes('webkit'));
import { expect, harness, lookup, metas, open, pins, runEnrichment, startServer, watch } from './support.js';

test.describe.configure({ mode: 'serial' });
// One server and ONE browser context for the whole file, like one running app: the page keeps its library between tests.
let server;
let context;
let page;
let errors;
test.beforeAll(async ({ browser }) => {
  server = await startServer();
  context = await browser.newContext({ viewport: { width: 1400, height: 900 } });
  page = await context.newPage();
  errors = watch(page);
});
test.afterAll(async () => {
  await context?.close();
  server?.stop();
});

test('opens on Home as a desktop app (Home tab, logo to Home, honest empty state) and looks up a gene from Home', async () => {
  await open(page, server, '#/home');
  await expect(page.locator('[data-view=home]')).toBeVisible();
  await expect(page.locator('a[data-mode=home]')).toBeVisible();
  await expect(page.locator('#brand-link')).toHaveAttribute('href', '#/home');
  await expect(page.locator('[data-view=home] .state.empty')).toContainText('Nothing here yet');
  await page.locator('#home-gene').fill('TP53');
  await page.getByRole('button', { name: 'Look up gene' }).click();
  await expect(page.locator('.gene-title')).toHaveText('TP53', { timeout: 30_000 });
  await expect(page.locator('#about-version, [data-view=explorer]').first()).toBeAttached();
  expect(cspNoise(errors)).toEqual([]);
});

test('a gene lookup shows recorded real data; every cached response is tagged on disk; shared data belongs to nobody', async () => {
  await open(page, server, '#/explorer');
  await lookup(page, 'TP53');
  await expect(page.locator('.gene-card')).toContainText('Cellular tumor antigen p53');
  await expect(page.locator('.gene-card')).toContainText('1,031 records');
  await expect(page.locator('.pathway-groups, .groups, [data-view=explorer]').first()).toContainText(/Activation of NOXA|Stabilization of p53|pathway/i);
  const all = metas(server);
  const own = all.filter((m) => m.owners.length === 1 && m.owners[0] === 'gene:TP53');
  expect(own.length).toBeGreaterThanOrEqual(4);
  const shared = all.filter((m) => m.kind === 'shared');
  expect(shared.length).toBeGreaterThanOrEqual(1);
  expect(shared.every((m) => m.owners.length === 0)).toBe(true);
  // every request went to the recorded backend, only to the three allowlisted hosts
  const requests = await harness(server, '/__requests');
  expect(requests.length).toBeGreaterThan(5);
  expect(requests.every((r) => /^(GET|POST) (reactome\.org|rest\.uniprot\.org|eutils\.ncbi\.nlm\.nih\.gov)\//.test(r))).toBe(true);
  await page.click('#brand-link');
  await expect(page.locator('.lib-card[data-id="gene:TP53"]')).toBeVisible({ timeout: 20_000 });
  await expect(page.locator('.lib-card[data-id="gene:TP53"] .type-badge')).toHaveText('Gene');
  expect(cspNoise(errors)).toEqual([]);
});

test('an alias resolves to its gene: HER2 becomes one ERBB2 card', async () => {
  await open(page, server, '#/explorer');
  await lookup(page, 'HER2', 'ERBB2');
  await page.click('#brand-link');
  await expect(page.locator('.lib-card[data-id="gene:ERBB2"]')).toBeVisible({ timeout: 20_000 });
  await expect(page.locator('.lib-card[data-id="gene:HER2"]')).toHaveCount(0);
});

test('an enrichment analysis runs through Go: results, unmapped list, tagged cache, a saved session file and an Analysis card on Home', async () => {
  await open(page, server, '#/enrichment');
  await runEnrichment(page, 'TP53\nBRCA1\nEGFR\nMTOR\nATM\nCHEK2\nKRAS\nNOTAGENE\nher2');
  await expect(page.locator('.results')).toContainText('NOTAGENE');
  await expect(page.locator('.results table tbody tr').first()).toBeVisible();
  const analysisOwners = metas(server).flatMap((m) => m.owners).filter((o) => o.startsWith('analysis:'));
  expect(analysisOwners.length).toBeGreaterThanOrEqual(3);
  // save the session: the native dialog is faked by the harness and writes into its saved folder
  await page.getByRole('button', { name: /Save session/i }).click();
  const { savedDir } = await harness(server, '/__info');
  await expect.poll(() => fs.existsSync(savedDir) && fs.readdirSync(savedDir).length, { timeout: 10_000 }).toBeGreaterThan(0);
  const saved = JSON.parse(fs.readFileSync(path.join(savedDir, fs.readdirSync(savedDir)[0]), 'utf8'));
  expect(saved.format).toBe('pathwayscope-session');
  expect(saved.session.inputIdentifiers).toContain('TP53');
  expect(saved.session.rows.length).toBeGreaterThan(5);
  await page.click('#brand-link');
  await expect(page.locator('.lib-card[data-id^="analysis:"]')).toBeVisible({ timeout: 20_000 });
  expect(cspNoise(errors)).toEqual([]);
});

test('pinning keeps data as a frozen snapshot: 400-day-old files are still served and no new request is made', async () => {
  await open(page, server, '#/home');
  await page.getByRole('button', { name: 'Pin TP53' }).click();
  await expect.poll(() => pins(server)).toContain('gene:TP53');
  // age every cached file by 400 days (as the Electron test did), then reload and look the gene up again
  const dir = path.join(server.dataDir, 'pathwayscope-data-cache');
  for (const f of fs.readdirSync(dir).filter((n) => /^[a-f0-9]{64}\.(json|meta)$/.test(n))) {
    const file = path.join(dir, f);
    const j = JSON.parse(fs.readFileSync(file, 'utf8'));
    j.cachedAt -= 400 * 24 * 3600 * 1000;
    fs.writeFileSync(file, JSON.stringify(j));
  }
  const before = (await harness(server, '/__requests')).length;
  await page.reload();
  await page.waitForFunction(() => !document.getElementById('data-status').textContent.includes('loading'));
  await page.evaluate(() => {
    location.hash = '#/explorer/TP53';
  });
  await expect(page.locator('.gene-card')).toContainText('Cellular tumor antigen p53', { timeout: 30_000 });
  await expect(page.locator('.gene-card')).toContainText('1,031 records');
  const after = await harness(server, '/__requests');
  const pinnedLookups = after.slice(before).filter((r) => /search\/query\?query=TP53|UniProt\/P04637|uniprotkb\/P04637|TP53%5Bgene%5D/.test(r));
  expect(pinnedLookups).toEqual([]);
});

test('deleting one item removes only its own cached data and leaves other items untouched', async () => {
  await open(page, server, '#/home');
  const before = metas(server);
  // the HER2 lookup is tagged with the typed name and the canonical one (aliases resolve to the same item)
  const own = (m) => m.owners.length > 0 && m.owners.every((o) => o === 'gene:ERBB2' || o === 'gene:HER2');
  const mine = before.filter(own);
  expect(mine.length).toBeGreaterThan(0);
  await page.getByRole('button', { name: 'Delete ERBB2' }).click();
  await page.locator('dialog.modal[open]').getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(page.locator('.lib-card[data-id="gene:ERBB2"]')).toHaveCount(0);
  const after = metas(server);
  for (const m of mine) expect(after.some((a) => a.key === m.key)).toBe(false);
  for (const m of before.filter((m) => !own(m))) expect(after.some((a) => a.key === m.key)).toBe(true);
  await expect(page.locator('.lib-card[data-id="gene:TP53"]')).toBeVisible();
});

test('styles that the page sets from JavaScript really are applied (tree indentation, storage bar): the strict Content-Security-Policy does not break the layout', async () => {
  await open(page, server, '#/browser');
  const rows = page.locator('[data-view=browser] [role=treeitem], [data-view=browser] .tree-row');
  await expect(rows.first()).toBeVisible({ timeout: 30_000 });
  // open the first expandable pathway so a nested row exists
  await page.locator('[data-view=browser] .twisty[aria-label=Expand]').first().click();
  await expect.poll(() => rows.count()).toBeGreaterThan(1);
  const indents = await rows.evaluateAll((els) => els.map((e) => parseFloat(getComputedStyle(e).paddingLeft)));
  expect(Math.max(...indents)).toBeGreaterThan(Math.min(...indents));
  await page.click('#brand-link');
  // The bar is drawn after the cache list has loaded (asynchronously). Some segments are empty on purpose (for example "pinned"
  // before anything is pinned); at least one must have a width, which comes from a style the page sets from JavaScript.
  const segments = page.locator('[data-view=home] .storage-bar > *');
  await expect(segments.first()).toBeAttached({ timeout: 20_000 });
  await expect
    .poll(
      async () => Math.max(...(await segments.evaluateAll((els) => els.map((e) => e.getBoundingClientRect().width)))),
      { timeout: 20_000 },
    )
    .toBeGreaterThan(0);
});

test('the page is built without Node: native ES modules and vendored libraries, no bundle, and the strict policy is in the page', async () => {
  await open(page, server, '#/home');
  const info = await page.evaluate(() => ({
    scripts: [...document.scripts].map((x) => x.getAttribute('src')),
    policy: document.querySelector('meta[http-equiv="Content-Security-Policy"]')?.content,
    resources: performance.getEntriesByType('resource').map((r) => new URL(r.name).pathname),
  }));
  // one bridge script first, then the page's own main module: no generated bundle such as assets/index-<hash>.js
  expect(info.scripts).toEqual(['./bridge.js', './main.js']);
  expect(info.resources.some((p) => p.startsWith('/assets/'))).toBe(false);
  // the page loads as many separate modules (the browser fetches them), including its own core and UI code
  expect(info.resources.filter((p) => p.endsWith('.js')).length).toBeGreaterThan(20);
  expect(info.resources).toEqual(expect.arrayContaining(['/core/stats.js', '/ui/homeView.js', '/core/http.js']));
  // the same rules as the Electron build, and nothing that would allow inline code or outside connections
  expect(info.policy).toContain("script-src 'self'");
  expect(info.policy).toContain("connect-src 'self'");
  expect(info.policy).not.toMatch(/unsafe-inline|unsafe-eval|https?:|\*/);
  // the third-party libraries are the committed, vendored files (not packages resolved from node_modules)
  expect(info.resources).toEqual(expect.arrayContaining(['/vendor/chart.js', '/vendor/cytoscape.js', '/vendor/dompurify.js']));
});

test('a fresh start that finds stored data rebuilds gene cards once (the old page storage does not carry over)', async ({ browser }) => {
  // a new browser context has empty page storage, like the Go app's first start after the Electron app; the cache folder is not empty
  const ctx = await browser.newContext({ viewport: { width: 1400, height: 900 } });
  const fresh = await ctx.newPage();
  await open(fresh, server, '#/home');
  await expect(fresh.locator('.lib-card[data-id="gene:TP53"]')).toBeVisible({ timeout: 20_000 });
  await expect(fresh.locator('.lib-card[data-id="gene:TP53"] h3')).toHaveText('TP53');
  await expect(fresh.locator('.lib-card[data-id^="analysis:"]')).toHaveCount(0); // sessions live in the page storage and cannot be rebuilt
  // deleting the item is final: it is not rebuilt on the next visit
  await fresh.getByRole('button', { name: 'Delete TP53' }).click();
  await fresh.locator('dialog.modal[open]').getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(fresh.locator('.lib-card[data-id="gene:TP53"]')).toHaveCount(0);
  await fresh.reload();
  await fresh.waitForFunction(() => !document.getElementById('data-status').textContent.includes('loading'));
  await expect(fresh.locator('[data-view=home] .card[aria-label="Library"]')).toBeVisible({ timeout: 20_000 });
  await expect(fresh.locator('.lib-card[data-id="gene:TP53"]')).toHaveCount(0);
  await ctx.close();
});

test('native menu actions reach the page: Settings opens, dark mode toggles, Home opens', async () => {
  await open(page, server, '#/home');
  const emit = (action, payload) => fetch(`${server.url}/__emit`, { method: 'POST', body: JSON.stringify({ action, payload }) });
  await page.waitForTimeout(300);
  await emit('mode:settings');
  await expect(page.locator('[data-view=settings]')).toBeVisible();
  const theme = () => page.evaluate(() => document.documentElement.dataset.theme);
  const first = await theme();
  await emit('toggleTheme');
  await expect.poll(theme).not.toBe(first);
  await emit('mode:home');
  await expect(page.locator('[data-view=home]')).toBeVisible();
});

test('security: the page gets exactly nine functions, cannot change them, cannot reach other hosts, and links only open allowlisted https hosts', async () => {
  await open(page, server, '#/home');
  const names = await page.evaluate(() => Object.keys(window.api).sort());
  expect(names).toEqual(['deleteCacheEntry', 'fetchJson', 'getAppInfo', 'listCache', 'onMenuAction', 'openExternal', 'removeCacheOwner', 'saveFile', 'setCachePinned']);
  const frozen = await page.evaluate(() => {
    'use strict';
    try {
      window.api.fetchJson = () => 'hacked';
    } catch {
      return 'blocked';
    }
    return window.api.fetchJson.toString().includes('hacked') ? 'changed' : 'unchanged';
  });
  expect(frozen).not.toBe('changed');
  // the Content-Security-Policy stops the page from calling out itself
  const direct = await page.evaluate(() => fetch('https://reactome.org/ContentService/data/database/info').then(() => 'reached', () => 'blocked'));
  expect(direct).toBe('blocked');
  // validated in Go: a request for a host that is not allowlisted is refused with a code, not sent
  const refused = await page.evaluate(() => window.api.fetchJson('https://evil.example/steal'));
  expect(refused).toMatchObject({ ok: false, code: 'host-not-allowed' });
  const post = await page.evaluate(() => window.api.fetchJson('https://reactome.org/ContentService/x', { method: 'POST', body: 'x' }));
  expect(post).toMatchObject({ ok: false, code: 'post-not-allowed' });
  const badOwner = await page.evaluate(() => window.api.removeCacheOwner('gene:../../etc'));
  expect(badOwner).toMatchObject({ ok: false, code: 'bad-owner' });
  const badKey = await page.evaluate(() => window.api.deleteCacheEntry('../../etc/passwd'));
  expect(badKey).toMatchObject({ ok: false, code: 'bad-key' });
  const badSave = await page.evaluate(() => window.api.saveFile({ defaultName: '../x', content: 'x' }));
  expect(badSave).toMatchObject({ ok: false, code: 'bad-save' });
  // links: an allowlisted https host is handed to the system browser, anything else is not, and the page never navigates away
  await page.evaluate(() => {
    for (const [id, href] of [['good', 'https://reactome.org/PathwayBrowser/#/R-HSA-69541'], ['bad', 'https://evil.example/x'], ['plain', 'http://reactome.org/x']]) {
      const a = document.createElement('a');
      a.id = `link-${id}`;
      a.href = href;
      a.textContent = id;
      a.setAttribute('data-external', '');
      a.target = '_blank';
      document.body.append(a);
    }
  });
  const url = page.url();
  for (const id of ['good', 'bad', 'plain']) await page.locator(`#link-${id}`).click();
  await page.waitForTimeout(500);
  expect(await harness(server, '/__opened')).toEqual(['https://reactome.org/PathwayBrowser/#/R-HSA-69541']);
  expect(page.url()).toBe(url);
});

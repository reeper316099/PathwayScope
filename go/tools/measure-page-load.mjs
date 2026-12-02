// Page load comparison, headless: bundled page (Vite) vs native ES modules (Go prepare). Same engine, same backend, fresh context per run.
import { chromium, webkit } from '@playwright/test';
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
const [bin, fixtures, bundled, modules] = process.argv.slice(2);
const N = 25;
async function serve(web) {
  const data = fs.mkdtempSync(path.join(os.tmpdir(), 'ps-load-'));
  const child = spawn(bin, ['-data', data, '-web', web, '-fixtures', fixtures], { stdio: ['ignore', 'pipe', 'inherit'] });
  const url = await new Promise((res) => { let o = ''; child.stdout.on('data', (d) => { o += d; const m = o.match(/READY (http:\/\/\S+)/); if (m) res(m[1]); }); });
  return { url, stop: () => child.kill() };
}
const med = (a) => [...a].sort((x, y) => x - y)[Math.floor(a.length / 2)];
for (const [engine, type, opts] of [['webkit', webkit, {}], ['chromium', chromium, { channel: 'chrome' }]]) {
  const browser = await type.launch(opts);
  const results = {};
  for (const [label, web] of [['bundled (Vite)', bundled], ['modules (Go prepare)', modules], ['bundled (Vite)', bundled], ['modules (Go prepare)', modules]]) {
    const server = await serve(web);
    const times = [];
    const requests = [];
    for (let i = 0; i < N; i += 1) {
      const ctx = await browser.newContext();
      const page = await ctx.newPage();
      let n = 0;
      page.on('request', () => (n += 1));
      await page.goto(`${server.url}/#/home`);
      await page.locator('[data-view=home] .card[aria-label="Library"]').waitFor({ timeout: 20000 });
      times.push(await page.evaluate(() => performance.now()));
      requests.push(n);
      await ctx.close();
    }
    server.stop();
    (results[label] ??= []).push(...times.slice(i0(times)));
    results[label].requests = requests[0];
  }
  for (const [label, t] of Object.entries(results)) console.log(`${engine.padEnd(9)} ${label.padEnd(22)} median ${med(t).toFixed(0)} ms  min ${Math.min(...t).toFixed(0)}  max ${Math.max(...t).toFixed(0)}  (n=${t.length}, ${t.requests} requests per load)`);
  await browser.close();
}
function i0() { return 3; } // drop the first 3 runs of each pass as warm-up of the server and browser

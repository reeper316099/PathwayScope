// Launches the packaged Electron app N times; ready = Home page content rendered and visible (checked over CDP).
import { spawn, execFileSync } from 'node:child_process';
import fs from 'node:fs';
const [S, N] = [process.argv[2], Number(process.argv[3])];
const APP = `${S}/jsapp/PathwayScope.app/Contents/MacOS/PathwayScope`;
const PORT = 9334;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const now = () => performance.now();

// All pids in the process tree of root.
function tree(root) {
  const rows = execFileSync('ps', ['-A', '-o', 'pid=,ppid=']).toString().trim().split('\n').map((l) => l.trim().split(/\s+/).map(Number));
  const kids = new Map();
  for (const [p, pp] of rows) kids.set(pp, [...(kids.get(pp) ?? []), p]);
  const out = [];
  const stack = [root];
  while (stack.length) { const c = stack.pop(); out.push(c); stack.push(...(kids.get(c) ?? [])); }
  return out;
}
// Physical footprint (MB) of a set of pids via the macOS `footprint` tool.
function footprintMb(pids) {
  const out = execFileSync('footprint', pids.map(String)).toString();
  const lines = out.split('\n').filter((l) => /Footprint:/.test(l) && !/Auxiliary/.test(l));
  const m = lines.at(-1)?.match(/([\d.]+)\s*(KB|MB|GB)/);
  if (!m) return null;
  return Number(m[1]) * (m[2] === 'KB' ? 1 / 1024 : m[2] === 'GB' ? 1024 : 1);
}
// Resident set size in MB (shared pages are counted in every process, so it over-counts).
function rssMb(pids) {
  return execFileSync('ps', ['-o', 'rss=', '-p', pids.join(',')]).toString().trim().split('\n').reduce((a, b) => a + Number(b), 0) / 1024;
}
// Evaluates an expression in the page over CDP and returns its value.
function cdp(wsUrl) {
  const ws = new WebSocket(wsUrl);
  let id = 0; const pending = new Map();
  ws.onmessage = (e) => { const m = JSON.parse(e.data); pending.get(m.id)?.(m); pending.delete(m.id); };
  const opened = new Promise((res, rej) => { ws.onopen = res; ws.onerror = rej; });
  return { opened, ws, eval: (expression) => new Promise((res) => { const i = ++id; pending.set(i, res); ws.send(JSON.stringify({ id: i, method: 'Runtime.evaluate', params: { expression, returnByValue: true } })); }) };
}

const runs = [];
for (let i = 0; i < N; i++) {
  const ud = `${S}/bench/ud${i}`; fs.rmSync(ud, { recursive: true, force: true });
  const t0 = now();
  const p = spawn(APP, [`--user-data-dir=${ud}`, `--remote-debugging-port=${PORT}`], { env: { ...process.env, PATHWAYSCOPE_BACKGROUND: '1' }, stdio: 'ignore' });
  let ready = null; let conn = null;
  while (now() - t0 < 40000 && ready === null) {
    try {
      if (!conn) {
        const tabs = await (await fetch(`http://127.0.0.1:${PORT}/json`)).json();
        const tab = tabs.find((t) => t.type === 'page');
        if (tab) { conn = cdp(tab.webSocketDebuggerUrl); await conn.opened; }
      }
      if (conn) {
        const r = await conn.eval(`!!document.getElementById('home-gene') && !document.querySelector('[data-view=home]').hidden`);
        if (r.result?.result?.value === true) ready = (now() - t0) / 1000;
      }
    } catch { conn = null; }
    await sleep(5);
  }
  await sleep(5000);
  const pids = tree(p.pid);
  const row = { run: i, ready_s: ready, procs: pids.length, rss_mb: Math.round(rssMb(pids)), footprint_mb: Math.round(footprintMb(pids)) };
  runs.push(row); console.log(JSON.stringify(row));
  conn?.ws.close(); p.kill('SIGTERM'); await sleep(1500); try { p.kill('SIGKILL'); } catch {}
  fs.rmSync(ud, { recursive: true, force: true });
}
const med = (a) => a.sort((x, y) => x - y)[Math.floor(a.length / 2)];
const warm = runs.slice(1);
const summary = { cold_ready_s: runs[0].ready_s, warm_ready_s_median: med(warm.map((r) => r.ready_s)), footprint_mb_median: med(warm.map((r) => r.footprint_mb)), rss_mb_median: med(warm.map((r) => r.rss_mb)), procs: runs[1].procs };
console.log('SUMMARY', JSON.stringify(summary));
fs.writeFileSync(`${S}/bench/js_bench.json`, JSON.stringify({ runs, summary }, null, 1));

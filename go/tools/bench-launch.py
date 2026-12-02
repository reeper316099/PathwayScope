# Startup benchmark: alternates launches of the Go app and the released Electron app, N each, with the SAME measurement:
# time from starting the program until the page's first request has gone through the backend, over the network and been written
# to the cache folder (the "Reactome release information" lookup the page makes at start), then memory 4 s later.
# Opens real windows (Electron's without taking focus). Usage: python3 go/tools/bench-launch.py <scratch> <go-binary> <electron-binary> <N>
import subprocess, time, os, json, re, signal, glob, shutil, statistics, sys, urllib.request
S, GO, EL, N = sys.argv[1], sys.argv[2], sys.argv[3], int(sys.argv[4])

def webkit_pids():
    out = subprocess.run(["ps", "-axo", "pid=,command="], capture_output=True, text=True).stdout
    return {int(l.split(None, 1)[0]) for l in out.splitlines() if "com.apple.WebKit" in l}

def tree(root):
    rows = subprocess.run(["ps", "-A", "-o", "pid=,ppid="], capture_output=True, text=True).stdout.split("\n")
    kids = {}
    for r in rows:
        p = r.split()
        if len(p) == 2: kids.setdefault(int(p[1]), []).append(int(p[0]))
    out, st = [], [root]
    while st:
        c = st.pop(); out.append(c); st += kids.get(c, [])
    return out

def footprint_mb(pids):
    if not pids: return 0.0
    out = subprocess.run(["footprint"] + [str(p) for p in pids], capture_output=True, text=True).stdout
    lines = [l for l in out.splitlines() if "Footprint:" in l and "Auxiliary" not in l]
    m = re.search(r"([\d.]+)\s*(KB|MB|GB)", lines[-1]) if lines else None
    if not m: return None
    v = float(m.group(1)); return v / 1024 if m.group(2) == "KB" else v * 1024 if m.group(2) == "GB" else v

def network_ms():
    req = urllib.request.Request("https://reactome.org/ContentService/data/database/info", headers={"User-Agent": "PathwayScope-benchmark (+https://github.com/reeper316099/PathwayScope)"})
    t = time.perf_counter(); urllib.request.urlopen(req, timeout=15).read(); return (time.perf_counter() - t) * 1000

def run(kind, i):
    ud = f"{S}/bench-launch/{kind}-{i}"; shutil.rmtree(ud, ignore_errors=True); os.makedirs(ud)
    cache = f"{ud}/pathwayscope-data-cache"
    net = network_ms()
    before = webkit_pids()
    if kind == "go":
        cmd, env = [GO], dict(os.environ, PATHWAYSCOPE_USER_DATA=ud)
    else:
        cmd, env = [EL, f"--user-data-dir={ud}"], dict(os.environ, PATHWAYSCOPE_BACKGROUND="1")
    t0 = time.perf_counter()
    p = subprocess.Popen(cmd, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    ready = None
    while time.perf_counter() - t0 < 30:
        if p.poll() is not None: break
        if os.path.isdir(cache) and glob.glob(f"{cache}/*.json"): ready = time.perf_counter() - t0; break
        time.sleep(0.003)
    time.sleep(4)
    if kind == "go":
        helpers = [x for x in webkit_pids() if x not in before]
        pids = [p.pid] + helpers
    else:
        pids = tree(p.pid)
    row = dict(kind=kind, run=i, ready_s=ready, network_ms=round(net), processes=len(pids), footprint_mb=footprint_mb(pids))
    p.send_signal(signal.SIGTERM)
    try: p.wait(10)
    except Exception: p.kill()
    time.sleep(1.5)
    shutil.rmtree(ud, ignore_errors=True)
    print(json.dumps(row), flush=True)
    return row

os.makedirs(f"{S}/bench-launch", exist_ok=True)
rows = []
for i in range(N):
    for kind in (("go", "electron") if i % 2 == 0 else ("electron", "go")):
        rows.append(run(kind, i))
json.dump(rows, open(f"{S}/bench-launch/results.json", "w"), indent=1)
for kind in ("go", "electron"):
    r = [x for x in rows if x["kind"] == kind and x["ready_s"]]
    warm = [x for x in r if x["run"] > 0]
    net = statistics.median(x["network_ms"] for x in r) / 1000
    print(f"SUMMARY {kind}: runs ok {len(r)}/{N}; first run {r[0]['ready_s']:.3f}s; warm median {statistics.median(x['ready_s'] for x in warm):.3f}s (min {min(x['ready_s'] for x in warm):.3f}, max {max(x['ready_s'] for x in warm):.3f}); median network {net:.3f}s; footprint median {statistics.median(x['footprint_mb'] for x in warm):.0f} MB; processes {r[0]['processes']}")

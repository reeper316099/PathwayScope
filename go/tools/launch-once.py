# ONE visible launch of the Go app: timing, memory, evidence that the page reached the Go backend, one screenshot, then quit.
import subprocess, time, os, json, re, signal, glob, shutil, sys
S = sys.argv[1]
APP = f"{S}/goapp/PathwayScope.app/Contents/MacOS/PathwayScope"
UD = f"{S}/launch/userdata"; shutil.rmtree(UD, ignore_errors=True); os.makedirs(UD)
CACHE = f"{UD}/pathwayscope-data-cache"

def webkit_pids():
    out = subprocess.run(["ps", "-axo", "pid=,command="], capture_output=True, text=True).stdout
    return {int(l.split(None, 1)[0]): l.split(None, 1)[1].strip() for l in out.splitlines() if "com.apple.WebKit" in l}

def footprint_mb(pids):
    if not pids: return 0.0
    out = subprocess.run(["footprint"] + [str(p) for p in pids], capture_output=True, text=True).stdout
    lines = [l for l in out.splitlines() if "Footprint:" in l and "Auxiliary" not in l]
    m = re.search(r"([\d.]+)\s*(KB|MB|GB)", lines[-1]) if lines else None
    if not m: return None
    v = float(m.group(1)); return v / 1024 if m.group(2) == "KB" else v * 1024 if m.group(2) == "GB" else v

before = webkit_pids()
log = open(f"{S}/launch/app.log", "w")
env = dict(os.environ, PATHWAYSCOPE_USER_DATA=UD)
t0 = time.perf_counter()
p = subprocess.Popen([APP], env=env, stdout=log, stderr=subprocess.STDOUT)
ready = None
while time.perf_counter() - t0 < 40:
    if p.poll() is not None: break
    if os.path.isdir(CACHE) and glob.glob(f"{CACHE}/*.json"): ready = time.perf_counter() - t0; break
    time.sleep(0.005)
print("process alive:", p.poll() is None, "| page reached the Go backend after (s):", None if ready is None else round(ready, 3))
time.sleep(5)
mine_webkit = {pid: c for pid, c in webkit_pids().items() if pid not in before}
row = dict(app_pid=p.pid, webkit_helpers=len(mine_webkit), helpers=[c.split("/")[-1][:60] for c in mine_webkit.values()])
row["footprint_app_mb"] = footprint_mb([p.pid])
row["footprint_webkit_helpers_mb"] = footprint_mb(list(mine_webkit))
row["footprint_total_mb"] = footprint_mb([p.pid] + list(mine_webkit))
ps = subprocess.run(["ps", "-o", "rss=", "-p", ",".join(map(str, [p.pid] + list(mine_webkit)))], capture_output=True, text=True).stdout.split()
row["rss_total_mb"] = round(sum(int(x) for x in ps) / 1024)
print(json.dumps(row))
subprocess.run(["screencapture", "-x", f"{S}/launch/screen.png"])
metas = []
for f in glob.glob(f"{CACHE}/*.meta"):
    try: metas.append(json.load(open(f)))
    except Exception: pass
print("cache entries written by the page:", [(m.get("label"), m.get("kind")) for m in metas])
print("user data files:", sorted(os.listdir(UD)))
p.send_signal(signal.SIGTERM)
try: p.wait(10)
except Exception: p.kill()
time.sleep(1)
print("exited:", p.poll() is not None, "| leftover app processes:", subprocess.run(["pgrep", "-f", "goapp/PathwayScope.app"], capture_output=True, text=True).stdout.split())
print("app log (last lines):"); print(open(f"{S}/launch/app.log").read()[-1500:])

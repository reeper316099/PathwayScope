#!/bin/sh
# Builds the web page (the Vite "electron" build, whose CSP forbids all network access from the page), adds the desktop bridge
# script, and puts the result where the Go program embeds it (go/frontend/dist, not committed).
# Needs Node only for this step; Phase 5 of the Go port removes that need.
# ALWAYS run this before building the app: the app refuses to start if the embedded page script is stale.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
repo="${PS_REPO:-$here/../..}"
out="$here/../frontend/dist"
cd "$repo"
npm run build:electron
rm -rf "$out"
mkdir -p "$out"
cp -R dist/. "$out/"
cp "$here/../frontend/bridge.js" "$out/bridge.js"
python3 - "$out/index.html" <<'PY'
import sys
p = sys.argv[1]
s = open(p, encoding="utf-8").read()
tag = '<script src="./bridge.js"></script>'
assert tag not in s and '<script type="module"' in s
s = s.replace('<script type="module"', tag + '<script type="module"', 1)
open(p, "w", encoding="utf-8").write(s)
PY
touch "$out/.gitkeep"
echo "frontend ready in $out"

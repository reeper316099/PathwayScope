#!/bin/sh
# Packages build/bin/PathwayScope for Linux: a .tar.gz (binary, desktop entry, icon, README) and a .deb (needs dpkg-deb).
# Usage: package-linux.sh <version> <output-folder>
# The program needs GTK 3 and WebKitGTK 4.1 on the system (the .deb declares them; for the .tar.gz install them yourself).
set -eu
version="$1"
out="$2"
here="$(cd "$(dirname "$0")" && pwd)"
bin="$here/../build/bin/PathwayScope"
[ -x "$bin" ] || { echo "missing $bin: run wails build first"; exit 1; }
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$out"
numeric="${version%%-*}"

# --- tar.gz
t="$work/PathwayScope-Go-$version-linux-amd64"
mkdir -p "$t"
cp "$bin" "$t/PathwayScope"
cp "$here/../build/linux-pathwayscope.desktop" "$t/pathwayscope.desktop"
cp "$here/../build/appicon.png" "$t/pathwayscope.png"
cat > "$t/README.txt" <<TXT
PathwayScope $version (Go build) for Linux x86-64

Needs GTK 3 and WebKitGTK 4.1 (Debian/Ubuntu: sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0).
Run ./PathwayScope. Not signed. Data folder: ~/.config/PathwayScope
TXT
tar -C "$work" -czf "$out/PathwayScope-Go-$version-linux-amd64.tar.gz" "PathwayScope-Go-$version-linux-amd64"
echo "wrote $out/PathwayScope-Go-$version-linux-amd64.tar.gz"

# --- deb
d="$work/deb"
mkdir -p "$d/DEBIAN" "$d/usr/bin" "$d/usr/share/applications" "$d/usr/share/icons/hicolor/512x512/apps"
cp "$bin" "$d/usr/bin/pathwayscope"
chmod 755 "$d/usr/bin/pathwayscope"
cp "$here/../build/linux-pathwayscope.desktop" "$d/usr/share/applications/pathwayscope.desktop"
cp "$here/../build/appicon.png" "$d/usr/share/icons/hicolor/512x512/apps/pathwayscope.png"
size=$(du -sk "$d/usr" | cut -f1)
cat > "$d/DEBIAN/control" <<CTL
Package: pathwayscope
Version: $numeric
Section: science
Priority: optional
Architecture: amd64
Installed-Size: $size
Depends: libgtk-3-0, libwebkit2gtk-4.1-0
Maintainer: reeper316099 <coding31609@gmail.com>
Homepage: https://github.com/reeper316099/PathwayScope
Description: Interactive pathway explorer on the Reactome knowledgebase
 Look up a human gene, run an enrichment analysis on a gene list, and browse the pathway
 hierarchy. Educational and research-exploration use only; not medical advice.
CTL
dpkg-deb --root-owner-group --build "$d" "$out/PathwayScope-Go-$version-linux-amd64.deb"
echo "wrote $out/PathwayScope-Go-$version-linux-amd64.deb"

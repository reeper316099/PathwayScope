#!/bin/sh
# Packages build/bin/PathwayScope.app as a disk image: copies the app WITHOUT extended attributes (they break signing when the
# project lives in a synced folder), signs it ad hoc, and builds a compressed .dmg with a link to /Applications.
# Usage: package-macos.sh <version> <output-folder>
# The app is NOT signed with a developer certificate and not notarized: macOS asks you to confirm the first start (see README).
set -eu
version="$1"
out="$2"
here="$(cd "$(dirname "$0")" && pwd)"
app="$here/../build/bin/PathwayScope.app"
[ -d "$app" ] || { echo "missing $app: run wails build first"; exit 1; }
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/stage" "$out"
ditto --noextattr --norsrc "$app" "$work/stage/PathwayScope.app"
codesign --force --deep -s - "$work/stage/PathwayScope.app"
codesign --verify --deep --strict "$work/stage/PathwayScope.app"
ln -s /Applications "$work/stage/Applications"
dmg="$out/PathwayScope-Go-$version-mac-universal.dmg"
rm -f "$dmg"
hdiutil create -quiet -fs HFS+ -format UDZO -volname "PathwayScope $version" -srcfolder "$work/stage" "$dmg"
echo "wrote $dmg"
lipo -info "$work/stage/PathwayScope.app/Contents/MacOS/PathwayScope"

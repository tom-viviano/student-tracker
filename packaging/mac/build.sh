#!/usr/bin/env bash
# Builds dist/Student-Tracker.dmg: a universal (Apple silicon + Intel)
# "Student Tracker.app" plus a shortcut to Applications to drag it onto.
# Usage: packaging/mac/build.sh <version>      (run from the repo root, on a Mac)
set -euo pipefail

version="${1:?usage: build.sh <version>}"
here="$(cd "$(dirname "$0")" && pwd)"
dist="dist"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

app="$work/dmg/Student Tracker.app"
mkdir -p "$app/Contents/MacOS"

for arch in arm64 amd64; do
	GOOS=darwin GOARCH="$arch" go build -trimpath -ldflags "-s -w" -o "$work/bin-$arch" .
done
lipo -create -output "$app/Contents/MacOS/student-tracker" "$work/bin-arm64" "$work/bin-amd64"
sed "s/@VERSION@/$version/g" "$here/Info.plist" > "$app/Contents/Info.plist"

# Ad-hoc signature: Apple silicon refuses to run unsigned code at all. This
# is not a Developer ID signature, so Gatekeeper still asks on first launch.
codesign --force --sign - "$app"

ln -s /Applications "$work/dmg/Applications"
mkdir -p "$dist"
rm -f "$dist/Student-Tracker.dmg"
hdiutil create -quiet -volname "Student Tracker" -srcfolder "$work/dmg" -format UDZO "$dist/Student-Tracker.dmg"
echo "built $dist/Student-Tracker.dmg ($version)"

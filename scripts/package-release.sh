#!/usr/bin/env bash
set -euo pipefail

tag=${1:?expected a release tag such as v0.1.2}
if [[ ! $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "Invalid release tag: $tag" >&2
  exit 1
fi
version=${tag#v}
out="build/release/$tag"
assets="$out/assets"
mkdir -p "$assets"
export COPYFILE_DISABLE=1

go tool mygo build -version "$version" -skip-dmg -o "$out" \
  -platform darwin/universal,linux/amd64,linux/arm64

app="$out/darwin-universal/mcptray.app"
plist="$app/Contents/Info.plist"
codesign --verify --deep --strict "$app"
archs=$(lipo -archs "$app/Contents/MacOS/mcptray")
for arch in arm64 x86_64; do
  [[ " $archs " == *" $arch "* ]] || { echo "Missing $arch in $app" >&2; exit 1; }
done
test "$(plutil -extract LSUIElement raw "$plist")" = true
test "$(plutil -extract CFBundleShortVersionString raw "$plist")" = "$version"

prefix="mcptray_${version}"
tar -czf "$assets/${prefix}_darwin_universal.tar.gz" -C "$out/darwin-universal" mcptray.app
for arch in amd64 arm64; do
  test -x "$out/linux-$arch/mcptray"
  tar -czf "$assets/${prefix}_linux_$arch.tar.gz" -C "$out/linux-$arch" mcptray
done
cd "$assets"
shasum -a 256 "${prefix}"_*.tar.gz > checksums.txt
shasum -a 256 -c checksums.txt

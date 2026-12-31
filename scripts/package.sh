#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
ver=$(cat VERSION)
[[ "$ver" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
pkg="$tmp/VirtualPeer"
mkdir -p "$pkg" dist
if [[ -n "${WINTUN_ZIP:-}" ]]; then
  cp "$WINTUN_ZIP" "$tmp/w.zip"
else
  curl -fsSL --retry 3 https://wintun.net/builds/wintun-0.14.1.zip -o "$tmp/w.zip"
fi
echo "07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51  $tmp/w.zip" | sha256sum -c -
unzip -p "$tmp/w.zip" wintun/bin/amd64/wintun.dll > "$pkg/wintun.dll"
unzip -p "$tmp/w.zip" wintun/LICENSE.txt > "$pkg/Wintun-LICENSE.txt"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" -o "$pkg/VirtualPeer.exe" .
cp -r *.cmd *.md virtualpeer.example.json licenses VERSION "$pkg/"
if [[ -f LICENSE ]]; then cp LICENSE "$pkg/"; fi
cp "$(go env GOROOT)/LICENSE" "$pkg/licenses/go.txt"
(cd "$pkg" && sha256sum VirtualPeer.exe wintun.dll > SHA256SUMS.txt)
out="$PWD/dist/VirtualPeer-$ver-win64.zip"
(cd "$tmp" && zip -qr release.zip VirtualPeer)
mv "$tmp/release.zip" "$out"
(cd dist && sha256sum "$(basename "$out")" > "$(basename "$out").sha256")

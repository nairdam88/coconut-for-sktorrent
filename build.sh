#!/bin/sh
# Builds Coconut for all systems into dist/. Usage: ./build.sh v0.1.0, without a version it is 0.0.0
set -eu
cd "$(dirname "$0")"
version=${1:-v0.0.0}
rm -rf dist
mkdir dist
for target in windows-amd64 windows-arm64 linux-amd64 linux-arm64 linux-armv7 macos-arm64 macos-amd64; do
  system=${target%-*} arch=${target#*-} file=coconut
  [ "$system" = windows ] && file=coconut.exe
  [ "$system" = macos ] && system=darwin
  [ "$arch" = armv7 ] && arch=arm
  mkdir "dist/$target"
  CGO_ENABLED=0 GOOS=$system GOARCH=$arch GOARM=7 go build -trimpath -ldflags "-s -w -X main.version=${version#v}" -o "dist/$target/$file" .
  cp LICENSE "dist/$target/"
  if [ "$system" = windows ]; then
    (cd "dist/$target" && python3 -m zipfile -c "../coconut-$target.zip" "$file" LICENSE)
  else
    tar -C "dist/$target" --owner=0 --group=0 --numeric-owner -czf "dist/coconut-$target.tar.gz" "$file" LICENSE
  fi
  rm -r "dist/$target"
done
(cd dist && sha256sum coconut-* > checksums.txt)

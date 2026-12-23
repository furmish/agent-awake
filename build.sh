#!/bin/sh
set -eu
mkdir -p dist
for system in darwin windows; do
  ext=
  if [ "$system" = windows ]; then ext=.exe; fi
  for cpu in amd64 arm64; do
    CGO_ENABLED=0 GOOS=$system GOARCH=$cpu go build -trimpath -buildvcs=false -ldflags="-s -w" -o "dist/agent-awake-$system-$cpu$ext" .
  done
done
(cd dist && shasum -a 256 agent-awake-* > checksums.txt)

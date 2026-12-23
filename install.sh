#!/bin/sh
set -eu
[ "$(uname -s)" = Darwin ] || { echo "This installer requires macOS." >&2; exit 1; }
case "$(uname -m)" in
  arm64) arch=arm64 ;;
  x86_64) arch=amd64 ;;
  *) echo "Unsupported CPU" >&2; exit 1 ;;
esac
base=https://github.com/furmish/agent-awake/releases/download/v0.1.0
name=agent-awake-darwin-$arch
tmp=$(mktemp -d)
trap 'rm -f "$tmp/$name" "$tmp/checksums.txt"; rmdir "$tmp"' EXIT
curl -fsSL "$base/$name" -o "$tmp/$name"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"
(cd "$tmp" && awk -v file="$name" '$2 == file {print}' checksums.txt | shasum -a 256 -c -)
chmod 700 "$tmp/$name"
"$tmp/$name" install "$@"

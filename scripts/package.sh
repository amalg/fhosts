#!/usr/bin/env bash
# Assemble the downloadable helper archive for one target.
# Usage: scripts/package.sh <os-arch> <helper-binary> <out-dir>   (VERSION defaults to dev)
set -euo pipefail
target=${1:?os-arch} binary=${2:?helper binary} out=${3:?output directory}
root=$(cd "$(dirname "$0")/.." && pwd)
name=fhosts-proxy_${VERSION:-dev}_$target
mkdir -p "$out"
out=$(cd "$out" && pwd)
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

cp "$root/LICENSE" "$root/proxy/fhosts_proxy.json" "$stage/"
case $target in
  windows-*)
    cp "$root/proxy/README.md" "$root/proxy/install.bat" "$root/proxy/uninstall.bat" "$stage/"
    cp "$binary" "$stage/fhosts-proxy.exe"
    rm -f "$out/$name.zip"
    (cd "$stage" && zip -q -X "$out/$name.zip" -- *)
    ;;
  linux-* | darwin-*)
    cp "$root/packaging/README.md" "$root/packaging/native-host-dir.sh" "$root/packaging/install.sh" "$root/packaging/uninstall.sh" "$stage/"
    cp "$binary" "$stage/fhosts-proxy"
    chmod 755 "$stage/fhosts-proxy" "$stage/install.sh" "$stage/uninstall.sh"
    (cd "$stage" && COPYFILE_DISABLE=1 tar -czf "$out/$name.tar.gz" -- *)
    ;;
  *)
    echo "unknown target: $target" >&2
    exit 2
    ;;
esac

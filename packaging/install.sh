#!/bin/sh
# Register the fhosts proxy helper with Firefox for the current user.
set -eu
dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
. "$dir/native-host-dir.sh"

helper="$dir/fhosts-proxy"
if [ ! -x "$helper" ]; then
  echo "helper not found or not executable: $helper" >&2
  exit 1
fi

mkdir -p "$host_dir"
FHOSTS_PATH=$(printf '%s' "$helper" | sed 's/\\/\\\\/g; s/"/\\"/g') \
  awk '/"path":/ { printf "  \"path\": \"%s\",\n", ENVIRON["FHOSTS_PATH"]; next } { print }' \
  "$dir/fhosts_proxy.json" >"$manifest.tmp"
mv "$manifest.tmp" "$manifest"

echo "Registered $helper"
echo "Restart Firefox for the change to take effect. Keep this folder where it is."

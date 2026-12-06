#!/bin/sh
# Remove the fhosts proxy helper registration for the current user.
set -eu
dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
. "$dir/native-host-dir.sh"

rm -f "$manifest"
echo "Removed $manifest"

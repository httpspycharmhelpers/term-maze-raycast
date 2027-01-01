#!/bin/sh
# Package every official example mod into an installable .zip patch pack.
set -eu
cd "$(dirname "$0")"
for d in ui_patch story_patch structure_patch x11ascii; do
  [ -d "$d" ] || continue
  rm -f "$d.zip"
  (cd "$d" && find . -type f | sort | zip -q -r "../$d.zip" .)
  echo "packed $d.zip"
done

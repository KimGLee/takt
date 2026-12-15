#!/bin/sh
# Stage the two gallery folders. Publishing is a separate manual step.
set -eu
if [ "$#" != 2 ]; then
  echo 'usage: package.sh SYNTHETIC-PREVIEW.png NEW-DIRECTORY' >&2
  exit 2
fi
src=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
preview=$1
out=$2
if [ ! -f "$preview" ] || [ "$(od -An -tx1 -N8 "$preview" | tr -d '[:space:]')" != 89504e470d0a1a0a ]; then
  echo 'Supply a synthetic PNG captured with herdr-app shot.' >&2
  exit 1
fi

mkdir "$out"
mkdir -p "$out/desktop/mods/takt" "$out/tui"
cp "$preview" "$out/desktop/preview.png"
sed 's/^<!-- The release packager .* -->$/![Takt](preview.png)/' "$src/desktop/RECIPE.md" > "$out/desktop/RECIPE.md"
mod="$src/desktop/mods/takt"
cp "$mod/main.js" "$mod/mod.json" "$mod"/mark-*.svg "$out/desktop/mods/takt/"
cp "$src/tui/herdr-plugin.toml" "$src/tui/README.md" "$out/tui/"
printf 'Staged Herdr desktop and TUI folders in %s\n' "$out"

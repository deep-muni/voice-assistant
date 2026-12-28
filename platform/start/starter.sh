#!/bin/sh
# Starts Jarvis from wherever its folder is now. bin/background copies this file to a fixed place, where the shortcuts find it.
fixed=$(dirname "$(readlink -f "$0")")
. "$fixed/system.sh"
folder=$(cat "$fixed/folder")

# A folder keeps its number when it is moved or renamed, so another copy of Jarvis is never taken for it.
find_folder() {
  find "$HOME" -xdev \( -name node_modules -o -name .git -o -name .cache \) -prune -o -type d -inum "$(cat "$fixed/number")" -print 2> /dev/null | head -n 1
}

if [ ! -x "$folder/bin/background" ]; then
  tell "Jarvis's folder has moved. Looking for it, which can take a minute." &
  found=$(find_folder)
  if [ ! -x "$found/bin/background" ]; then
    tell "Jarvis is no longer in $folder. Run bin/background shortcut in its new folder."
    exit 1
  fi
  folder=$found
  printf '%s\n' "$folder" > "$fixed/folder"
fi
exec "$folder/bin/background" run

# How Jarvis is started on macOS. bin/background and the starter read this file.
# Without a window, Jarvis is typed to in a terminal. macOS opens a .command file in one.
has_window=no
opened=$HOME/Desktop/Jarvis.command

add_shortcut() {
  mkdir -p "$(dirname "$opened")"
  printf '#!/bin/sh\nexec "%s"\n' "$starter" > "$opened"
  chmod 755 "$opened"
  echo "Jarvis is on the desktop."
}

remove_shortcut() { rm -f "$opened"; }

# The terminal stays open by itself.
tell() { echo "$1" >&2; }

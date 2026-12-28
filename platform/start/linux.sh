# How Jarvis is started on Linux. bin/background and the starter read this file.
# Without a window, Jarvis is typed to in a terminal.
has_window=no
menu=${XDG_DATA_HOME:-$HOME/.local/share}/applications

add_shortcut() {
  mkdir -p "$menu"
  cat > "$menu/jarvis.desktop" << END
[Desktop Entry]
Type=Application
Name=Jarvis
Comment=Your assistant
Exec="$starter"
Icon=$fixed/jarvis.ico
Terminal=true
Categories=Utility;
END
  echo "Jarvis is in the menu with your apps."
}

remove_shortcut() { rm -f "$menu/jarvis.desktop"; }

# The terminal would close before anybody could read it.
tell() {
  echo "$1" >&2
  if [ -t 0 ]; then echo "Press Enter to close." >&2; read -r _; fi
}

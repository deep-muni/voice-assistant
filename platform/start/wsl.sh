# How Jarvis is started from Windows when it lives in WSL. bin/background and the starter read this file.
has_window=yes
# Windows programs complain when they are started from a folder of Linux, so they start from their own.
windows=$(dirname "$(command -v cmd.exe)")
# Part of WSL, made by Microsoft: it starts a program in WSL without showing a terminal.
launcher='%ProgramFiles%\WSL\wslg.exe'

as_powershell_text() { printf "'%s'" "$(printf %s "$1" | sed "s/'/''/g")"; }

# Runs one of the functions in windows.ps1, and fails unless it ended well.
with_windows() {
  answer=$({ cat "$parts/windows.ps1"; printf '\n& { %s; "ended well" }\n' "$1"; } | (cd "$windows" && powershell.exe -NoProfile -Command -) 2>&1 | tr -d '\r')
  case "$answer" in *"ended well") ;; *) echo "Windows did not do it: $answer" >&2; return 1 ;; esac
}

launched() { printf '%s' "-d $WSL_DISTRO_NAME --cd ~ -- \"$starter\""; }

open_hidden() {
  found=$(cd "$windows" && cmd.exe /c "echo $launcher" 2> /dev/null | tr -d '\r')
  # The launcher stays as long as Jarvis does.
  (cd "$windows" && setsid -f "$(wslpath "$found")" -d "$WSL_DISTRO_NAME" --cd '~' -- "$root/bin/background" run > /dev/null 2>&1 < /dev/null)
}

add_shortcut() {
  with_windows "Add-JarvisShortcut '$launcher' $(as_powershell_text "$(launched)") $(as_powershell_text "$(wslpath -w "$fixed/jarvis.ico")")"
  echo "Jarvis is on the desktop and in the Start menu. Typing jarvis into Win + R starts it too."
}

remove_shortcut() { with_windows Remove-JarvisShortcut; }

start_at_sign_in() { with_windows "Add-JarvisSignIn '$launcher' $(as_powershell_text "$(launched)")"; }

no_start_at_sign_in() { with_windows Remove-JarvisSignIn; }

starts_at_sign_in() { with_windows Assert-JarvisSignIn 2> /dev/null; }

# There is no terminal to write to when Windows starts Jarvis.
tell() {
  echo "$1" >&2
  [ -t 2 ] || (cd "$windows" && powershell.exe -NoProfile -Command "[void](New-Object -ComObject WScript.Shell).Popup($(as_powershell_text "$1"), 30, 'Jarvis')" > /dev/null 2>&1)
}

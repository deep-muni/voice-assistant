"""Runs PowerShell on the Windows side, and opens tabs in Windows Terminal."""
import logging
import os
import shlex
import subprocess
import threading
from pathlib import Path

from jarvis.core.requests import SpokenError
from jarvis.settings import STATE_DIR

POWERSHELL = "/mnt/c/WINDOWS/System32/WindowsPowerShell/v1.0/powershell.exe"
SCRIPTS_DIR = STATE_DIR / "scripts"
TERMINAL = "Microsoft/WindowsApps/wt.exe"
LINUX = os.environ.get("WSL_DISTRO_NAME", "Ubuntu")
OPEN_PAGE = "Start-Process ([Console]::In.ReadLine())"
LAUNCH_TIMEOUT_SECONDS = 20
RESTART_SECONDS = 2
logger = logging.getLogger("jarvis")


def start_powershell(script, *options, **pipes):
    return subprocess.Popen([POWERSHELL, "-NoProfile", *options, "-Command", script], text=True, stderr=subprocess.DEVNULL, **pipes)


class ScriptWatch:
    """Passes on each line that a PowerShell script prints, and starts the script again if it ends."""

    def __init__(self, name, script, on_line):
        self._name, self._script, self._on_line = name, script, on_line
        self._closed = threading.Event()
        self._process = self._start()
        threading.Thread(target=self._watch, daemon=True).start()

    def _start(self):
        return start_powershell(self._script, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE)

    def _watch(self):
        while True:
            for line in self._process.stdout:
                self._on_line(line.strip())
            if self._closed.wait(RESTART_SECONDS):
                return
            logger.warning("%s ended; starting it again", self._name)
            self._process = self._start()

    def close(self):
        self._closed.set()
        self._process.kill()


def open_in_browser(address):
    result = subprocess.run([POWERSHELL, "-NoProfile", "-Command", OPEN_PAGE], input=f"{address}\n", text=True,
                            capture_output=True, timeout=LAUNCH_TIMEOUT_SECONDS)
    if result.returncode:
        raise SpokenError("I couldn't open the browser, sir.")


def write_script(title, folder, commands):
    """Each command only runs when the one before it failed."""
    script = SCRIPTS_DIR / f"{title.replace(' ', '-').lower()}.sh"
    SCRIPTS_DIR.mkdir(parents=True, exist_ok=True)
    script.write_text(f"cd {shlex.quote(str(folder))} && {{ {' || '.join(map(shlex.join, commands))}; }}\n")
    return script


def open_tab(title, folder, commands):
    script = write_script(title, folder, commands)
    terminal = next(Path("/mnt/c/Users").glob(f"*/AppData/Local/{TERMINAL}"), None)
    if terminal is None:
        raise SpokenError("I couldn't find Windows Terminal, sir.")
    arguments = ["-w", "0", "new-tab", "--title", title, "wsl.exe", "-d", LINUX, "--", "zsh", "-ic", f". {script}"]
    result = subprocess.run([str(terminal), *arguments], capture_output=True, text=True, timeout=LAUNCH_TIMEOUT_SECONDS, cwd="/mnt/c")
    if result.returncode:
        raise SpokenError("I couldn't open a tab, sir.")

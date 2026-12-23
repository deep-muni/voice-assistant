"""An always-on-top popup on the Windows screen: shows what the assistant is doing, its running work and the kill switch."""
import subprocess
import threading
from pathlib import Path

from jarvis.windows import start_powershell

WINDOW_SCRIPT = Path(__file__).with_name("popup.ps1")
RESTART_SECONDS = 2


class Popup:
    """Losing the popup never interrupts a conversation; it comes back by itself."""

    def __init__(self, on_kill, on_open, on_interrupt, on_standby, on_talk):
        self._sending = threading.Lock()
        self._closed = threading.Event()
        self._actions = {"kill": on_kill, "open": on_open, "interrupt": on_interrupt, "standby": on_standby, "talk": on_talk}
        self._shown = {}
        self._process = self._start()
        threading.Thread(target=self._watch, daemon=True).start()

    @staticmethod
    def _start():
        return start_powershell(WINDOW_SCRIPT.read_text(), "-STA", stdin=subprocess.PIPE, stdout=subprocess.PIPE)

    def _watch(self):
        while True:
            for line in self._process.stdout:
                self._click(line.strip())
            if self._closed.wait(RESTART_SECONDS):
                return
            self._process = self._start()
            for line in list(self._shown.values()):
                self._send(line)

    def _click(self, line):
        action, *values = line.split("|")
        if action in self._actions:
            threading.Thread(target=self._actions[action], args=values, daemon=True).start()

    def show(self, state):
        self._keep("state", f"{state.name.title().replace('_', '')}|{state.value}")

    def show_jobs(self, jobs):
        self._keep("jobs", "|".join("\t".join([job.kind, f"{job.started_at:.0f}", "open" if job.open else "", job.name]) for job in jobs))

    def _keep(self, kind, details):
        self._shown[kind] = f"{kind}|{details}" if details else kind
        self._send(self._shown[kind])

    def show_level(self, level):
        self._send(f"level|{level:.2f}")

    def chime(self):
        self._send("chime")

    def _send(self, line):
        with self._sending:
            try:
                self._process.stdin.write(line + "\n")
                self._process.stdin.flush()
            except OSError:
                pass

    def close(self):
        self._closed.set()
        self._process.kill()

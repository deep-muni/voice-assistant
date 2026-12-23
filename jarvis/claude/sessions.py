"""Starts hidden Claude sessions, opens them in a tab, and passes messages on to them."""
import json
import re
import subprocess
import time

from jarvis.claude import relay
from jarvis.core.requests import SpokenError
from jarvis.settings import CLAUDE, HOME
from jarvis.windows import open_tab, write_script

HIDDEN_ID = re.compile(r"backgrounded · (\w+)")
LAUNCH_TIMEOUT_SECONDS = 60
LOOKUP_TIMEOUT_SECONDS = 30


class Sessions:
    def start(self, title, folder, command):
        """Returns the id of a hidden session that keeps running when the assistant stops."""
        script = write_script(title, folder, [command])
        launcher = ["systemd-run", "--user", "--wait", "--pipe", "--quiet", "--property=KillMode=process", "zsh", "-ic", f". {script}"]
        try:
            result = subprocess.run(launcher, capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=LAUNCH_TIMEOUT_SECONDS)
        except subprocess.TimeoutExpired:
            raise SpokenError("The Claude session took too long to start, sir.")
        started = HIDDEN_ID.search(result.stdout)
        if not started:
            raise SpokenError("I couldn't start the Claude session, sir.")
        return next((session["sessionId"] for session in self._known() or [] if session.get("id") == started[1]), started[1])

    @staticmethod
    def show(title, folder, session_id):
        """Opens the hidden session in a tab, or continues it there when it is no longer kept in the background."""
        open_tab(title, folder, [[str(CLAUDE), "attach", session_id[:8]], [str(CLAUDE), "--resume", session_id]])

    @staticmethod
    def show_all():
        open_tab("Jarvis tasks", HOME, [[str(CLAUDE), "agents"]])

    @staticmethod
    def send(session_id, text):
        """Returns whether the session took the message; raises OSError when there is no such hidden session."""
        return relay.send(session_id, text) == relay.SENT

    @staticmethod
    def answer_approval(session_id, on_screen, is_allowed):
        """Returns whether that question was still open."""
        try:
            return relay.answer_approval(session_id, on_screen, is_allowed) == relay.SENT
        except OSError:
            return False

    @staticmethod
    def ask(command, folder, seconds):
        """Returns the answer of a session that ends right after it, or nothing when it failed."""
        try:
            result = subprocess.run(command, cwd=folder, text=True, capture_output=True, stdin=subprocess.DEVNULL, timeout=seconds)
        except subprocess.TimeoutExpired:
            return ""
        return "" if result.returncode else " ".join(result.stdout.split())

    def statuses(self):
        """Returns the status of every known session by id, or None when Claude cannot tell. Ended sessions have no status."""
        known = self._known()
        return None if known is None else {session["sessionId"]: session.get("status") for session in known}

    def idle(self):
        """Returns the ids of the sessions that wait for a new message, for example because the user pressed Esc."""
        return frozenset(session_id for session_id, status in (self.statuses() or {}).items() if status == "idle")

    @staticmethod
    def _known():
        try:
            result = subprocess.run([str(CLAUDE), "agents", "--json", "--all"], capture_output=True, text=True, timeout=LOOKUP_TIMEOUT_SECONDS)
            return None if result.returncode else json.loads(result.stdout)
        except (subprocess.TimeoutExpired, OSError, json.JSONDecodeError):
            return None

    @staticmethod
    def seconds_since_activity(session_id):
        """Counts what the user typed in the session's tab too. Returns None when the conversation was never saved."""
        transcript = next((HOME / ".claude/projects").glob(f"*/{session_id}.jsonl"), None)
        return time.time() - transcript.stat().st_mtime if transcript else None

    @staticmethod
    def stop(session_id):
        """Ends the hidden session. Its conversation stays saved."""
        subprocess.run([str(CLAUDE), "stop", session_id[:8]], capture_output=True, timeout=LOOKUP_TIMEOUT_SECONDS)

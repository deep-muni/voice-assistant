"""Files through which hidden sessions tell what they answered, and what they need approval for."""
import json
import shlex
import time

LONGEST_JOB_SECONDS = 2 * 60 * 60
SETTLING_SECONDS = 10
CHECK_SECONDS = 0.2


def report_to(answer_file, blocked_file):
    """Settings that save each final answer, and each wait for the user's approval, for Jarvis to read."""
    def save(file):
        path = shlex.quote(str(file))
        return [{"type": "command", "command": f"cat > {path}.new && mv {path}.new {path}"}]
    return {"promptSuggestionEnabled": False,
            "hooks": {"Stop": [{"hooks": save(answer_file)}],
                      "PermissionRequest": [{"hooks": save(blocked_file)}]}}


def read_answer(answer_file):
    """Takes the session's latest final answer, or None when there is none yet."""
    if not answer_file.exists():
        return None
    answer = json.loads(answer_file.read_text())["last_assistant_message"] or ""
    answer_file.unlink()
    return answer.strip()


def wait_for_answer(answer_file, blocked_file, seconds):
    """Returns None when the time is up or the session waits for the user's approval."""
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline and not blocked_file.exists():
        if (answer := read_answer(answer_file)) is not None:
            return " ".join(answer.split())
        time.sleep(CHECK_SECONDS)
    return None


def is_running(marker_file):
    """Old markers belong to sessions that ended without an answer."""
    return marker_file.exists() and time.time() - marker_file.stat().st_mtime < LONGEST_JOB_SECONDS


def has_stopped(marker_file, session_id, idle):
    """A session that only just got its work may still be idle."""
    return session_id in idle and time.time() - marker_file.stat().st_mtime > SETTLING_SECONDS

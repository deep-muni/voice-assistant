"""Asks aloud for the approval that a hidden Claude session waits for, and passes the answer on."""
import json
import re
import shlex

from jarvis.core.requests import SpokenError, speakable
from jarvis.core.work import Proposal

SEPARATORS = re.compile(r"&&|\|\||[;|\n]")
HARD_TO_JUDGE = re.compile(r"\$\(|`|<<|\bsudo\b|\beval\b|\bxargs\b|\b(ba|z)?sh\b|\bpython3?\b|\bnode\b|\s-[a-zA-Z]*[fF]\b|--force|--hard|--delete|--no-verify")
TOOLS_WITH_SUBCOMMANDS = ("git", "but", "az", "gh", "docker", "kubectl", "npm", "pnpm", "systemctl")
MAX_PROGRAMS = 3
MAX_DESCRIPTION_CHARACTERS = 90
SEE_IT = "I need your approval for something I can't sum up safely, sir. Say \"show me\" to check it."
ALREADY_ANSWERED = "That question is no longer open, sir."


def programs(command):
    """The programs that a plain command runs, or None when that is not clear enough to approve by ear."""
    if HARD_TO_JUDGE.search(command):
        return None
    found = []
    for part in SEPARATORS.split(command):
        try:
            words = shlex.split(part)
        except ValueError:
            return None
        if words:
            has_subcommand = words[0] in TOOLS_WITH_SUBCOMMANDS and len(words) > 1 and words[1].isalpha()
            found.append(" ".join(words[:2 if has_subcommand else 1]))
    distinct = list(dict.fromkeys(found))
    return distinct if distinct and len(distinct) <= MAX_PROGRAMS else None


def describe(tool, details):
    """One short phrase that says what will happen, or None when only the screen can show it properly."""
    if tool == "Bash":
        runs = programs(details.get("command", ""))
        if runs is None:
            return None
        return f"{speakable(details.get('description', ''))[:MAX_DESCRIPTION_CHARACTERS]}. It runs {speakable(' and '.join(runs))}"
    if tool.startswith("mcp__"):
        about = f" on PR {details['pullRequestId']}" if "pullRequestId" in details else ""
        return speakable(tool.split("__")[-1].replace("_", " ")) + about
    return f"{tool} {speakable(str(details['file_path']).rpartition('/')[2])}" if "file_path" in details else None


def read_approval(blocked_file, sessions):
    """Takes the approval that a session waits for, or None. Raises SpokenError when it has to be seen on screen."""
    if not blocked_file.exists():
        return None
    request = json.loads(blocked_file.read_text())
    blocked_file.unlink()
    details = request.get("tool_input", {})
    what = describe(request.get("tool_name", ""), details)
    if what is None:
        raise SpokenError(SEE_IT)
    on_screen = details.get("command") or details.get("file_path") or request["tool_name"].split("__")[-1]

    def answer(is_allowed, reply):
        return lambda: reply if sessions.answer_approval(request["session_id"], on_screen, is_allowed) else ALREADY_ANSWERED

    return Proposal(f"Approval needed, sir. {what}. Yes or no?", answer(True, "Approved, sir."), refuse=answer(False, "I won't, sir."))

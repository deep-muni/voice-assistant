"""The Claude conversation that decides what to answer. It has no tools; it asks for work with markers."""
import json
import os
import re
import subprocess
import threading
from datetime import datetime

from jarvis.core.lines import UNAVAILABLE
from jarvis.settings import CLAUDE, HOME, STATE_DIR

REPLY_TIMEOUT_SECONDS = 45
SMALL_MODEL = [str(CLAUDE), "-p", "--model", "haiku", "--no-session-persistence", "--strict-mcp-config", "--setting-sources", "",
               "--settings", '{"disableAllHooks": true}', "--tools", ""]

ACCOUNT_FILE = HOME / ".claude.json"
UNNAMED_ADDRESS = "the user's own address"

PERSONA = """You are a voice assistant in a spoken conversation. Your name is {name}.
You are your own character, not one from any film or book: calm, quick, warm, with understated dry humour. Address the user as "sir", sparingly.
Each message starts with the current date and time in brackets; use it when asked, and never mention it otherwise.
Everything you write is read aloud, so give only the highlight: one short spoken sentence, two at most. Never repeat the user's words or your own earlier answers.
Never use lists, markdown, code, emoji, URLs or stage directions.
The user's words come from speech recognition; if they seem garbled, ask briefly.
The user is a software developer who works in Claude Code. "Cloth", "cloud", "class" or "clock" session almost always means "Claude session".
You act by answering with a marker and nothing else. The system takes over from there.
{instructions}
- When the user wants you to wait, be quiet, stop listening for now or leave them alone, or is clearly talking to someone else: [[stand-by]]. This ends the conversation until they say your name.
Answer small talk and general knowledge yourself. Never say you cannot do something that a marker covers, and never pretend that something was done."""


def environment():
    """Marks Claude processes of the assistant, so that their own hooks stay silent."""
    return {**os.environ, "JARVIS_SPEAKING": "1"}


def persona(name, instructions):
    return PERSONA.format(name=name, instructions=instructions)


def own_address(account_file=ACCOUNT_FILE):
    """The address of the user's Claude account, which Claude sees in every conversation, or nothing when it is unknown."""
    try:
        return json.loads(account_file.read_text())["oauthAccount"]["emailAddress"]
    except (OSError, ValueError, KeyError, TypeError):
        return ""


def without_address(text, address):
    return re.sub(re.escape(address), UNNAMED_ADDRESS, text, flags=re.I) if address else text


def with_clock(text, now):
    return f"({now:%A, %d %B %Y, %H:%M}) {text}"


class Mind:
    """Remembers what was said until closed."""

    def __init__(self, system_prompt):
        self._address = own_address()
        self._process = self._start(system_prompt)

    @staticmethod
    def _start(system_prompt):
        command = [*SMALL_MODEL, "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--system-prompt", system_prompt]
        return subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True,
                                cwd=STATE_DIR, env=environment())

    def reply(self, text):
        message = {"type": "user", "message": {"role": "user", "content": with_clock(text, datetime.now())}}
        watchdog = threading.Timer(REPLY_TIMEOUT_SECONDS, self._process.kill)
        watchdog.start()
        try:
            self._process.stdin.write(json.dumps(message) + "\n")
            self._process.stdin.flush()
            for line in self._process.stdout:
                event = json.loads(line)
                if event.get("type") == "result":
                    return UNAVAILABLE if event.get("is_error") else without_address(event["result"], self._address)
        except (OSError, KeyError, json.JSONDecodeError):
            pass
        finally:
            watchdog.cancel()
        return UNAVAILABLE

    def close(self):
        self._process.kill()

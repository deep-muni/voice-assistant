"""Types messages into a hidden Claude session."""
import fcntl
import os
import pty
import re
import select
import signal
import struct
import termios
import time

import pyte

from jarvis.settings import CLAUDE

SENT, BUSY = "sent", "busy"
ROWS, COLUMNS = 45, 150
PASTE = b"\x1b[200~%s\x1b[201~"
ENTER = b"\r"
ESCAPE = b"\x1b"
YES_CHOSEN = re.compile(r"^\s*❯ 1\. Yes\b", re.M)
RECOGNISED_CHARACTERS = 60
OPENING_SECONDS = 6
SETTLING_SECONDS = 0.5
PROMPT = "❯"
FIRST_TYPING_COLUMN = 2
RULE = "─"
READ_BYTES = 65536


def message_box_row(lines):
    """The row of the message box, or None when something else is on screen, such as an approval question."""
    prompts = [row for row, line in enumerate(lines) if line.startswith(PROMPT)]
    if not prompts or not 0 < prompts[-1] < len(lines) - 1 or not lines[prompts[-1] - 1].startswith(RULE * 10):
        return None
    below = next((line for line in lines[prompts[-1] + 1:] if not line.startswith("  ") or not line.strip()), "")
    return prompts[-1] if below.startswith(RULE * 10) else None


def as_message(text):
    return " ".join("".join(character if character.isprintable() else " " for character in text).split()).lstrip("/!#@ ")


def without_spaces(text):
    return "".join(text.split())


class HiddenSession:
    """An invisible terminal attached to the session. Leaving it does not stop the session."""

    def __init__(self, session_id):
        self._process, self._terminal = pty.fork()
        if self._process == 0:
            environment = {name: value for name, value in os.environ.items() if not name.startswith("CLAUDE")}
            os.execve(CLAUDE, [str(CLAUDE), "attach", session_id[:8]], environment | {"TERM": "xterm-256color"})
        fcntl.ioctl(self._terminal, termios.TIOCSWINSZ, struct.pack("HHHH", ROWS, COLUMNS, 0, 0))
        self._screen = pyte.Screen(COLUMNS, ROWS)
        self._stream = pyte.ByteStream(self._screen)

    def _watch_for(self, seconds):
        """Follows the screen. Raises OSError when the session cannot be opened."""
        deadline = time.monotonic() + seconds
        while (remaining := deadline - time.monotonic()) > 0:
            if select.select([self._terminal], [], [], remaining)[0]:
                self._stream.feed(os.read(self._terminal, READ_BYTES))

    def _has_message_box(self):
        return message_box_row(self._screen.display) is not None

    def _is_box_empty(self):
        """The cursor stands before a grey suggestion, and after words that the user typed."""
        cursor = self._screen.cursor
        return message_box_row(self._screen.display) == cursor.y and cursor.x == FIRST_TYPING_COLUMN

    def type_message(self, text):
        deadline = time.monotonic() + OPENING_SECONDS
        while not self._has_message_box() and time.monotonic() < deadline:
            self._watch_for(SETTLING_SECONDS)
        self._watch_for(SETTLING_SECONDS)
        message = as_message(text)
        if not message or not self._is_box_empty():
            return BUSY
        os.write(self._terminal, PASTE % message.encode())
        self._watch_for(SETTLING_SECONDS)
        if not self._has_message_box():
            return BUSY
        os.write(self._terminal, ENTER)
        self._watch_for(SETTLING_SECONDS)
        return SENT

    def answer_approval(self, on_screen, is_allowed):
        """Answers only the question the user was asked about, and only while "Yes" is the marked choice."""
        deadline = time.monotonic() + OPENING_SECONDS
        while not self._asks_about(on_screen) and time.monotonic() < deadline:
            self._watch_for(SETTLING_SECONDS)
        self._watch_for(SETTLING_SECONDS)
        if not self._asks_about(on_screen):
            return BUSY
        os.write(self._terminal, ENTER if is_allowed else ESCAPE)
        self._watch_for(SETTLING_SECONDS)
        return SENT

    def _asks_about(self, on_screen):
        screen = "\n".join(self._screen.display)
        return bool(YES_CHOSEN.search(screen)) and without_spaces(on_screen)[:RECOGNISED_CHARACTERS] in without_spaces(screen)

    def close(self):
        os.kill(self._process, signal.SIGHUP)
        os.close(self._terminal)
        os.waitpid(self._process, 0)


def send(session_id, text):
    """Returns SENT or BUSY; raises OSError when there is no such hidden session."""
    session = HiddenSession(session_id)
    try:
        return session.type_message(text)
    finally:
        session.close()


def answer_approval(session_id, on_screen, is_allowed):
    """Returns SENT, or BUSY when another question or none is open; raises OSError when there is no such hidden session."""
    session = HiddenSession(session_id)
    try:
        return session.answer_approval(on_screen, is_allowed)
    finally:
        session.close()

"""The live log."""
import socket
import tempfile
import time
import unittest
from pathlib import Path

from jarvis.screen.journal import Journal


class LiveLogTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.path = Path(folder.name) / "log.sock"
        self.journal = Journal(self.path)
        self.addCleanup(self.journal.close)

    def _open_log(self):
        watcher = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        watcher.settimeout(2)
        self.addCleanup(watcher.close)
        watcher.connect(str(self.path))
        return watcher

    def test_shows_earlier_conversation_but_not_earlier_overheard_speech(self):
        self.journal.overheard("private chat")
        self.journal.write("You: hello")
        history = self._open_log().recv(4096).decode()
        self.assertIn("You: hello", history)
        self.assertNotIn("private chat", history)

    def test_shows_overheard_speech_while_the_log_is_open(self):
        self.journal.write("Ready")
        watcher = self._open_log()
        watcher.recv(4096)
        time.sleep(0.05)
        self.journal.overheard("nearby words")
        self.assertIn("nearby words", watcher.recv(4096).decode())

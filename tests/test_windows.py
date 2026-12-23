"""Scripts that keep running on the Windows side."""
import threading
import unittest
from unittest.mock import patch

from fake_process import Process

from jarvis.windows import ScriptWatch


class ScriptWatchTest(unittest.TestCase):
    def test_a_script_that_ends_is_started_again(self):
        heard, is_back = [], threading.Event()

        def note(line):
            heard.append(line)
            if line == "after":
                is_back.set()

        with (patch("jarvis.windows.start_powershell", side_effect=[Process("before\n"), Process("after\n"), *[Process()] * 50]),
              patch("jarvis.windows.RESTART_SECONDS", 0.01), self.assertLogs("jarvis", "WARNING")):
            watch = ScriptWatch("the test", "script", note)
            self.assertTrue(is_back.wait(2))
            watch.close()
        self.assertEqual(heard, ["before", "after"])

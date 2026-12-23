"""The popup on the Windows screen."""
import threading
import unittest
from unittest.mock import patch

from fake_process import Process

from jarvis.core.work import Job
from jarvis.screen.popup import Popup


class PopupTest(unittest.TestCase):
    def test_a_popup_that_was_lost_comes_back_with_the_running_work(self):
        first, second, clicked = Process(), Process("talk\n"), threading.Event()
        shown = threading.Event()
        second.write = lambda text: (second.received.append(text.strip()), shown.set())
        with (patch("jarvis.screen.popup.start_powershell", side_effect=[first, second, *[Process()] * 50]), patch("jarvis.screen.popup.RESTART_SECONDS", 0.05)):
            popup = Popup(*[lambda *_: None] * 4, clicked.set)
            popup.show_jobs([Job("Reviewing PR 7", kind="review", started_at=5)])
            self.assertTrue(shown.wait(2) and clicked.wait(2))
            popup.close()
        self.assertEqual(second.received, first.received)
        self.assertEqual(second.received, ["jobs|review\t5\t\tReviewing PR 7"])

"""Waking up, meetings, and news that arrives in the meantime."""
import unittest
from unittest.mock import patch

from fakes import FreeGuard, RecordingSpeaker, ScriptedEars, talk

from jarvis.core.lines import GREETING
from jarvis.core.requests import SpokenError
from jarvis.core.work import Desk, Proposal


class WakingTest(unittest.TestCase):
    def test_wakes_while_the_sentence_is_still_being_spoken(self):
        class Ears(ScriptedEars):
            def finished_sentence(self, chunk):
                self._is_name = chunk == "NAME"
                return None if self._is_name else chunk

            def hears_name(self): return self._is_name

        with patch("fakes.ScriptedEars", Ears):
            self.assertEqual(talk("NAME", "Jarvis, what time is it?")[0], ["answer to what time is it?"])

    def test_greets_when_nothing_follows_the_name(self):
        class Ears(ScriptedEars):
            def finished_sentence(self, chunk): return None
            def hears_name(self): return True

        with patch("fakes.ScriptedEars", Ears), patch("jarvis.core.assistant.WAKE_SENTENCE_SECONDS", -1):
            self.assertEqual(talk("NAME", "SILENCE")[0][0], GREETING)


class MeetingTest(unittest.TestCase):
    def _guard(self, *answers):
        class Guard(FreeGuard):
            left = list(answers)

            def is_busy(self): return self.left.pop(0) if self.left else False
        return patch("fakes.FreeGuard", Guard)

    def test_listens_again_after_a_meeting(self):
        with self._guard(True, True, False), patch("jarvis.core.assistant.time.sleep") as sleep:
            self.assertEqual(talk("Jarvis, hello")[0], ["answer to hello"])
        self.assertEqual(sleep.call_count, 1)

    def test_a_meeting_ends_the_conversation(self):
        with self._guard(False, False, True), patch("jarvis.core.assistant.time.sleep"):
            said, ignored, _ = talk("Jarvis, hello", "and tomorrow?")
        self.assertEqual((said, ignored), (["answer to hello"], ["and tomorrow?"]))


class NewsDesk(Desk):
    """Tells its news once the conversation has begun."""

    def __init__(self, approval):
        self.decisions = []
        self._approval = approval
        self._is_talking = False

    def find_errand(self, reply):
        self._is_talking = True

    def next_approval(self):
        if not self._is_talking or self._approval is None:
            return None
        approval, self._approval = self._approval, None
        if isinstance(approval, SpokenError):
            raise approval
        return approval


class NewsDuringConversationTest(unittest.TestCase):
    def test_an_approval_is_asked_in_the_running_conversation(self):
        decisions = []
        desk = NewsDesk(Proposal("Push it?", lambda: decisions.append("yes") or "Approved, sir."))
        said, _, _ = talk("Jarvis, hello", "Yes", desk=desk)
        self.assertEqual((said, decisions), (["answer to hello", "Push it?", "Approved, sir."], ["yes"]))

    def test_an_approval_that_must_be_seen_is_announced(self):
        said, _, _ = talk("Jarvis, hello", "thanks", desk=NewsDesk(SpokenError("Please look, sir.")))
        self.assertEqual(said, ["answer to hello", "Please look, sir.", "answer to thanks"])


class StuckPlayerTest(unittest.TestCase):
    def test_a_player_that_never_finishes_is_stopped(self):
        stopped = []

        class Speaker(RecordingSpeaker):
            def is_done(self): return False
            def stop(self): stopped.append(self.said[-1])

        with patch("fakes.RecordingSpeaker", Speaker), patch("jarvis.core.mouth.LATEST_END_SECONDS", -1):
            self.assertEqual(talk("Jarvis, hello")[0], ["answer to hello"])
        self.assertEqual(stopped, ["answer to hello"])

"""What counts as the user's yes, in a conversation."""
import threading
import unittest
from unittest.mock import patch

from fakes import Playback, RecordingSpeaker, ReviewingDesk, ScriptedMicrophone, talk

from jarvis.core.lines import CHECKING
from jarvis.core.work import Desk, Proposal


class ReviewByVoiceTest(unittest.TestCase):
    def test_starts_only_after_a_yes_to_the_question(self):
        desk = ReviewingDesk()
        said, _, _ = talk("Jarvis, review it", "yes please", desk=desk)
        self.assertEqual((said, desk.started), (["Shall I?", "started"], 1))

    def test_an_unclear_answer_drops_the_request(self):
        desk = ReviewingDesk()
        talk("Jarvis, review it", "hmm, what was that", "yes", desk=desk)
        self.assertEqual(desk.started, 0)

    def test_asking_again_for_the_same_harmless_job_starts_it(self):
        desk = ReviewingDesk(is_harmless=True)
        said, _, _ = talk("Jarvis, review it", "I would like one more review", desk=desk)
        self.assertEqual((said, desk.started), (["Shall I?", "started"], 1))

    def test_asking_again_for_a_job_that_others_see_still_needs_a_yes(self):
        desk = ReviewingDesk()
        talk("Jarvis, review it", "I would like one more review", desk=desk)
        self.assertEqual(desk.started, 0)

    def _answer_over_every_question(self, *answers, desk):
        interrupt = threading.Event()

        class Speaker(RecordingSpeaker):
            def is_done(self):
                if self.said[-1].endswith("Shall I?") and not interrupt.is_set():
                    interrupt.set()
                    return False
                return True

        class Microphone(ScriptedMicrophone):
            def read_unchanged(self): return None

        with patch("fakes.RecordingSpeaker", Speaker), patch("fakes.ScriptedMicrophone", Microphone):
            return talk("Jarvis, review it", *answers, desk=desk, interrupt_request=interrupt)[0]

    def test_a_yes_said_over_the_question_starts_a_harmless_job(self):
        desk = ReviewingDesk(is_harmless=True)
        self.assertEqual(self._answer_over_every_question("yes", desk=desk), ["Shall I?", "started"])

    def test_a_yes_said_over_the_question_is_checked_only_once_for_other_jobs(self):
        desk = ReviewingDesk()
        said = self._answer_over_every_question("yes", "yes", desk=desk)
        self.assertEqual(said, ["Shall I?", "Just to be sure, sir. Shall I?", "started"])

    def test_a_new_conversation_forgets_an_unanswered_question(self):
        desk = ReviewingDesk()
        talk("Jarvis, review it", "goodbye", "Jarvis, yes", desk=desk)
        self.assertEqual(desk.started, 0)

    def test_answers_a_question_about_the_findings_without_asking_for_a_yes(self):
        said, _, _ = talk("Jarvis, explain issue 4", desk=ReviewingDesk())
        self.assertEqual(said, [CHECKING, "it fails on retry"])

    def test_says_why_a_review_cannot_start(self):
        said, _, _ = talk("Jarvis, review unknown", desk=ReviewingDesk())
        self.assertEqual(said, ["not found"])

    def test_announces_a_finished_review_once_without_being_asked(self):
        said, _, _ = talk("someone talking", "someone else", desk=ReviewingDesk(["review is done"]))
        self.assertEqual(said, ["review is done"])


class ApprovingDesk(Desk):
    """A session waits for one approval."""

    def __init__(self):
        self.decisions = []
        self._approvals = [Proposal("Push it. Yes or no?", lambda: self._decide("yes"), refuse=lambda: self._decide("no"))]

    def _decide(self, decision):
        self.decisions.append(decision)
        return f"decided {decision}"

    def next_approval(self):
        return self._approvals.pop() if self._approvals else None


class ApprovalByVoiceTest(unittest.TestCase):
    def test_the_question_is_asked_unprompted_and_a_plain_answer_decides(self):
        for answer, decision in (("Yes", "yes"), ("No, don't", "no")):
            with self.subTest(answer):
                desk = ApprovingDesk()
                said, _, _ = talk(answer, desk=desk)
                self.assertEqual((said, desk.decisions), (["Push it. Yes or no?", f"decided {decision}"], [decision]))

    def test_anything_else_asks_again_and_decides_nothing(self):
        desk = ApprovingDesk()
        said, _, _ = talk("what is that about", desk=desk)
        self.assertTrue(said[-1].endswith("Push it. Yes or no?"))
        self.assertEqual(desk.decisions, [])

    def test_standing_by_or_a_video_decides_nothing(self):
        for answer, playback in (("Okay, stand by", None), ("Yes", Playback(3))):
            with self.subTest(answer):
                desk = ApprovingDesk()
                talk(answer, desk=desk, playback=playback)
                self.assertEqual(desk.decisions, [])

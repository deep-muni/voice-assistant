"""How a conversation starts, goes on and ends."""
import threading
import time
import unittest
from unittest.mock import patch

from fakes import EchoMind, Playback, RecordingSpeaker, ReviewingDesk, ScriptedEars, ScriptedMicrophone, talk

from jarvis.core.lines import FAREWELL, GREETING, NOT_UNDERSTOOD, TROUBLE
from jarvis.core.standby import StandBy, StandbySwitch
from jarvis.core.work import Desk


class ConversationTest(unittest.TestCase):
    def test_answers_the_request_said_together_with_the_name(self):
        said, _, _ = talk("Hey Jarvis, what time is it?")
        self.assertEqual(said, ["answer to what time is it?"])

    def test_greets_when_only_the_name_is_said(self):
        said, _, _ = talk("Jarvis.")
        self.assertEqual(said, [GREETING])

    def test_follow_up_does_not_need_the_name(self):
        said, _, _ = talk("Jarvis, hello", "and tomorrow?")
        self.assertEqual(said, ["answer to hello", "answer to and tomorrow?"])

    def test_ignores_speech_meant_for_someone_else(self):
        said, ignored, _ = talk("Travis finished the build.")
        self.assertEqual((said, ignored), ([], ["Travis finished the build."]))

    def test_goodbye_ends_the_conversation_but_keeps_listening(self):
        said, _, state = talk("Jarvis, goodbye")
        self.assertEqual((said, state), ([FAREWELL], "still listening"))

    def test_stop_listening_switches_it_off(self):
        said, _, state = talk("Jarvis, stop listening")
        self.assertEqual((said, state), ([FAREWELL], "stopped"))


class StandByTest(unittest.TestCase):
    def test_standing_by_means_only_the_name_is_heard(self):
        for request in ("No, just uh stand by.", "Okay, standby, Javis.", "Go to sleep", "please [[stand-by]]"):
            with self.subTest(request):
                said, ignored, _ = talk("Jarvis, hello", request, "yeah, tell me")
                self.assertEqual(said[-1], FAREWELL)
                self.assertEqual(ignored, ["yeah, tell me"])

    def test_work_that_mentions_standby_goes_on(self):
        said, _, _ = talk("Jarvis, is the standby server running")
        self.assertNotIn(FAREWELL, said)

    def test_humming_is_not_answered(self):
        said, _, _ = talk("Jarvis, hello", "Mm", "Hmm.", "uh")
        self.assertEqual(len(said), 1)


class StandbyButtonTest(unittest.TestCase):
    """Pressing the button works in every phase and leaves only the name to be heard."""

    def setUp(self):
        self.standby = StandbySwitch()

    def _press_when_saying(self, text):
        press = self.standby.request

        class Speaker(RecordingSpeaker):
            def play(self, line):
                super().play(line)
                if line == text:
                    press()
        return patch("fakes.RecordingSpeaker", Speaker)

    def test_while_speaking(self):
        with self._press_when_saying("answer to hello"):
            said, ignored, state = talk("Jarvis, hello", "and tomorrow?", "Jarvis, again", standby=self.standby)
        self.assertEqual((said, ignored, state), (["answer to hello", "answer to again"], ["and tomorrow?"], "still listening"))

    def test_while_listening(self):
        press = self.standby.request

        class Ears(ScriptedEars):
            def finished_sentence(self, chunk):
                if chunk == "PRESS":
                    press()
                    return None
                return chunk

        with patch("fakes.ScriptedEars", Ears):
            said, ignored, _ = talk("Jarvis, hello", "PRESS", "and tomorrow?", standby=self.standby)
        self.assertEqual((said, ignored), (["answer to hello"], ["and tomorrow?"]))

    def test_while_thinking_it_does_not_wait_for_the_answer(self):
        started_at = time.monotonic()
        threading.Timer(0.1, self.standby.request).start()
        with self.assertRaises(StandBy):
            self.standby.run(lambda: time.sleep(5))
        self.assertLess(time.monotonic() - started_at, 1)

    def test_work_that_goes_on_is_told_about_later(self):
        finished = threading.Event()
        self.standby.request()
        with self.assertRaises(StandBy):
            self.standby.run(lambda: finished.wait(2) and "The file is there.", tell_later=True)
        self.assertIsNone(self.standby.take_late_outcome())
        finished.set()
        deadline = time.monotonic() + 2
        while not (outcome := self.standby.take_late_outcome()) and time.monotonic() < deadline:
            time.sleep(0.01)
        self.assertEqual(outcome, "The file is there.")


class InterruptButtonTest(unittest.TestCase):
    def test_interrupting_stops_the_speech_and_keeps_listening(self):
        interrupt = threading.Event()
        stopped = []

        class Speaker(RecordingSpeaker):
            def play(self, line):
                super().play(line)
                self._is_long = line in ("answer to hello", "All passed, sir.")

            def is_done(self):
                if self._is_long:
                    interrupt.set()
                return not self._is_long

            def stop(self):
                stopped.append(self.said[-1])

        class Microphone(ScriptedMicrophone):
            def read_unchanged(self): return None

        with patch("fakes.RecordingSpeaker", Speaker), patch("fakes.ScriptedMicrophone", Microphone):
            said, _, _ = talk("Jarvis, hello", "and tomorrow?", interrupt_request=interrupt)
            self.assertEqual((said, stopped), (["answer to hello", "answer to and tomorrow?"], ["answer to hello"]))
            said, _, _ = talk("run them again", desk=ReviewingDesk(["All passed, sir."]), interrupt_request=interrupt)
            self.assertEqual(said, ["All passed, sir.", "answer to run them again"])


class ClickToTalkTest(unittest.TestCase):
    def test_a_click_starts_listening_without_the_name(self):
        click = threading.Event()

        class Ears(ScriptedEars):
            def finished_sentence(self, chunk):
                if chunk == "CLICK":
                    click.set()
                    return None
                return chunk

        with patch("fakes.ScriptedEars", Ears):
            said, ignored, _ = talk("not for you", "CLICK", "what time is it?", talk_request=click)
        self.assertEqual((said, ignored), (["answer to what time is it?"], ["not for you"]))


class VideoPlayingTest(unittest.TestCase):
    AD = "Download Google Antigravity today to start building yours."

    def test_a_voice_in_a_video_is_not_answered(self):
        said, ignored, _ = talk("Jarvis, hello", self.AD, playback=Playback(3))
        self.assertEqual((len(said), ignored), (1, [self.AD]))

    def test_the_user_is_heard_over_a_video_by_saying_the_name(self):
        said, _, _ = talk("Jarvis, hello", "Jarvis, what time is it?", playback=Playback(3))
        self.assertEqual(said[-1], "answer to what time is it?")

    def test_standing_by_is_not_a_yes(self):
        desk = ReviewingDesk()
        talk("Jarvis, review it", "Okay, standby, Javis.", desk=desk)
        self.assertEqual(desk.started, 0)

    def test_a_video_cannot_say_yes(self):
        desk = ReviewingDesk()
        talk("Jarvis, review it", "yes please", desk=desk, playback=Playback(3))
        self.assertEqual(desk.started, 0)


class FaultTest(unittest.TestCase):
    """Something unexpected must not end the assistant."""

    def setUp(self):
        silence = self.assertLogs("jarvis", "ERROR")
        self.log = silence.__enter__()
        self.addCleanup(silence.__exit__, None, None, None)

    def test_a_failing_desk_is_apologised_for_and_the_conversation_goes_on(self):
        class BrokenDesk(Desk):
            def find_errand(self, reply):
                return {}["secret words"] if "break" in reply else None

        said, _, state = talk("Jarvis, break", "hello", desk=BrokenDesk())
        self.assertEqual((said, state), ([TROUBLE, "answer to hello"], "still listening"))
        self.assertNotIn("secret words", self.log.output[0])

    def test_broken_news_does_not_stop_listening(self):
        class BrokenDesk(Desk):
            def next_announcement(self):
                raise ValueError

        said, _, _ = talk("someone else", "Jarvis, hello", desk=BrokenDesk())
        self.assertEqual(said, ["answer to hello"])
        self.assertEqual(len(self.log.output), 1)


class UnclearRequestTest(unittest.TestCase):
    def test_a_request_that_no_desk_knows_is_not_read_out(self):
        class Mind(EchoMind):
            def reply(self, text): return "[[dance]]"

        self.assertEqual(talk("Jarvis, dance", mind=Mind)[0], [NOT_UNDERSTOOD])


class ChangedWorkTest(unittest.TestCase):
    def test_the_mind_is_told_when_the_work_has_changed(self):
        class BusyDesk(Desk):
            situations = ["idle", "idle", "busy", "busy"]

            def situation(self): return self.situations.pop(0)

        said, _, _ = talk("Jarvis, one", "two", "three", desk=BusyDesk())
        self.assertEqual(said, ["answer to one", "answer to (busy) two", "answer to three"])

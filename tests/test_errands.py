"""Handing work to Claude sessions."""
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from fake_azure import FakeAzure
from fake_sessions import FakeSessions
from samples import PUSH

from jarvis.claude.permissions import POSTING_TOOLS
from jarvis.core.requests import SpokenError
from jarvis.desks.errand_instructions import errand_command
from jarvis.desks.errands import ErrandDesk
from jarvis.reviews.desk import ReviewDesk
from jarvis.reviews.store import ReviewStore


class ErrandTest(unittest.TestCase):
    """Any other work goes to hidden Claude sessions."""

    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.folder = Path(folder.name)
        self.sessions = FakeSessions()
        self.desk = ErrandDesk(self.folder, self.sessions, Path("Example"))
        do_not_wait = patch("jarvis.desks.work_session.ANSWER_WAIT_SECONDS", 0)
        do_not_wait.start()
        self.addCleanup(do_not_wait.stop)

    def _ask(self, *replies):
        return [self.desk.find_errand(reply)() for reply in replies]

    def _answer(self, number, text):
        (self.folder / str(number) / "answer").write_text(json.dumps({"last_assistant_message": text}))

    def _names(self, idle=frozenset()):
        return [job.name for job in self.desk.running(idle)]

    def test_unrelated_work_gets_its_own_session(self):
        self._ask("[[do: run the tests]]", "[[do: check the logs]]")
        self.assertEqual(len(self.sessions.started), 2)
        self.assertEqual(self.sessions.sent, [])
        self.assertEqual(self._names(), ["run the tests", "check the logs"])

    def test_a_follow_up_continues_the_session_it_belongs_to(self):
        self._ask("[[do: run the tests]]", "[[do: check the logs]]", "[[continue 1: only the slow ones]]")
        self.assertEqual([session for session, _ in self.sessions.sent], ["s-1"])
        self.assertEqual(len(self.sessions.started), 2)

    def test_a_follow_up_without_a_known_number_continues_the_latest_work(self):
        self._ask("[[do: run the tests]]", "[[continue 9: yes, go ahead]]", "[[continue: and again]]")
        self.assertEqual([session for session, _ in self.sessions.sent], ["s-1", "s-1"])

    def test_a_follow_up_to_an_ended_session_starts_a_new_one(self):
        self._ask("[[do: run the tests]]")
        self.sessions.has_ended = True
        self._ask("[[continue 1: run them again]]")
        self.assertEqual(len(self.sessions.started), 2)

    def test_a_quick_answer_is_returned_at_once(self):
        self.sessions.on_start = lambda: self._answer(1, "The file is there, sir.")
        with patch("jarvis.desks.work_session.ANSWER_WAIT_SECONDS", 1):
            self.assertEqual(self._ask("[[do: create a file]]"), ["The file is there, sir."])
        self.assertEqual(self._names(), [])

    def test_slow_work_is_announced_and_leaves_the_list_when_it_ends(self):
        self.assertIn("Still on it", self._ask("[[do: run the tests]]", "[[do: check the logs]]")[0])
        self._answer(1, "All passed, sir.")
        self.assertEqual(self._names(), ["check the logs"])
        self.assertEqual(self.desk.next_announcement(), "All passed, sir.")
        self.assertEqual(self._names(), ["check the logs"])
        self.assertIn("All passed, sir", self.desk.situation())

    def test_show_my_work_opens_the_session_that_needs_approval(self):
        self._ask("[[do: change it]]", "[[do: check the logs]]")
        (self.folder / "1/blocked").write_text(json.dumps(PUSH))
        self.assertIn("git push", self.desk.next_approval().question)
        self._ask("[[show-work]]", "[[show-work]]", "[[show-tasks]]")
        self.assertEqual(self.sessions.shown, ["s-1", "s-2", "all"])

    def test_changes_others_can_see_need_an_approval_but_reading_does_not(self):
        command = errand_command("x", Path("Example"), Path("a"), Path("b"))
        rules = json.loads(command[command.index("--settings") + 1])["permissions"]["ask"]
        self.assertLessEqual({*POSTING_TOOLS, "Bash(git push *)", "Bash(rm *)", "Bash(az * set-vote *)"}, set(rules))
        self.assertNotIn("Bash(az *)", rules)

    def test_downloads_and_other_risky_work_wait_for_a_yes(self):
        for task in ("do: Download Google Antigravity and set it up", "do: install docker", "do: push the branch", "continue 1: delete the old logs"):
            with self.subTest(task):
                self.assertIsNone(self.desk.find_errand(f"[[{task}]]"))
                self.assertIn("Shall I", self.desk.propose(f"[[{task}]]").question)
                self.assertIsNone(ReviewDesk(None, ReviewStore(self.folder), FakeAzure(), self.sessions).propose(f"[[{task}]]"))

    def test_harmless_work_starts_without_a_question(self):
        self.assertIsNotNone(self.desk.find_errand("[[do: list my open pull requests]]"))
        self.assertIsNone(self.desk.propose("[[do: list my open pull requests]]"))

    def test_work_the_user_stopped_is_no_longer_counted(self):
        self._ask("[[do: run the tests]]")
        self.assertEqual(self._names({"s-1"}), ["run the tests"])
        with patch("jarvis.desks.work_session.SETTLING_SECONDS", -1):
            self.assertEqual(self._names({"s-1"}), [])
            self.assertEqual(self._names({"another"}), ["run the tests"])

    def _close_unused(self, status, quiet_seconds):
        self.sessions.known_statuses, self.sessions.quiet_seconds = {"s-1": status}, quiet_seconds
        with patch("jarvis.desks.work_session.UNUSED_SECONDS", 0):
            self.desk.close_unused()
        return bool(self.sessions.stopped), (self.folder / "1").exists()

    def test_only_idle_unused_sessions_are_closed(self):
        self._ask("[[do: run the tests]]")
        self.assertEqual(self._close_unused("busy", 5), (False, True))
        self.assertEqual(self._close_unused("waiting", 5), (False, True))
        self.assertEqual(self._close_unused("idle", -1), (False, True))
        self.assertEqual(self._close_unused("idle", 5), (True, False))

    def test_nothing_is_closed_when_claude_cannot_tell_what_is_running(self):
        self._ask("[[do: run the tests]]")
        self.sessions.known_statuses = None
        with patch("jarvis.desks.work_session.UNUSED_SECONDS", -1):
            self.desk.close_unused()
        self.assertTrue((self.folder / "1").exists())

    def test_a_session_that_waits_for_the_user_takes_no_new_message(self):
        self._ask("[[do: run the tests]]")
        self.sessions.is_ready = False
        with self.assertRaisesRegex(SpokenError, "waiting for you"):
            self._ask("[[continue 1: only the slow ones]]")

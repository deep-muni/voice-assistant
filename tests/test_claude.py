"""Claude processes, played by small scripts."""
import json
import subprocess
import sys
import tempfile
import unittest
from datetime import datetime
from pathlib import Path
from unittest.mock import patch

from jarvis.claude.mind import Mind, own_address, with_clock
from jarvis.claude.sessions import Sessions
from jarvis.core.lines import UNAVAILABLE
from jarvis.core.requests import SpokenError

ANSWERS = """import json, sys
for line in sys.stdin:
    said = json.loads(line)["message"]["content"].split(") ")[1]
    if said == "crash": sys.exit()
    print(json.dumps({"type": "system"}), flush=True)
    print(json.dumps({"type": "result", "result": f"heard {said}", "is_error": said == "fail"}), flush=True)
"""


class MindTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        script = Path(folder.name) / "claude.py"
        script.write_text(ANSWERS)
        with (patch("jarvis.claude.mind.own_address", return_value="me@example.com"),
              patch("jarvis.claude.mind.SMALL_MODEL", [sys.executable, str(script)]), patch("jarvis.claude.mind.STATE_DIR", folder.name)):
            self.mind = Mind("be brief")
        self.addCleanup(self._close)

    def _close(self):
        self.mind.close()
        self.mind._process.communicate()

    def test_one_conversation_answers_several_messages(self):
        self.assertEqual([self.mind.reply("one"), self.mind.reply("two")], ["heard one", "heard two"])

    def test_the_users_own_address_never_leaves_the_conversation(self):
        self.assertEqual(self.mind.reply("mail Me@Example.com, not you@example.com"), "heard mail the user's own address, not you@example.com")

    def test_an_unknown_account_has_no_address(self):
        with tempfile.TemporaryDirectory() as folder:
            account = Path(folder) / "account.json"
            self.assertEqual(own_address(account), "")
            for content, address in (("{", ""), ('{"oauthAccount": null}', ""), ('{"oauthAccount": {"emailAddress": "a@b.co"}}', "a@b.co")):
                account.write_text(content)
                self.assertEqual(own_address(account), address)

    def test_a_failed_or_lost_answer_is_apologised_for(self):
        self.assertEqual([self.mind.reply(said) for said in ("fail", "crash", "one")], [UNAVAILABLE] * 3)


class ClockTest(unittest.TestCase):
    def test_every_message_carries_the_current_date_and_time(self):
        self.assertEqual(with_clock("what day is it?", datetime(2026, 12, 22, 19, 38)), "(Tuesday, 22 December 2026, 19:38) what day is it?")


def printing(output, returncode=0):
    return subprocess.CompletedProcess([], returncode, output)


class SessionsTest(unittest.TestCase):
    KNOWN = json.dumps([{"id": "abc", "sessionId": "abc-full", "status": "idle"}, {"id": "def", "sessionId": "def-full"}])

    def _with(self, *results):
        return patch("jarvis.claude.sessions.subprocess.run", side_effect=results), patch("jarvis.claude.sessions.write_script", return_value="script")

    def _start(self, *results):
        run, script = self._with(*results)
        with run, script:
            return Sessions().start("Review 7", "/repo", ["claude"])

    def test_a_started_session_is_known_by_its_full_id(self):
        self.assertEqual(self._start(printing("backgrounded · abc"), printing(self.KNOWN)), "abc-full")
        self.assertEqual(self._start(printing("backgrounded · abc"), printing("", 1)), "abc")

    def test_says_when_a_session_did_not_start(self):
        for result, reason in ((printing("command not found"), "couldn't start"), (subprocess.TimeoutExpired("claude", 1), "too long")):
            with self.subTest(reason), self.assertRaisesRegex(SpokenError, reason):
                self._start(result)

    def test_tells_idle_sessions_from_an_unknown_state(self):
        run, _ = self._with(printing(self.KNOWN), printing(self.KNOWN), printing("not json"))
        with run:
            self.assertEqual(Sessions().statuses(), {"abc-full": "idle", "def-full": None})
            self.assertEqual(Sessions().idle(), {"abc-full"})
            self.assertIsNone(Sessions().statuses())

    def test_a_question_that_fails_or_takes_too_long_has_no_answer(self):
        run, _ = self._with(printing("It\n fails."), printing("half", 1), subprocess.TimeoutExpired("claude", 1))
        with run:
            self.assertEqual([Sessions().ask(["claude"], "/repo", 1) for _ in range(3)], ["It fails.", "", ""])

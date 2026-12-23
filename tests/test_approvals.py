"""Asking for the approval that a hidden session waits for."""
import json
import tempfile
import unittest
from pathlib import Path

from fake_sessions import FakeSessions
from samples import PUSH

from jarvis.claude.approvals import ALREADY_ANSWERED, SEE_IT, describe, read_approval
from jarvis.core.requests import SpokenError


class ApprovalTest(unittest.TestCase):
    def test_a_plain_command_is_described_with_what_it_runs(self):
        self.assertEqual(describe("Bash", PUSH["tool_input"]), "Push the branch. It runs git push")
        self.assertEqual(describe("mcp__azure-devops__repo_reply_to_comment", {"pullRequestId": 7}), "repo reply to comment on PR 7")

    def test_what_cannot_be_judged_by_ear_must_be_seen(self):
        for command in ("sudo apt install x", "git push --force", "rm -rf build", "echo $(cat x)", "python3 x.py", "a; b; c; d", "git reset --hard"):
            with self.subTest(command):
                self.assertIsNone(describe("Bash", {"command": command, "description": "Tidy up"}))

    def test_a_request_that_must_be_seen_is_announced_as_such(self):
        with self.assertRaisesRegex(SpokenError, SEE_IT[:20]):
            self._read({**PUSH, "tool_input": {"command": "sudo reboot"}}, FakeSessions())

    def _read(self, request, sessions):
        with tempfile.TemporaryDirectory() as folder:
            blocked = Path(folder) / "blocked"
            blocked.write_text(json.dumps(request))
            return read_approval(blocked, sessions)

    def test_the_answer_goes_to_the_session_that_asked(self):
        sessions = FakeSessions()
        approval = self._read(PUSH, sessions)
        self.assertEqual((approval.start(), approval.refuse()), ("Approved, sir.", "I won't, sir."))
        self.assertEqual(sessions.answered, [("s-1", "git push origin fix", True), ("s-1", "git push origin fix", False)])

    def test_an_answer_that_came_too_late_is_not_called_approved(self):
        sessions = FakeSessions()
        sessions.is_ready = False
        self.assertEqual(self._read(PUSH, sessions).start(), ALREADY_ANSWERED)

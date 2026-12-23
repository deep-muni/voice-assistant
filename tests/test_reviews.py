"""Reviewing, posting and voting on pull requests."""
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from fake_azure import PULL_REQUEST, FakeAzure
from fake_sessions import FakeSessions
from samples import PUSH

from jarvis.claude.permissions import POSTING_TOOLS
from jarvis.core.requests import SpokenError
from jarvis.reviews.desk import ReviewDesk
from jarvis.reviews.findings import read_counts, spoken_counts
from jarvis.reviews.instructions import approval_rules
from jarvis.reviews.reviewer import Reviewer
from jarvis.reviews.store import ReviewStore

FINISHED = "bugs: 1, issues: 0, nits: 0\n"


class ReviewTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.folder = Path(folder.name)
        (self.folder / "Example").mkdir()
        self.store, self.sessions, self.azure = ReviewStore(self.folder), FakeSessions(), FakeAzure()
        self.desk = self._desk(self.azure)

    def _desk(self, azure):
        return ReviewDesk(Reviewer(self.store, azure, self.sessions, self.folder), self.store, azure, self.sessions)

    def _write(self, name, content):
        (self.folder / name).write_text(content)


class StartingTest(ReviewTest):
    def test_a_review_starts_hidden_after_a_yes_and_is_remembered(self):
        proposal = self.desk.propose("[[review 7]]")
        self.assertEqual((proposal.question, proposal.is_harmless), ("Review PR 7, keep the link. Shall I?", True))
        self.assertEqual(self.sessions.started, [])
        proposal.start()
        self.assertIn("--bg", self.sessions.started[0])
        self.assertEqual(self.store.reviewed(7).session_id, "s-1")

    def test_reviewing_again_keeps_the_earlier_findings(self):
        self.store.save(PULL_REQUEST)
        self._write("7.md", FINISHED)
        self.desk.propose("[[review 7]]").start()
        self.assertFalse(self.store.is_finished(7))
        self.assertEqual((self.folder / "7.previous.md").read_text(), FINISHED)

    def test_a_closed_pull_request_or_an_unknown_repo_is_not_reviewed(self):
        with self.assertRaisesRegex(SpokenError, "already completed"):
            self._desk(FakeAzure(status="completed")).propose("[[review 7]]")
        (self.folder / "Example").rmdir()
        with self.assertRaisesRegex(SpokenError, "don't have that repo"):
            self.desk.propose("[[review 7]]")


class PostingTest(ReviewTest):
    def setUp(self):
        super().setUp()
        self.store.save(PULL_REQUEST)

    def test_only_a_finished_review_can_be_posted(self):
        with self.assertRaisesRegex(SpokenError, "isn't finished"):
            self.desk.propose("[[post 7]]")

    def test_posting_continues_the_session_that_did_the_review(self):
        self._write("7.md", FINISHED)
        proposal = self.desk.propose("[[post 7: only 1]]")
        self.assertFalse(proposal.is_harmless)
        proposal.start()
        command = self.sessions.started[0]
        self.assertEqual(command[command.index("--resume") + 1], "session-1")
        self.assertIn("only 1", command[-1])
        self.assertIn("already posted", self.desk.propose("[[post 7]]").question)

    def test_posting_and_approving_become_one_question(self):
        self._write("7.md", FINISHED)
        proposal = self.desk.propose("[[post 7]] [[approve 7]]")
        self.assertEqual(proposal.question.count("Shall I?"), 1)
        proposal.start()
        self.assertEqual((len(self.sessions.started), self.azure.votes), (1, [(7, "approve")]))


class VotingTest(ReviewTest):
    def test_votes_only_after_the_yes(self):
        proposal = self.desk.propose("[[approve-with-suggestions 7]]")
        self.assertEqual(self.azure.votes, [])
        self.assertIn("in your name: PR 7, keep the link. I haven't reviewed it", proposal.question)
        self.assertIn("approved with suggestions", proposal.start())

    def test_the_question_tells_what_the_review_found(self):
        self.store.save(PULL_REQUEST)
        self.assertIn("still running", self.desk.propose("[[approve 7]]").question)
        self._write("7.md", FINISHED)
        self.assertIn("found 1 bug", self.desk.propose("[[approve 7]]").question)


class QuestionTest(ReviewTest):
    def setUp(self):
        super().setUp()
        self.store.save(PULL_REQUEST)

    def _ask(self):
        return self.desk.find_errand("[[ask: explain finding 1]]")()

    def test_a_running_review_gets_the_message(self):
        self.assertIn("passed that on", self._ask())
        self.assertEqual(self.sessions.sent, [("session-1", "By voice: explain finding 1")])

    def test_a_finished_review_answers(self):
        self._write("7.md", FINISHED)
        self.sessions.send = lambda *_: self._write("7.answer", json.dumps({"last_assistant_message": "It fails on a retry."})) or True
        self.assertEqual(self._ask(), "It fails on a retry.")

    def test_an_ended_session_answers_from_one_copy_that_is_used_again(self):
        self._write("7.md", FINISHED)
        self.sessions.has_ended = True
        self.assertEqual([self._ask(), self._ask()], ["It fails on a retry."] * 2)
        first, second = self.sessions.started
        self.assertEqual(second[second.index("--resume") + 1], first[first.index("--session-id") + 1])

    def test_says_when_the_session_cannot_be_typed_in_or_is_slow(self):
        self.sessions.is_ready = False
        with self.assertRaisesRegex(SpokenError, "can't type"):
            self._ask()
        self.sessions.is_ready = True
        self._write("7.md", FINISHED)
        with patch("jarvis.reviews.reviewer.ANSWER_TIMEOUT_SECONDS", 0), self.assertRaisesRegex(SpokenError, "taking a while"):
            self._ask()

    def test_the_mind_knows_about_the_latest_review(self):
        self.assertIn("PR 7, \"Title\". It is still running", self.desk.situation())


class NewsTest(ReviewTest):
    def test_announces_a_review_when_its_list_is_ready_but_not_old_ones(self):
        for name in ("7.json", "8.json", "8.md"):
            self._write(name, FINISHED)
        self.assertIsNone(self.desk.next_announcement())
        self._write("7.md", FINISHED)
        self.assertIn("PR 7 is done, sir: 1 bug", self.desk.next_announcement())
        self.assertIsNone(self.desk.next_announcement())

    def test_announces_a_finished_posting_once(self):
        self._write("7.post-result", json.dumps({"last_assistant_message": "- a.ts:3\n\nI posted 1 comment."}))
        self.assertEqual(self.desk.next_announcement(), "PR 7, sir. I posted 1 comment.")
        self.assertIsNone(self.desk.next_announcement())

    def test_asks_for_an_approval_once_and_shows_the_session_that_needs_it(self):
        self.store.save(PULL_REQUEST)
        self._write("7.blocked", json.dumps(PUSH))
        self.assertIn("git push", self.desk.next_approval().question)
        self.assertIsNone(self.desk.next_approval())
        for _ in range(2):
            self.desk.find_errand("[[show 7]]")()
        self.assertEqual(self.sessions.shown, ["s-1", "session-1"])


class RulesTest(unittest.TestCase):
    def test_a_review_needs_approval_to_post_push_or_edit_the_repo(self):
        rules = approval_rules("/repos/Example", may_post=False)["permissions"]["ask"]
        self.assertLessEqual({*POSTING_TOOLS, "Bash(git push *)", "Edit(//repos/Example/**)"}, set(rules))

    def test_posting_after_a_yes_still_cannot_push_or_edit(self):
        rules = approval_rules("/repos/Example", may_post=True)["permissions"]["ask"]
        self.assertFalse(set(POSTING_TOOLS) & set(rules))
        self.assertIn("Bash(git push *)", rules)


class CountsTest(unittest.TestCase):
    def test_counts_are_read_only_from_a_finished_list(self):
        with tempfile.TemporaryDirectory() as folder:
            findings = Path(folder) / "7.md"
            self.assertIsNone(read_counts(findings))
            findings.write_text("bugs: 1, iss")
            self.assertIsNone(read_counts(findings))
            findings.write_text("bugs: 1, issues: 0, nits: 3\n\n## Bugs")
            self.assertEqual(read_counts(findings), (1, 0, 3))

    def test_counts_sound_natural(self):
        self.assertEqual(spoken_counts((1, 2, 4)), "1 bug, 2 issues and 4 nits")
        self.assertEqual(spoken_counts((0, 0, 1)), "1 nit")
        self.assertEqual(spoken_counts((0, 0, 0)), "nothing to report")

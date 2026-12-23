"""The list of running work."""
import tempfile
import unittest
from pathlib import Path

from fake_azure import PULL_REQUEST, FakeAzure
from fake_sessions import FakeSessions

from jarvis.reviews.desk import ReviewDesk
from jarvis.reviews.reviewer import Reviewer
from jarvis.reviews.store import ReviewStore
from jarvis.screen.job_board import JobBoard


class JobCountTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.folder = Path(folder.name)
        (self.folder / "Example").mkdir()
        self.store, self.sessions = ReviewStore(self.folder), FakeSessions()
        self.store.save(PULL_REQUEST)
        self.desk = self._desk(FakeAzure())

    def _desk(self, azure):
        return ReviewDesk(Reviewer(self.store, azure, self.sessions, self.folder), self.store, azure, self.sessions)

    def _names(self):
        return [job.name for job in JobBoard(self.desk, self.sessions.idle).jobs()]

    def test_approving_during_a_review_counts_two_and_then_one(self):
        during = []

        self.desk = self._desk(FakeAzure(on_vote=lambda: during.extend(self._names())))
        self.desk.propose("[[approve 7]]").start()
        self.assertEqual(during, ["Reviewing PR 7", "Approving PR 7"])
        self.assertEqual(self._names(), ["Reviewing PR 7"])

    def test_a_finished_review_is_no_longer_counted(self):
        (self.folder / "7.md").write_text("bugs: 0, issues: 0, nits: 0\n")
        self.assertEqual(self._names(), [])

    def test_a_click_opens_the_chosen_session(self):
        (self.folder / "8.posting").write_text("session-2")
        board = JobBoard(self.desk, self.sessions.idle)
        for name in ("Reviewing PR 7", "Posting on PR 8", "Something else"):
            board.open(name)
        self.assertEqual(self.sessions.shown, ["session-1", "session-2"])

    def test_the_popup_is_told_only_about_changes(self):
        shown = []

        class Popup:
            def show_jobs(self, jobs): shown.append([job.name for job in jobs])

        board = JobBoard(self.desk, self.sessions.idle)
        for _ in range(2):
            board.refresh(Popup())
        (self.folder / "7.md").write_text("bugs: 0, issues: 0, nits: 0\n")
        board.refresh(Popup())
        self.assertEqual(shown, [["Reviewing PR 7"], []])

"""The jarvis command."""
import contextlib
import io
import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from fake_azure import PULL_REQUEST, FakeAzure

from jarvis import cli
from jarvis.app import Reviews, listen
from jarvis.core.requests import SpokenError
from jarvis.settings import load_settings


class FakeReviewer:
    def __init__(self):
        self.done = []

    def find(self, number): return PULL_REQUEST
    def start(self, pull_request): self.done.append(("review", pull_request.number))
    def show(self, pull_request): self.done.append(("show", pull_request.number))
    def post(self, pull_request, selection): self.done.append(("post", selection))


class FakeStore:
    def reviewed(self, number): return PULL_REQUEST

    def finished(self, number):
        if number != 7:
            raise SpokenError("I haven't reviewed that one yet, sir.")
        return PULL_REQUEST


class CommandTest(unittest.TestCase):
    def setUp(self):
        self.reviewer, self.azure = FakeReviewer(), FakeAzure()
        for change in (patch("jarvis.app.create_reviews", return_value=Reviews(FakeStore(), self.azure, self.reviewer, None)),
                       patch("jarvis.cli.set_up_log"), patch.dict(os.environ)):
            change.start()
            self.addCleanup(change.stop)
        os.environ.pop("JARVIS_SPEAKING", None)

    def _run(self, *arguments):
        """Returns how the command ended, or nothing when all went well."""
        with patch("sys.argv", ["jarvis", *arguments]), contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
            try:
                return cli.main()
            except SystemExit as end:
                return end.code

    def test_reviews_are_started_shown_and_posted(self):
        for arguments in (["review", "7"], ["show", "7"], ["post", "7"], ["post", "7", "only", "1"]):
            self.assertIsNone(self._run(*arguments))
        self.assertEqual(self.reviewer.done, [("review", 7), ("show", 7), ("post", "all of them"), ("post", "only 1")])

    def test_only_known_votes_are_cast(self):
        self.assertIsNone(self._run("approve", "7", "with", "suggestions"))
        self.assertIn("Use:", self._run("approve", "7", "maybe"))
        self.assertEqual(self.azure.votes, [(7, "approve-with-suggestions")])

    def test_mistakes_end_with_an_explanation(self):
        self.assertIn("haven't reviewed", self._run("post", "8"))
        for arguments in ([], ["dance"], ["review", "seven"]):
            with self.subTest(arguments):
                self.assertEqual(self._run(*arguments), 2)
        self.assertEqual(self.reviewer.done, [])

    def test_sessions_that_speak_for_the_assistant_stay_silent(self):
        os.environ["JARVIS_SPEAKING"] = "1"
        self.assertIsNone(self._run("review", "7"))
        self.assertEqual(self.reviewer.done, [])


class ListeningTest(unittest.TestCase):
    def test_names_what_is_not_installed_yet(self):
        with patch("jarvis.app.missing_files", return_value=["models/x"]), self.assertRaisesRegex(SystemExit, "Missing: models/x.*bin/setup"):
            listen(load_settings())

    def stop_by(self, error):
        with (tempfile.TemporaryDirectory() as folder, patch("jarvis.app.STATE_DIR", Path(folder)), patch("jarvis.app.missing_files", return_value=[]),
              patch("jarvis.app.signal.signal"), patch("jarvis.app.Journal"), patch("jarvis.app._create_assistant", side_effect=error),
              self.assertLogs("jarvis") as logs, self.assertRaises(SystemExit) as stopped):
            listen(load_settings())
        return stopped.exception.code, logs.output[0]

    def test_a_lost_microphone_is_recorded_as_the_reason_for_stopping(self):
        reason, logged = self.stop_by(ConnectionError("the microphone stopped sending audio"))
        self.assertEqual(reason, "Stopped: the microphone stopped sending audio")
        self.assertIn("the microphone stopped sending audio", logged)

    def test_an_unexpected_failure_is_recorded_without_what_was_said(self):
        reason, logged = self.stop_by(ValueError("the user said: my secret"))
        self.assertIn("listening failed: ValueError in ", logged)
        self.assertNotIn("secret", f"{reason} {logged}")

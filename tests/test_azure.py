"""Votes and the state of a pull request."""
import json
import subprocess
import unittest
from unittest.mock import patch

from jarvis.azure import Azure, describe_state
from jarvis.core.requests import SpokenError


def answering(result, returncode=0):
    return patch("jarvis.azure.subprocess.run", return_value=subprocess.CompletedProcess([], returncode, json.dumps(result)))


class AzureTest(unittest.TestCase):
    def setUp(self):
        self.azure = Azure("https://example.com/org", "Example")

    def test_votes_in_the_right_organisation(self):
        with answering({"vote": 5}) as run:
            self.azure.vote(7, "approve-with-suggestions")
        command = run.call_args.args[0]
        self.assertEqual(command[command.index("--vote") + 1], "approve-with-suggestions")
        self.assertEqual(command[command.index("--org") + 1], "https://example.com/org")

    def test_never_claims_a_vote_that_azure_did_not_record(self):
        with answering({"vote": 0}), self.assertRaisesRegex(SpokenError, "couldn't confirm"):
            self.azure.vote(7, "approve")

    def test_says_why_when_azure_refuses_or_stalls(self):
        with answering({}, returncode=1), self.assertRaisesRegex(SpokenError, "couldn't find PR 7"):
            self.azure.pull_request(7)
        with patch("jarvis.azure.subprocess.run", side_effect=subprocess.TimeoutExpired("az", 1)), self.assertRaisesRegex(SpokenError, "not answering"):
            self.azure.pull_request(7)

    def test_the_state_leaves_out_names_and_tells_about_new_commits(self):
        details = {"status": "active", "lastMergeSourceCommit": {"commitId": "b" * 40},
                   "reviewers": [{"vote": 5, "displayName": "Some Person"}]}
        threads = [{"status": "fixed", "comments": [{"content": "Broken here", "author": {"displayName": "Some Person"}}]}]
        state = describe_state(details, threads, "a" * 40)
        self.assertNotIn("Some Person", state)
        for expected in ("since the review: yes", "approved with suggestions", "[fixed]", "Broken here"):
            with self.subTest(expected):
                self.assertIn(expected, state)

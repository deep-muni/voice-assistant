"""Stands in for Azure DevOps."""
from jarvis.reviews.store import PullRequest

PULL_REQUEST = PullRequest(7, "Title", "Example", "fix/a", "main", "session-1")


class FakeAzure:
    def __init__(self, status="active", on_vote=lambda: None):
        self.votes = []
        self._status, self._on_vote = status, on_vote

    def pull_request(self, number):
        return {"status": self._status, "title": "feat(share): keep the link", "repository": {"name": "Example"}, "sourceRefName": "refs/heads/fix/a",
                "targetRefName": "refs/heads/main", "lastMergeSourceCommit": {"commitId": "c" * 40}, "reviewers": []}

    def pull_request_page(self, repository, number): return f"https://example.com/{repository}/{number}"
    def threads(self, repository, number): return []

    def vote(self, number, choice):
        self._on_vote()
        self.votes.append((number, choice))

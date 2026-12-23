"""Remembers each review in files, so that it survives a restart."""
import json
from dataclasses import asdict, dataclass
from pathlib import Path

from jarvis.core.requests import SpokenError
from jarvis.reviews.findings import read_counts


@dataclass(frozen=True)
class PullRequest:
    number: int
    title: str
    repository: str
    source: str
    target: str
    session_id: str
    commit: str = ""


@dataclass(frozen=True)
class ReviewFiles:
    findings: Path
    previous_findings: Path
    record: Path
    answer: Path
    blocked: Path
    posting: Path
    posted: Path
    post_result: Path


class ReviewStore:
    def __init__(self, folder):
        self.folder = folder

    def files(self, number):
        endings = ("md", "previous.md", "json", "answer", "blocked", "posting", "posted", "post-result")
        return ReviewFiles(*(self.folder / f"{number}.{ending}" for ending in endings))

    def begin(self, number):
        """Clears what an earlier review of the same pull request left, but keeps its findings."""
        self.folder.mkdir(exist_ok=True)
        files = self.files(number)
        if self.is_finished(number):
            files.findings.replace(files.previous_findings)
        for old in (files.findings, files.answer, files.posted, files.post_result, files.blocked, files.record):
            old.unlink(missing_ok=True)

    def save(self, pull_request):
        self.files(pull_request.number).record.write_text(json.dumps(asdict(pull_request)))

    def reviewed(self, number=None):
        """The given review, or the most recent one."""
        records = [self.files(number).record] if number is not None else sorted(self.folder.glob("*.json"), key=lambda record: record.stat().st_mtime)
        if not records or not records[-1].exists():
            raise SpokenError("I haven't reviewed that one yet, sir.")
        return PullRequest(**json.loads(records[-1].read_text()))

    def finished(self, number=None):
        pull_request = self.reviewed(number)
        if not self.is_finished(pull_request.number):
            raise SpokenError(f"The review of PR {pull_request.number} isn't finished yet, sir.")
        return pull_request

    def is_finished(self, number):
        return self.counts(number) is not None

    def counts(self, number):
        return read_counts(self.files(number).findings)

    def numbers(self, ending):
        """The pull requests that have a file with this ending."""
        return [int(file.name.partition(".")[0]) for file in sorted(self.folder.glob(f"[0-9]*.{ending}"))]

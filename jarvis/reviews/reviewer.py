"""Runs reviews in hidden Claude sessions, asks them about their findings and has them post."""
import uuid
from dataclasses import replace

from jarvis.azure import describe_state
from jarvis.claude.permissions import BY_VOICE
from jarvis.claude.reports import wait_for_answer
from jarvis.core.requests import SpokenError, highlight
from jarvis.reviews.instructions import ask_command, post_command, review_command
from jarvis.reviews.store import PullRequest

ANSWER_TIMEOUT_SECONDS = 120


class Reviewer:
    def __init__(self, store, azure, sessions, repositories):
        self._store, self._azure, self._sessions, self._repositories = store, azure, sessions, repositories
        self._question_sessions = {}

    def find(self, number):
        """Raises SpokenError for a pull request that cannot be reviewed here."""
        details = self._azure.pull_request(number)
        if details["status"] != "active":
            raise SpokenError(f"PR {number} is already {details['status']}, sir.")
        pull_request = PullRequest(number, details["title"], details["repository"]["name"], details["sourceRefName"].removeprefix("refs/heads/"),
                                   details["targetRefName"].removeprefix("refs/heads/"), "", details["lastMergeSourceCommit"]["commitId"])
        if not self._folder(pull_request).is_dir():
            raise SpokenError(f"PR {number} is in {pull_request.repository}, and I don't have that repo here, sir.")
        return pull_request

    def _folder(self, pull_request):
        return self._repositories / pull_request.repository

    def start(self, pull_request):
        self._store.begin(pull_request.number)
        page = self._azure.pull_request_page(pull_request.repository, pull_request.number)
        command = review_command(pull_request, self._folder(pull_request), self._store.files(pull_request.number), page)
        session_id = self._sessions.start(f"Review {pull_request.number}", self._folder(pull_request), command)
        self._store.save(replace(pull_request, session_id=session_id))

    def post(self, pull_request, selection):
        files = self._store.files(pull_request.number)
        files.post_result.unlink(missing_ok=True)
        command = post_command(pull_request, self._folder(pull_request), files, selection)
        session_id = self._sessions.start(f"Post {pull_request.number}", self._folder(pull_request), command)
        files.posted.write_text(selection)
        files.posting.write_text(session_id)

    def show(self, pull_request, session_id=None):
        self._sessions.show(f"Review {pull_request.number}", self._folder(pull_request), session_id or pull_request.session_id)

    def show_posting(self, number):
        self._sessions.show(f"Post {number}", self._repositories, self._store.files(number).posting.read_text())

    def state(self, number):
        """What the pull request looks like now, as text for a Claude session."""
        details = self._azure.pull_request(number)
        threads = self._azure.threads(details["repository"]["name"], number)
        reviewed_commit = self._store.reviewed(number).commit if self._store.files(number).record.exists() else ""
        return describe_state(details, threads, reviewed_commit)

    def answer(self, pull_request, question):
        """Types into the hidden session. When there is none, asks a copy of the conversation instead."""
        files = self._store.files(pull_request.number)
        files.answer.unlink(missing_ok=True)
        try:
            was_sent = self._sessions.send(pull_request.session_id, f"{BY_VOICE} {question}")
        except OSError:
            return self._answer_from_copy(self._store.finished(pull_request.number), question)
        if not was_sent:
            raise SpokenError("I can't type in the review session right now, sir. It may be waiting for your approval, or you have something typed there. Ask me to show it to you.")
        if not self._store.is_finished(pull_request.number):
            return "I've passed that on to the review, sir."
        answer = wait_for_answer(files.answer, files.blocked, ANSWER_TIMEOUT_SECONDS)
        if answer is None:
            raise SpokenError("That is taking a while, sir. Ask me to show you the review, and the answer will be there.")
        return highlight(answer, sentences=2)

    def _answer_from_copy(self, pull_request, question):
        """Follow-ups continue the same copy."""
        earlier = self._question_sessions.get(pull_request.session_id)
        copy = earlier or str(uuid.uuid4())
        session = ["--resume", copy] if earlier else ["--resume", pull_request.session_id, "--fork-session", "--session-id", copy]
        folder = self._folder(pull_request)
        command = ask_command(pull_request, folder, self._store.files(pull_request.number), question, session)
        answer = self._sessions.ask(command, folder, ANSWER_TIMEOUT_SECONDS)
        if not answer:
            raise SpokenError("I couldn't get an answer from the review, sir. Ask me to show you the review, and type it there.")
        self._question_sessions[pull_request.session_id] = copy
        return highlight(answer, sentences=2)

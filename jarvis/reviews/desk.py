"""Pull request reviews by voice."""
import json
import time
from functools import partial

from jarvis.azure import VOTE_NAMES, VOTES
from jarvis.claude.approvals import read_approval
from jarvis.claude.reports import has_stopped, is_running, read_answer
from jarvis.core.requests import SpokenError, find_requests, short_title, speakable
from jarvis.core.work import Desk, Job, Proposal
from jarvis.reviews.findings import spoken_counts

ERRANDS = ("ask", "show")
PROPOSED = ("review", "post", *VOTES)


class ReviewDesk(Desk):
    instructions = """"PR" may be misheard, for example as "Piard", "P R" or "beer".
- Review a pull request: [[review NUMBER]]. PR numbers have four digits and may be spoken in pieces, so "sixty three twelve" and "six three one two" are 6312. If no number was given, ask for it.
- Open a review on the user's screen, when asked to show or open it: [[show]] or [[show NUMBER]]. Reviews run hidden until then.
- Post the findings of a finished review on the pull request, when asked to post them: [[post]], or [[post NUMBER]]. If only some should be posted, say which: [[post: only 1 and 3]] or [[post: all except 2]].
- Approve a pull request in the user's name: [[approve]] or [[approve NUMBER]]; with suggestions: [[approve-with-suggestions]] or [[approve-with-suggestions NUMBER]]. Use these only when the user tells you to approve or vote, never as your own idea. Rejecting or merging is other work.
If the user asks to post and approve together, write both markers, the post one first.
- Pass a question or message to a review that is running or finished, including follow-ups such as "how do I fix it": [[ask: MESSAGE]], or [[ask NUMBER: MESSAGE]] if a PR was named. Write it out in full, such as [[ask: explain finding 4]] or [[ask: also check permissions]]. A question about a PR is always this job; only an instruction to review a PR starts a review. You have not seen the findings, so never answer these yourself."""

    def __init__(self, reviewer, store, azure, sessions):
        self._reviewer, self._store, self._azure, self._sessions = reviewer, store, azure, sessions
        self._awaited = set()
        self._blocked_sessions = {}
        self._votes = []

    def situation(self):
        try:
            latest = self._store.reviewed()
        except SpokenError:
            return "No pull request has been reviewed yet."
        progress = "finished" if self._store.is_finished(latest.number) else "still running"
        posted = ", and its findings were sent for posting" if self._store.files(latest.number).posted.exists() else ""
        return (f"The latest review is of PR {latest.number}, \"{speakable(latest.title)}\". It is {progress}{posted}. When the user gives no number, "
                f"they mean this one, for example in \"approve it\", \"are we good now\" or \"what is the status\". Pass such questions on with [[ask: ...]].")

    def find_errand(self, reply):
        request = next((request for request in find_requests(reply) if request.action in ERRANDS), None)
        if request is None:
            return None
        pull_request = self._store.reviewed(request.number)
        if request.action == "show":
            return lambda: self._show(pull_request)
        return lambda: self._reviewer.answer(pull_request, request.selection)

    def _show(self, pull_request):
        self._reviewer.show(pull_request, self._blocked_sessions.pop(pull_request.number, None))
        return "It's open in front of you, sir."

    def propose(self, reply):
        """Several requests in one reply become one question."""
        requests = [request for request in find_requests(reply) if request.action in PROPOSED]
        proposals = [self._propose(request) for request in requests]
        if not proposals:
            return None
        return Proposal(" ".join([*(proposal.question for proposal in proposals), "Shall I?"]),
                        lambda: " ".join(proposal.start() for proposal in proposals),
                        is_harmless=all(proposal.is_harmless for proposal in proposals))

    def _propose(self, request):
        if request.action == "post":
            return self._propose_posting(request)
        pull_request = self._reviewer.find(request.number or self._store.reviewed().number)
        return self._propose_vote(pull_request, request.action) if request.action in VOTES else self._propose_review(pull_request)

    def _propose_review(self, pull_request):
        again = " again" if self._store.files(pull_request.number).findings.exists() else ""
        return Proposal(f"Review PR {pull_request.number}{again}, {short_title(pull_request.title)}.", lambda: self._review(pull_request), is_harmless=True)

    def _propose_posting(self, request):
        pull_request = self._store.finished(request.number)
        again = "I have already posted there. " if self._store.files(pull_request.number).posted.exists() else ""
        return Proposal(f"{again}Post {request.selection} on PR {pull_request.number}, {short_title(pull_request.title)}.",
                        lambda: self._post(pull_request, request.selection))

    def _propose_vote(self, pull_request, choice):
        return Proposal(f"{choice.replace('-', ' ').capitalize()} in your name: PR {pull_request.number}, {short_title(pull_request.title)}. "
                        f"{self._review_outcome(pull_request)}", lambda: self._vote(pull_request, choice))

    def _review_outcome(self, current):
        try:
            reviewed = self._store.reviewed(current.number)
        except SpokenError:
            return "I haven't reviewed it."
        counts = self._store.counts(current.number)
        if counts is None:
            return "The review of it is still running."
        found = f"My review found {spoken_counts(counts)}."
        return found if reviewed.commit in ("", current.commit) else f"{found} There are new commits since then."

    def _review(self, pull_request):
        self._reviewer.start(pull_request)
        return "The review is running in the background, sir. I'll tell you when it's done."

    def _post(self, pull_request, selection):
        self._reviewer.post(pull_request, selection)
        return "Posting them now, sir. I'll tell you when they are up."

    def _vote(self, pull_request, choice):
        job = Job(f"Approving PR {pull_request.number}", kind="approve", started_at=time.time())
        self._votes.append(job)
        try:
            self._azure.vote(pull_request.number, choice)
        finally:
            self._votes.remove(job)
        return f"Done, sir. PR {pull_request.number} is {VOTE_NAMES[VOTES[choice]]}."

    def running(self, idle_sessions=frozenset()):
        return [*self._running_reviews(idle_sessions), *self._running_posts(idle_sessions), *self._votes]

    def _running_reviews(self, idle_sessions):
        for number in self._store.numbers("json"):
            record = self._store.files(number).record
            if not is_running(record) or self._store.is_finished(number):
                continue
            pull_request = self._store.reviewed(number)
            if not has_stopped(record, pull_request.session_id, idle_sessions):
                yield Job(f"Reviewing PR {number}", partial(self._show, pull_request), "review", record.stat().st_mtime)

    def _running_posts(self, idle_sessions):
        for number in self._store.numbers("posting"):
            posting = self._store.files(number).posting
            if is_running(posting) and not has_stopped(posting, posting.read_text(), idle_sessions):
                yield Job(f"Posting on PR {number}", partial(self._reviewer.show_posting, number), "post", posting.stat().st_mtime)

    def next_announcement(self):
        """Tells once about each finished review and finished posting."""
        return self._finished_review() or self._finished_posting()

    def _finished_review(self):
        for number in self._store.numbers("json"):
            counts = self._store.counts(number)
            if counts is None:
                self._awaited.add(number)
            elif number in self._awaited:
                self._awaited.remove(number)
                return f"The review of PR {number} is done, sir: {spoken_counts(counts)}."
        return None

    def _finished_posting(self):
        for number in self._store.numbers("post-result"):
            files = self._store.files(number)
            message = read_answer(files.post_result)
            files.posting.unlink(missing_ok=True)
            return f"PR {number}, sir. {speakable(message.splitlines()[-1])}" if message else None
        return None

    def next_approval(self):
        """Takes the next approval that a review or posting session waits for."""
        for number in self._store.numbers("blocked"):
            blocked = self._store.files(number).blocked
            self._blocked_sessions[number] = json.loads(blocked.read_text())["session_id"]
            return read_approval(blocked, self._sessions)
        return None

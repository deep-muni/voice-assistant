"""Hands any other work to hidden Claude sessions: unrelated work gets its own session, follow-ups continue the one they belong to."""
import re

from jarvis.core.lines import STILL_WORKING
from jarvis.core.requests import EVERYTHING, SpokenError, find_requests, shorten, speakable
from jarvis.core.work import Desk, Proposal
from jarvis.desks.work_session import WorkSession

MAX_QUESTION_CHARACTERS = 90
WORK = ("do", "continue")
SHOWING = ("show-work", "show-tasks")
RISKY = re.compile(r"\b(download|(un)?install|upgrade|delete|remove|buy|order|pay|subscribe|sign up|send|e-?mail|publish|deploy|push|merge)", re.I)


class ErrandDesk(Desk):
    instructions = """- Any other work or question that needs files, commands, tickets, pull requests, servers, the web or current facts: [[do: TASK]]. A Claude session with all the user's tools does it. Every [[do]] starts a new session that knows nothing yet, so write the task out in full, with what was said before if it matters. Write a task without the user's name, email address or other personal details.
- If the user answers, corrects, changes or asks more about work that a session already did or is doing, continue that session: [[continue NUMBER: MESSAGE]], such as [[continue 2: yes, go ahead]]. The numbers are in the list of work sessions. Use [[do]] for anything unrelated; when you cannot tell, continue the latest session.
- To put a work session on screen, when asked to see your work: [[show-work]] or [[show-work NUMBER]].
- To list everything running in the background: [[show-tasks]]."""

    def __init__(self, folder, sessions, workplace):
        self._folder, self._claude, self._workplace = folder, sessions, workplace
        self._blocked_number = None

    def _sessions(self):
        """The most recently used one comes last."""
        sessions = [WorkSession(folder, self._claude, self._workplace) for folder in self._folder.iterdir() if folder.name.isdecimal()]
        return sorted((session for session in sessions if session.is_started()), key=WorkSession.last_used_at)

    def _find(self, number):
        """A follow-up without a known number belongs to the latest work."""
        sessions = self._sessions()
        return next((session for session in sessions if session.number == number), sessions[-1] if sessions else None)

    def situation(self):
        sessions = self._sessions()
        if not sessions:
            return "There are no work sessions yet."
        return "Work sessions, the latest last: " + " ".join(session.describe() for session in sessions)

    def find_errand(self, reply):
        request = next((request for request in find_requests(reply) if request.action in (*WORK, *SHOWING)), None)
        if request is None:
            return None
        if request.action == "show-work":
            return lambda: self._show(request.number)
        if request.action == "show-tasks":
            return self._show_tasks
        if request.selection == EVERYTHING or RISKY.search(request.selection):
            return None
        return lambda: self._do(request)

    def propose(self, reply):
        """Asks before work that a misheard sentence, or a voice in a video, must not start."""
        request = next((request for request in find_requests(reply) if request.action in WORK), None)
        if request is None or not RISKY.search(request.selection):
            return None
        question = shorten(speakable(request.selection), MAX_QUESTION_CHARACTERS)
        return Proposal(f"{question}. Shall I, sir?", lambda: self._do(request))

    def _do(self, request):
        session = self._find(request.number) if request.action == "continue" else None
        if session is None or not session.pass_on(request.selection):
            session = self._start(request.selection)
        answer = session.wait()
        if answer is None and session.is_blocked():
            return ""
        return answer or STILL_WORKING

    def _start(self, task):
        numbers = [int(folder.name) for folder in self._folder.iterdir() if folder.name.isdecimal()]
        return WorkSession.start(self._folder / str(max(numbers, default=0) + 1), self._claude, self._workplace, task)

    def _show(self, number):
        session = self._find(number or self._blocked_number)
        if session is None:
            raise SpokenError("I have no work to show, sir.")
        self._blocked_number = None
        session.show()
        return "It's open in front of you, sir."

    def _show_tasks(self):
        self._claude.show_all()
        return "Here is everything that's running, sir."

    def running(self, idle_sessions=frozenset()):
        return [job for session in self._sessions() for job in session.running(idle_sessions)]

    def next_announcement(self):
        return next((answer for session in self._sessions() if (answer := session.take_answer())), None)

    def next_approval(self):
        """Takes the next approval that a work session waits for."""
        for session in self._sessions():
            if session.is_blocked():
                self._blocked_number = session.number
                return session.take_approval()
        return None

    def close_unused(self):
        statuses = self._claude.statuses()
        for session in self._sessions() if statuses is not None else []:
            session.close_if_unused(statuses)

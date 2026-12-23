"""One hidden Claude session and the requests it was given, kept in a numbered folder."""
import json
import shutil
import time

from jarvis.claude.approvals import read_approval
from jarvis.claude.permissions import BY_VOICE
from jarvis.claude.reports import LONGEST_JOB_SECONDS, SETTLING_SECONDS, read_answer, wait_for_answer
from jarvis.core.requests import SpokenError, highlight, speakable
from jarvis.core.work import Job
from jarvis.desks.errand_instructions import errand_command

ANSWER_WAIT_SECONDS = 20
UNUSED_SECONDS = 60 * 60
REMEMBERED_CHARACTERS = 300


class WorkSession:
    """One hidden Claude session and the requests it was given, kept in a numbered folder."""

    def __init__(self, folder, sessions, workplace):
        self.number = int(folder.name)
        self._folder, self._sessions, self._workplace = folder, sessions, workplace
        self._session_file, self._answer_file, self._blocked_file = (folder / name for name in ("session", "answer", "blocked"))
        self._tasks_file, self._topic_file, self._said_file = (folder / name for name in ("tasks.json", "topic", "said"))

    @classmethod
    def start(cls, folder, sessions, workplace, task):
        folder.mkdir(parents=True)
        session = cls(folder, sessions, workplace)
        try:
            command = errand_command(task, workplace, session._answer_file, session._blocked_file)
            session._session_file.write_text(sessions.start(f"Errand {session.number}", workplace, command))
        except SpokenError:
            shutil.rmtree(folder)
            raise
        session._topic_file.write_text(speakable(task))
        session._remember(task)
        return session

    @property
    def session_id(self):
        return self._session_file.read_text()

    def is_started(self):
        return self._tasks_file.exists()

    def last_used_at(self):
        return self._tasks_file.stat().st_mtime

    def pass_on(self, task):
        """Returns False when the session no longer exists."""
        for old in (self._answer_file, self._blocked_file):
            old.unlink(missing_ok=True)
        if not self.running(self._sessions.idle()):
            self._save_tasks([])
        try:
            was_sent = self._sessions.send(self.session_id, f"{BY_VOICE} {task}")
        except OSError:
            return False
        if not was_sent:
            raise SpokenError("That work session is waiting for you, sir. Say \"show me your work\" to see it.")
        self._remember(task)
        return True

    def wait(self):
        answer = wait_for_answer(self._answer_file, self._blocked_file, ANSWER_WAIT_SECONDS)
        return None if answer is None else self._finish(answer)

    def take_answer(self):
        answer = read_answer(self._answer_file)
        return self._finish(" ".join(answer.split())) if answer else None

    def is_blocked(self):
        return self._blocked_file.exists()

    def take_approval(self):
        return read_approval(self._blocked_file, self._sessions)

    def _finish(self, answer):
        """Any other requests are still queued in the session, or were answered together with this one and end when it goes idle."""
        self._save_tasks(self._tasks()[1:])
        self._said_file.write_text(speakable(answer)[:REMEMBERED_CHARACTERS])
        return highlight(answer)

    def _tasks(self):
        return json.loads(self._tasks_file.read_text()) if self._tasks_file.exists() else []

    def _remember(self, task):
        self._save_tasks([*self._tasks(), {"name": speakable(task), "started_at": time.time()}])

    def _save_tasks(self, tasks):
        unfinished = self._tasks_file.with_suffix(".new")
        unfinished.write_text(json.dumps(tasks))
        unfinished.replace(self._tasks_file)

    def running(self, idle=frozenset()):
        tasks = self._tasks()
        if not tasks:
            return []
        latest_age = time.time() - tasks[-1]["started_at"]
        is_idle = self.session_id in idle and latest_age > SETTLING_SECONDS
        if is_idle or latest_age > LONGEST_JOB_SECONDS:
            return []
        unanswered = tasks[1:] if self._answer_file.exists() else tasks
        return [Job(task["name"], self.show, "work", task["started_at"]) for task in unanswered]

    def show(self):
        self._sessions.show(f"Jarvis work {self.number}", self._workplace, self.session_id)

    def describe(self):
        said = f"it last said \"{self._said_file.read_text()}\"" if self._said_file.exists() else "it has not answered yet"
        return f"Session {self.number} is about \"{self._topic_file.read_text()}\"; {said}."

    def close_if_unused(self, statuses):
        """Leaves a session alone while it works, waits for the user, or has something left to tell."""
        if self._answer_file.exists() or self._blocked_file.exists() or time.time() - self.last_used_at() < UNUSED_SECONDS:
            return
        status, quiet_seconds = statuses.get(self.session_id), self._sessions.seconds_since_activity(self.session_id)
        if status not in (None, "idle") or (quiet_seconds is not None and quiet_seconds < UNUSED_SECONDS):
            return
        if status == "idle":
            self._sessions.stop(self.session_id)
        shutil.rmtree(self._folder)

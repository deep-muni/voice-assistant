"""Keeps the running work on the popup, and opens it when clicked."""
import threading
import time

from jarvis.core.faults import keep_doing
from jarvis.core.requests import SpokenError

CHECK_SECONDS = 0.4
IDLE_CHECK_SECONDS = 4


class JobBoard:
    def __init__(self, desk, idle_sessions):
        self._desk, self._find_idle_sessions = desk, idle_sessions
        self._idle_sessions: frozenset[str] = frozenset()
        self._idle_checked_at = 0.0
        self._shown = []

    def jobs(self):
        return self._desk.running(self._idle_sessions)

    def open(self, name):
        try:
            job = next((job for job in self.jobs() if job.name == name and job.open), None)
            if job:
                job.open()
        except SpokenError:
            pass

    def keep_showing(self, popup):
        threading.Thread(target=keep_doing, args=("showing the running work", lambda: self.refresh(popup), CHECK_SECONDS), daemon=True).start()

    def refresh(self, popup):
        jobs = self.jobs()
        described = [(job.name, job.started_at) for job in jobs]
        if described != self._shown:
            popup.show_jobs(jobs)
            self._shown = described
        if (jobs or self._idle_sessions) and time.monotonic() - self._idle_checked_at > IDLE_CHECK_SECONDS:
            self._idle_sessions = self._find_idle_sessions()
            self._idle_checked_at = time.monotonic()

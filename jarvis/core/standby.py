"""Lets the user send the assistant to stand by at any moment, even while it waits for Claude."""
import queue
import threading

from jarvis.core.requests import SpokenError

CHECK_SECONDS = 0.05


class StandBy(Exception):
    """The user wants the assistant to be quiet until it hears its name."""


class StandbySwitch:
    def __init__(self):
        self._requested = threading.Event()
        self._lock = threading.Lock()
        self._late_outcomes = []

    def request(self):
        self._requested.set()

    def reset(self):
        self._requested.clear()

    def is_requested(self):
        return self._requested.is_set()

    def check(self):
        if self._requested.is_set():
            raise StandBy

    def run(self, work, tell_later=False):
        """Returns the outcome of the work. On stand by it raises StandBy at once; the work goes on and can be told about later."""
        done: queue.Queue[tuple] = queue.Queue()
        abandoned = threading.Event()

        def finish():
            try:
                outcome, error = work(), None
            except Exception as problem:
                outcome, error = None, problem
            with self._lock:
                if not abandoned.is_set():
                    done.put((outcome, error))
                elif tell_later and (error is None or isinstance(error, SpokenError)):
                    self._late_outcomes.append(outcome if error is None else str(error))

        threading.Thread(target=finish, daemon=True).start()
        while not self._requested.is_set():
            try:
                outcome, error = done.get(timeout=CHECK_SECONDS)
            except queue.Empty:
                continue
            if error:
                raise error
            return outcome
        with self._lock:
            abandoned.set()
            if tell_later and not done.empty():
                outcome, error = done.get()
                self._late_outcomes += [outcome] if error is None else []
        raise StandBy

    def take_late_outcome(self):
        with self._lock:
            return self._late_outcomes.pop(0) if self._late_outcomes else None

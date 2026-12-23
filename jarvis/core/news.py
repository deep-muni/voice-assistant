"""What running work has to tell the user without being asked."""
import time

from jarvis.core.faults import REST_AFTER_FAULT_SECONDS, record
from jarvis.core.lines import STILL_WORKING
from jarvis.core.requests import SpokenError


class News:
    def __init__(self, desk, standby):
        self._desk, self._standby = desk, standby
        self._rests_until = 0.0

    def take_approval(self):
        """Raises SpokenError when the user has to see the question on screen."""
        return self._take(self._desk.next_approval)

    def take_announcement(self):
        late = self._standby.take_late_outcome()
        return late if late and late != STILL_WORKING else self._take(self._desk.next_announcement)

    def _take(self, action):
        if time.monotonic() < self._rests_until:
            return None
        try:
            return action()
        except SpokenError:
            raise
        except Exception as error:
            record("checking for news", error)
            self._rests_until = time.monotonic() + REST_AFTER_FAULT_SECONDS
            return None

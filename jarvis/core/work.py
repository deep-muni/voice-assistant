"""How the conversation asks for work, without knowing who does it."""
from collections.abc import Callable
from dataclasses import dataclass


@dataclass(frozen=True)
class Proposal:
    """Something to do once the user clearly says yes, and to refuse after a clear no if it can be refused."""
    question: str
    start: Callable[[], str]
    is_harmless: bool = False
    refuse: Callable[[], str] | None = None


@dataclass(frozen=True)
class Job:
    name: str
    open: Callable[[], None] | None = None
    kind: str = "work"
    started_at: float = 0.0


class Desk:
    """One area of work. The mind asks for work with markers, such as [[review 12]]; each desk handles the markers it explains."""

    instructions = ""

    def situation(self) -> str:
        """What the mind should know about this work."""
        return ""

    def find_errand(self, reply: str) -> Callable[[], str] | None:
        """A function for a request that needs no yes. It returns what to say."""
        return None

    def propose(self, reply: str) -> Proposal | None:
        """A question for a request that must not start before a yes."""
        return None

    def running(self, idle_sessions: frozenset[str] = frozenset()) -> list[Job]:
        return []

    def next_announcement(self) -> str | None:
        """Takes the next thing to say without being asked."""
        return None

    def next_approval(self) -> Proposal | None:
        """Takes the next approval that running work waits for."""
        return None


class FrontDesk(Desk):
    """Passes each request to the first desk that can handle it."""

    def __init__(self, *desks: Desk):
        self._desks = desks
        self.instructions = "\n".join(desk.instructions for desk in desks if desk.instructions)

    def situation(self):
        return "\n".join(filter(None, (desk.situation() for desk in self._desks)))

    def find_errand(self, reply):
        return next(filter(None, (desk.find_errand(reply) for desk in self._desks)), None)

    def propose(self, reply):
        return next(filter(None, (desk.propose(reply) for desk in self._desks)), None)

    def running(self, idle_sessions=frozenset()):
        return [job for desk in self._desks for job in desk.running(idle_sessions)]

    def next_announcement(self):
        return next(filter(None, (desk.next_announcement() for desk in self._desks)), None)

    def next_approval(self):
        return next(filter(None, (desk.next_approval() for desk in self._desks)), None)

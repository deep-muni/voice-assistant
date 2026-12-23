"""One conversation: passes words to the mind and its requests to the desk, with the user's clear yes in between."""
from jarvis.core.faults import record
from jarvis.core.lines import CHECKING, GREETING, NOT_UNDERSTOOD, TROUBLE
from jarvis.core.ports import State
from jarvis.core.requests import SpokenError, find_requests, is_clear_no, is_clear_yes
from jarvis.core.standby import StandBy

STAND_BY = "stand-by"
JOB_STARTED = "(The confirmed job has started; do not offer it again.) "


class Dialogue:
    def __init__(self, create_mind, desk, mouth, screen, standby, pending=None):
        self._desk, self._mouth, self._screen, self._standby = desk, mouth, screen, standby
        self.pending = pending
        self._double_checked = None
        self._told_situation = self._situation()
        self._news = ""
        self._mind = create_mind(self._told_situation)

    def close(self):
        self._mind.close()

    def respond(self, sentence):
        """Returns what to say, which may be nothing, or None to stand by. An answer other than yes drops the pending question."""
        pending, self.pending = self.pending, None
        if not sentence:
            return GREETING
        self._screen.show(State.THINKING)
        try:
            if pending and is_clear_yes(sentence):
                return self._confirm(pending)
            if pending and pending.refuse and is_clear_no(sentence):
                return self._standby.run(pending.refuse, tell_later=True)
            return self._think(sentence, pending)
        except SpokenError as error:
            return str(error)
        except StandBy:
            raise
        except Exception as error:
            record("answering", error)
            return TROUBLE

    def _confirm(self, pending):
        """A yes said over the question may belong to something else, so work that others can see is checked once more."""
        if self._mouth.was_interrupted and not pending.is_harmless and self._double_checked is not pending:
            self.pending = self._double_checked = pending
            return f"Just to be sure, sir. {pending.question}"
        return self._start(pending)

    def _start(self, pending):
        outcome = self._standby.run(pending.start, tell_later=True)
        self._news = JOB_STARTED
        return outcome

    def _think(self, sentence, pending):
        reply = self._ask_mind(sentence)
        requests = find_requests(reply)
        if any(request.action == STAND_BY for request in requests):
            return None
        errand = self._standby.run(lambda: self._desk.find_errand(reply))
        if errand:
            self._mouth.say(CHECKING)
            self._screen.show(State.THINKING)
            return self._standby.run(errand, tell_later=True)
        proposal = self._standby.run(lambda: self._desk.propose(reply))
        if proposal:
            return self._put_forward(proposal, pending)
        answer = NOT_UNDERSTOOD if requests else reply
        if pending and pending.refuse:
            self.pending = pending
            return f"{answer} {pending.question}"
        return answer

    def _put_forward(self, proposal, previous):
        """Asking again for the same harmless job is as good as a yes."""
        if previous and previous.is_harmless and previous.question == proposal.question:
            return self._start(previous)
        self.pending = proposal
        return proposal.question

    def _ask_mind(self, sentence):
        message = f"{self._news}{self._changes()}{sentence}"
        reply = self._standby.run(lambda: self._mind.reply(message))
        self._news = ""
        return reply

    def _changes(self):
        """Tells the mind about its work whenever that has changed."""
        situation = self._situation()
        if situation == self._told_situation:
            return ""
        self._told_situation = situation
        return f"({situation}) "

    def _situation(self):
        try:
            return self._desk.situation()
        except Exception as error:
            record("describing the work", error)
            return ""

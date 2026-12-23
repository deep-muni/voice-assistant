"""Waits for the name, then holds a conversation until goodbye or silence."""
import time

from jarvis.core.dialogue import Dialogue
from jarvis.core.lines import FAREWELL, GO_ON
from jarvis.core.mouth import Mouth
from jarvis.core.news import News
from jarvis.core.ports import Buttons, CreateMind, Devices, State
from jarvis.core.requests import SpokenError, is_filler, is_goodbye, is_shutdown
from jarvis.core.standby import StandBy
from jarvis.core.work import Desk

WAKE_SENTENCE_SECONDS = 4
INTERRUPTION_SILENCE_SECONDS = 3
SPEECH_LEAD_SECONDS = 1.0
OWN_VOICE_TAIL_SECONDS = 0.7
PLAYBACK_SECONDS = 0.4


class Assistant:
    def __init__(self, name: str, silence_seconds: float, devices: Devices, buttons: Buttons, desk: Desk, create_mind: CreateMind):
        self._name, self._silence_seconds = name, silence_seconds
        self._ears, self._microphone, self._guard = devices.ears, devices.microphone, devices.guard
        self._playback, self._screen, self._journal = devices.playback, devices.screen, devices.journal
        self._buttons, self._desk, self._create_mind = buttons, desk, create_mind
        self._mouth = Mouth(name, devices, buttons)
        self._news = News(desk, buttons.standby)
        self._approval = None
        self._was_clicked = False

    def run(self):
        """Returns when the user asks to stop listening."""
        self._journal.write(f'Ready. Say "{self._name}" to start talking.')
        while True:
            self._wait_until_free()
            self._buttons.standby.reset()
            self._buttons.talk.clear()
            try:
                sentence = self._wait_to_be_addressed()
                if sentence is not None and not self._converse(sentence):
                    return
            except StandBy:
                self._journal.write("(standing by)")

    def _wait_until_free(self):
        if self._guard.is_busy():
            self._microphone.close()
            self._screen.show(State.PAUSED)
            self._journal.write("(paused: another app may be using the microphone)")
            while self._guard.is_busy():
                time.sleep(1)
            self._journal.write("(listening again)")
        self._microphone.open()

    def _wait_to_be_addressed(self):
        """Returns the sentence that came with the name, or None when a meeting starts."""
        self._ears.forget()
        self._screen.show(State.WAITING)
        while not self._guard.is_busy():
            self._buttons.standby.check()
            if self._starts_without_name():
                return ""
            sentence = self._ears.finished_sentence(self._microphone.read())
            if sentence is None and self._ears.hears_name():
                self._acknowledge()
                return self._rest_of_sentence()
            if sentence and self._ears.is_addressed(sentence):
                self._acknowledge()
                return self._ears.without_name(sentence)
            if sentence:
                self._journal.overheard(sentence)
        return None

    def _starts_without_name(self):
        """A click starts a conversation, and so does an approval, so that a plain yes is heard."""
        if not self._buttons.talk.is_set():
            self._tell_news(State.WAITING)
        if self._approval:
            return True
        self._was_clicked = self._buttons.talk.is_set()
        return self._was_clicked

    def _rest_of_sentence(self):
        woken_at = time.monotonic()
        while not self._guard.is_busy():
            self._buttons.standby.check()
            sentence = self._ears.finished_sentence(self._microphone.read())
            self._screen.show_level(self._microphone.level)
            has_gone_quiet = time.monotonic() - woken_at > WAKE_SENTENCE_SECONDS and not self._ears.is_speech_in_progress()
            if sentence is not None or has_gone_quiet:
                return self._ears.without_name(sentence or "")
        return None

    def _acknowledge(self):
        self._screen.chime()
        self._screen.show(State.HEARING)

    def _tell_news(self, state):
        """Returns whether something was said. An approval is only taken here, and asked in a conversation."""
        try:
            self._approval = self._news.take_approval()
        except SpokenError as error:
            self._mouth.say(str(error))
            self._screen.show(state)
            return True
        announcement = None if self._approval else self._news.take_announcement()
        if not announcement:
            return False
        self._mouth.say(announcement, can_interrupt=state is State.HEARING)
        if self._mouth.was_interrupted and state is State.WAITING:
            self._buttons.talk.set()
        self._screen.show(state)
        return True

    def _converse(self, sentence):
        """Talks until goodbye or silence. Returns False when asked to stop listening."""
        self._journal.write("— conversation started —")
        approval, self._approval = self._approval, None
        dialogue = Dialogue(self._create_mind, self._desk, self._mouth, self._screen, self._buttons.standby, approval)
        try:
            if self._was_clicked:
                self._was_clicked = False
                self._acknowledge()
                self._mouth.fell_silent()
                sentence = self._next_sentence(dialogue)
            elif approval:
                self._mouth.say(approval.question)
                sentence = self._next_sentence(dialogue)
            while sentence is not None:
                self._journal.write(f"You:    {sentence or '…'}")
                reply = None if is_goodbye(sentence) else dialogue.respond(sentence)
                if reply != "":
                    self._mouth.say(FAREWELL if reply is None else reply)
                if reply is None:
                    return not is_shutdown(sentence)
                sentence = self._next_sentence(dialogue)
            return True
        finally:
            dialogue.close()
            self._journal.write("— conversation ended —")

    def _next_sentence(self, dialogue):
        """Returns the next sentence, or None after a long silence or when a meeting starts."""
        self._screen.show(State.HEARING)
        ends_at = time.monotonic() + self._silence_seconds
        prompt_at = time.monotonic() + INTERRUPTION_SILENCE_SECONDS if self._mouth.was_interrupted else None
        speech_started_at = None
        while time.monotonic() < ends_at or self._ears.is_speech_in_progress():
            self._buttons.standby.check()
            if self._guard.is_busy():
                return None
            if not self._ears.is_speech_in_progress() and not dialogue.pending and self._interject(dialogue):
                ends_at = time.monotonic() + self._silence_seconds
            if sentence := self._hear(speech_started_at):
                return sentence
            if self._ears.is_speech_in_progress():
                speech_started_at, prompt_at = speech_started_at or time.monotonic(), None
                continue
            speech_started_at = None
            if prompt_at and time.monotonic() > prompt_at:
                self._mouth.say(GO_ON)
                self._screen.show(State.HEARING)
                prompt_at, ends_at = None, time.monotonic() + self._silence_seconds
        return None

    def _interject(self, dialogue):
        """Tells news during a conversation. Returns whether something was said."""
        was_said = self._tell_news(State.HEARING)
        if not self._approval:
            return was_said
        dialogue.pending, self._approval = self._approval, None
        self._mouth.say(dialogue.pending.question)
        self._screen.show(State.HEARING)
        return True

    def _hear(self, speech_started_at):
        """Returns what the user said, or nothing while there is only silence, humming or a playing video."""
        heard = self._ears.finished_sentence(self._microphone.read()) or ""
        self._screen.show_level(self._microphone.level)
        if heard and self._is_from_playback(heard, speech_started_at):
            self._journal.overheard(heard)
            self._screen.show(State.NAME_NEEDED)
            return ""
        sentence = self._ears.without_name(heard)
        return "" if is_filler(sentence) else sentence

    def _is_from_playback(self, sentence, speech_started_at):
        """While a video plays, only a sentence that starts with the assistant's name counts as the user's."""
        if self._ears.is_addressed(sentence):
            return False
        started_at = (speech_started_at or time.monotonic()) - SPEECH_LEAD_SECONDS
        own_voice_ended_at = self._mouth.stopped_at + OWN_VOICE_TAIL_SECONDS
        return self._playback.seconds_played_since(max(started_at, own_voice_ended_at)) >= PLAYBACK_SECONDS

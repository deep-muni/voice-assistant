"""Stand-ins for the microphone, speaker, screen and Claude, and a scripted conversation with the assistant."""
import threading

from jarvis.core.assistant import Assistant
from jarvis.core.names import is_addressed, without_name
from jarvis.core.ports import Buttons, Devices
from jarvis.core.requests import SpokenError
from jarvis.core.standby import StandbySwitch
from jarvis.core.work import Desk, Proposal

SILENCE_SECONDS = 0.05


class ScriptedMicrophone:
    """Each item is a finished sentence; running out of them ends the test like Ctrl+C."""

    def __init__(self, *sentences):
        self._sentences = list(sentences)

    def open(self): pass
    def close(self): pass
    def discard_pending(self): pass
    def put_back(self, chunks): pass
    level = 0

    def read(self):
        if not self._sentences:
            raise KeyboardInterrupt
        return self._sentences.pop(0)


class ScriptedEars:
    def forget(self): pass
    def is_speech_in_progress(self): return False
    def hears_name(self): return False
    def finished_sentence(self, chunk): return chunk
    def is_addressed(self, text): return is_addressed(text, "Jarvis")
    def without_name(self, text): return without_name(text, "Jarvis")


class FreeGuard:
    def is_busy(self): return False


class EchoMind:
    def __init__(self, situation): pass
    def reply(self, text): return f"answer to {text}"
    def close(self): pass


class SilentIndicator:
    def show(self, state): pass
    def show_level(self, level): pass
    def chime(self): pass


class RecordingSpeaker:
    def __init__(self): self.said = []
    def voice(self, text): return text, None
    def play(self, line): self.said.append(line)
    def is_done(self): return True
    def stop(self): pass


class Playback:
    def __init__(self, seconds): self._seconds = seconds
    def seconds_played_since(self, moment): return self._seconds


class RecordingJournal:
    def __init__(self): self.ignored = []
    def write(self, text): pass
    def overheard(self, text): self.ignored.append(text)


class ReviewingDesk(Desk):
    """Proposes a review for any sentence that mentions one."""

    def __init__(self, announcements=(), is_harmless=False):
        self.started = 0
        self._is_harmless = is_harmless
        self._announcements = list(announcements)

    def find_errand(self, reply):
        return (lambda: "it fails on retry") if "explain" in reply else None

    def propose(self, reply):
        if "unknown" in reply:
            raise SpokenError("not found")
        return Proposal("Shall I?", self._start, self._is_harmless) if "review" in reply else None

    def _start(self):
        self.started += 1
        return "started"

    def next_announcement(self):
        return self._announcements.pop(0) if self._announcements else None


def talk(*sentences, desk=None, playback=None, standby=None, talk_request=None, interrupt_request=None, mind=EchoMind):
    """Returns what the assistant said, what it ignored and how it ended."""
    speaker, journal = RecordingSpeaker(), RecordingJournal()
    devices = Devices(ScriptedEars(), ScriptedMicrophone(*sentences), speaker, FreeGuard(), playback or Playback(0), SilentIndicator(), journal)
    buttons = Buttons(interrupt_request or threading.Event(), talk_request or threading.Event(), standby or StandbySwitch())
    try:
        Assistant("Jarvis", SILENCE_SECONDS, devices, buttons, desk or Desk(), mind).run()
        return speaker.said, journal.ignored, "stopped"
    except KeyboardInterrupt:
        return speaker.said, journal.ignored, "still listening"

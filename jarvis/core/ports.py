"""What the conversation needs from the outside world. Anything that fits can take the place of the real thing."""
from collections.abc import Callable, Iterable
from dataclasses import dataclass
from enum import Enum
from threading import Event
from typing import Any, Protocol

import numpy as np

from jarvis.core.standby import StandbySwitch

SAMPLE_RATE = 16000
Sound = np.ndarray


class State(Enum):
    STARTING = "Starting"
    PAUSED = "Paused, another app may be using the microphone"
    WAITING = "Say Jarvis"
    HEARING = "Listening"
    NAME_NEEDED = "Sound is playing. Start with “Jarvis”"
    THINKING = "Thinking"
    SPEAKING = "Speaking"


class Ears(Protocol):
    def forget(self) -> None: ...
    def is_speech_in_progress(self) -> bool: ...
    def finished_sentence(self, chunk: Sound) -> str | None: ...
    def hears_name(self) -> bool: ...
    def is_addressed(self, text: str) -> bool: ...
    def without_name(self, text: str) -> str: ...


class Microphone(Protocol):
    level: float

    def open(self) -> None: ...
    def read(self) -> Sound: ...
    def read_unchanged(self) -> Sound: ...
    def put_back(self, chunks: Iterable[Sound]) -> None: ...
    def discard_pending(self) -> None: ...
    def close(self) -> None: ...


class Speaker(Protocol):
    def voice(self, text: str) -> tuple[Any, Sound | None]: ...
    def play(self, line: Any) -> None: ...
    def is_done(self) -> bool: ...
    def stop(self) -> None: ...


class MeetingGuard(Protocol):
    def is_busy(self) -> bool: ...


class Playback(Protocol):
    def seconds_played_since(self, moment: float) -> float: ...


class Screen(Protocol):
    def show(self, state: State) -> None: ...
    def show_level(self, level: float) -> None: ...
    def chime(self) -> None: ...


class Journal(Protocol):
    def write(self, text: str) -> None: ...
    def overheard(self, text: str) -> None: ...


class Mind(Protocol):
    def reply(self, text: str) -> str: ...
    def close(self) -> None: ...


CreateMind = Callable[[str], Mind]


@dataclass(frozen=True)
class Devices:
    ears: Ears
    microphone: Microphone
    speaker: Speaker
    guard: MeetingGuard
    playback: Playback
    screen: Screen
    journal: Journal


@dataclass(frozen=True)
class Buttons:
    interrupt: Event
    talk: Event
    standby: StandbySwitch

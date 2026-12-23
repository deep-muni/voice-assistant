"""Notices the user talking over the assistant by listening in the pauses of its own speech."""
import numpy as np

from jarvis.core.ports import SAMPLE_RATE

FRAMES_PER_SECOND = 100
FRAME = SAMPLE_RATE // FRAMES_PER_SECOND
SILENCE_RATIO = 0.03
ROOM_ECHO_FRAMES = 9
EARLY_FRAMES = 5
MIN_LISTENING_FRAMES = 8
PAUSE_RATIO = 0.06
SHORT_PAUSE_FRAMES = 8
PAUSE_FRAMES = 32
RECENT_FRAMES = 25
MIN_LOUDNESS = 0.002
TALKING_SHARE = 0.7
ALIGNMENT_FRAMES = 150
MAX_DELAY_FRAMES = 300
MIN_ALIGNMENT = 0.6


def loudness(samples, frame=FRAME):
    whole = len(samples) // frame * frame
    return np.sqrt((samples[:whole].reshape(-1, frame) ** 2).mean(axis=1))


def _runs(marks):
    return np.flatnonzero(np.diff(np.concatenate([[False], marks, [False]]).astype(int))).reshape(-1, 2)


def with_longer_pauses(samples, rate):
    """Stretches the assistant's short pauses, so that there are enough moments to hear the user."""
    frame = rate // FRAMES_PER_SECOND
    own = loudness(samples, frame)
    parts, position = [], 0
    for start, end in _runs(own < own.max() * PAUSE_RATIO):
        if start and SHORT_PAUSE_FRAMES <= end - start < PAUSE_FRAMES:
            middle = (start + end) // 2 * frame
            parts += [samples[position:middle], np.zeros((PAUSE_FRAMES - (end - start)) * frame, dtype=samples.dtype)]
            position = middle
    return np.concatenate([*parts, samples[position:]])


def listening_frames(own_loudness):
    """Marks the frames in which the assistant is silent and the room echo has faded."""
    is_silent = own_loudness < own_loudness.max() * SILENCE_RATIO
    marks = np.zeros(len(is_silent), dtype=bool)
    for start, end in _runs(is_silent):
        if end - EARLY_FRAMES - start - ROOM_ECHO_FRAMES >= MIN_LISTENING_FRAMES:
            marks[start + ROOM_ECHO_FRAMES:end - EARLY_FRAMES] = True
    return marks


class InterruptionDetector:
    """Give it the microphone sound from the moment playback was requested."""

    def __init__(self, own_speech):
        self._own = loudness(own_speech)
        self._marks = listening_frames(self._own)
        self._heard = np.empty(0)

    def hears_user(self, chunk):
        self._heard = np.concatenate([self._heard, loudness(chunk)])
        delay = self._delay()
        if delay is None:
            return False
        now = len(self._heard) - delay
        window = self._marks[max(0, now - RECENT_FRAMES):now]
        frames = self._heard[-len(window):][window] if len(window) else window
        return len(frames) >= MIN_LISTENING_FRAMES and (frames > MIN_LOUDNESS).mean() >= TALKING_SHARE

    def _delay(self):
        """How many frames the microphone runs behind the speech, or None while that is unclear."""
        recent = self._heard[-600:]
        start = len(self._heard) - len(recent)
        best: tuple[float, int | None] = (MIN_ALIGNMENT, None)
        for delay in range(0, min(MAX_DELAY_FRAMES, len(self._heard) - ALIGNMENT_FRAMES)):
            first = max(start, delay)
            own = self._own[first - delay:len(self._heard) - delay]
            heard = self._heard[first:first + len(own)]
            if len(own) < ALIGNMENT_FRAMES or not own.any():
                continue
            match = np.corrcoef(np.sqrt(own), np.sqrt(heard))[0, 1]
            best = max(best, (match, delay), key=lambda pair: pair[0])
        return best[1]

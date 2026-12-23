"""Says things aloud and lets the user interrupt."""
import time

from jarvis.core.interruption import InterruptionDetector
from jarvis.core.ports import SAMPLE_RATE, Buttons, Devices, Sound, State

INTERRUPTION_CHUNKS = 4
LATEST_END_SECONDS = 10


class Mouth:
    def __init__(self, name: str, devices: Devices, buttons: Buttons):
        self._name, self._devices, self._buttons = name, devices, buttons
        self.was_interrupted = False
        self.stopped_at = 0.0

    def say(self, text, can_interrupt=True):
        """Raises StandBy when the user pressed stand by meanwhile."""
        devices = self._devices
        devices.journal.write(f"{self._name}: {text}")
        devices.screen.show(State.SPEAKING)
        line, sound = self._buttons.standby.run(lambda: devices.speaker.voice(text))
        devices.speaker.play(line)
        devices.microphone.discard_pending()
        self._buttons.interrupt.clear()
        self.was_interrupted, spoken_over = self._wait_until_said(sound, can_interrupt)
        devices.ears.forget()
        devices.microphone.discard_pending()
        if self.was_interrupted:
            devices.speaker.stop()
            devices.journal.write("(interrupted)")
            devices.microphone.put_back(spoken_over)
        self.fell_silent()
        self._buttons.standby.check()

    def fell_silent(self):
        self.stopped_at = time.monotonic()

    def _wait_until_said(self, sound, can_interrupt):
        """Returns whether the user interrupted, by click or by talking, and the last moments heard of that talking."""
        detector = InterruptionDetector(sound) if can_interrupt and sound is not None else None
        ends_by = time.monotonic() + LATEST_END_SECONDS + (0 if sound is None else len(sound) / SAMPLE_RATE)
        recent: list[Sound] = []
        while not self._devices.speaker.is_done():
            if time.monotonic() > ends_by:
                self._devices.speaker.stop()
                break
            chunk = self._devices.microphone.read_unchanged()
            recent = [*recent, chunk][-INTERRUPTION_CHUNKS:]
            if self._buttons.interrupt.is_set() or self._buttons.standby.is_requested():
                return True, []
            if detector and detector.hears_user(chunk):
                return True, recent
        return False, []

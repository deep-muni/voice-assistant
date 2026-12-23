"""Hears the assistant's name and turns speech into text, all on this machine."""
import numpy as np
import sherpa_onnx

from jarvis.core.names import is_addressed, without_name
from jarvis.core.ports import SAMPLE_RATE
from jarvis.settings import MODELS_DIR

RECOGNISER = MODELS_DIR / "sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8"
VOICE_DETECTOR = MODELS_DIR / "silero_vad.onnx"
KEPT_SECONDS = 35
SENTENCE_LEAD_SECONDS = 0.6
NAME_LEAD_SECONDS = 0.8
NAME_CHECK_SAMPLES = SAMPLE_RATE // 5
NAME_MUST_COME_WITHIN_SECONDS = 1.6


class RecentSound:
    """Keeps the last seconds of sound, addressed by their position since the start."""

    def __init__(self):
        self._samples = np.zeros(0, dtype=np.float32)
        self.end = 0

    def add(self, chunk):
        self._samples = np.concatenate([self._samples, chunk])[-KEPT_SECONDS * SAMPLE_RATE:]
        self.end += len(chunk)

    def between(self, start, end):
        first = self.end - len(self._samples)
        return self._samples[max(0, int(start) - first):max(0, int(end) - first)]


class Ears:
    """Finds speech and reads it from a little before it was noticed, because "Jarvis" without its start sounds like "Yeah"."""

    def __init__(self, name):
        self._name = name
        self._vad = self._create_vad()
        self._recogniser = sherpa_onnx.OfflineRecognizer.from_transducer(
            encoder=str(RECOGNISER / "encoder.int8.onnx"), decoder=str(RECOGNISER / "decoder.int8.onnx"),
            joiner=str(RECOGNISER / "joiner.int8.onnx"), tokens=str(RECOGNISER / "tokens.txt"),
            model_type="nemo_transducer", num_threads=4)
        self.forget()

    @staticmethod
    def _create_vad():
        settings = sherpa_onnx.VadModelConfig()
        settings.silero_vad.model = str(VOICE_DETECTOR)
        settings.silero_vad.min_silence_duration = 0.8
        settings.silero_vad.min_speech_duration = 0.25
        settings.silero_vad.max_speech_duration = 30
        settings.sample_rate = SAMPLE_RATE
        return sherpa_onnx.VoiceActivityDetector(settings, buffer_size_in_seconds=60)

    def forget(self):
        self._vad.reset()
        self._sound = RecentSound()
        self._noticed_at = None

    def is_speech_in_progress(self):
        return self._vad.is_speech_detected()

    def finished_sentence(self, chunk):
        """Returns the words of a finished sentence, or None while there isn't one."""
        self._sound.add(chunk)
        self._vad.accept_waveform(chunk)
        if self._vad.empty():
            return None
        start, length = self._vad.front.start, len(self._vad.front.samples)
        self._vad.pop()
        return self._transcribe(self._sound.between(start - SENTENCE_LEAD_SECONDS * SAMPLE_RATE, start + length))

    def hears_name(self):
        """Whether the speech in progress starts with the name. Reads its first moments a few times, so that waking does not wait for silence."""
        if not self.is_speech_in_progress():
            self._noticed_at = None
            return False
        if self._noticed_at is None:
            self._noticed_at = self._sound.end
        spoken = self._sound.end - self._noticed_at
        if not 0 < spoken <= NAME_MUST_COME_WITHIN_SECONDS * SAMPLE_RATE or spoken % NAME_CHECK_SAMPLES:
            return False
        opening = self._sound.between(self._noticed_at - NAME_LEAD_SECONDS * SAMPLE_RATE, self._sound.end)
        return self.is_addressed(self._transcribe(opening))

    def _transcribe(self, samples):
        stream = self._recogniser.create_stream()
        stream.accept_waveform(SAMPLE_RATE, samples)
        self._recogniser.decode_stream(stream)
        return stream.result.text.strip()

    def is_addressed(self, text):
        return is_addressed(text, self._name)

    def without_name(self, text):
        return without_name(text, self._name)

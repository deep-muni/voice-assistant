"""A stock British voice that speaks on this laptop, for when the online voice is slow or down."""
import numpy as np
from piper import PiperVoice

from jarvis.settings import MODELS_DIR

FOLDER = MODELS_DIR / "vits-piper-en_GB-alan-medium"
LEVEL_WITH_ONLINE_VOICE = 0.6


class LocalVoice:
    def __init__(self):
        self._voice = PiperVoice.load(FOLDER / "en_GB-alan-medium.onnx")

    def speak(self, text):
        """Returns the sound and its sample rate."""
        sentences = [part.audio_float_array for part in self._voice.synthesize(text)]
        return np.concatenate(sentences) * LEVEL_WITH_ONLINE_VOICE, self._voice.config.sample_rate

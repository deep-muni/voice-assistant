"""The level of the microphone."""
import unittest

import numpy as np

from jarvis.audio.microphone import AutoGain


class AutoGainTest(unittest.TestCase):
    def test_raises_quiet_speech_and_never_clips_loud_speech(self):
        quiet = AutoGain().apply(np.array([0.0125, -0.005], dtype=np.float32))
        loud = AutoGain().apply(np.array([1.0, -1.0], dtype=np.float32))
        self.assertAlmostEqual(float(np.abs(quiet).max()), 0.5, places=3)
        self.assertLessEqual(float(np.abs(loud).max()), 1.0)

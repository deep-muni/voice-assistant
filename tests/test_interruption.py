"""Noticing the user while the assistant speaks."""
import unittest

import numpy as np

from jarvis.core.interruption import InterruptionDetector, with_longer_pauses


class InterruptionTest(unittest.TestCase):
    RATE = 16000

    def setUp(self):
        rng = np.random.default_rng(3)
        syllables = [rng.normal(0, rng.uniform(0.05, 0.2), self.RATE // 5) for _ in range(20)]
        self.own = with_longer_pauses(np.concatenate([part for start in range(0, 20, 5) for part in
                                                      (*syllables[start:start + 5], np.zeros(self.RATE // 5))]), self.RATE)
        self.heard = np.concatenate([np.zeros(self.RATE // 2), self.own * 0.5, np.zeros(self.RATE)])

    def _is_noticed(self, heard):
        detector = InterruptionDetector(self.own)
        return any(detector.hears_user(heard[at:at + 1600]) for at in range(0, len(heard) - 1600, 1600))

    def test_own_voice_is_not_an_interruption(self):
        self.assertFalse(self._is_noticed(self.heard))

    def test_a_quiet_voice_over_the_own_voice_is_noticed(self):
        user = np.random.default_rng(4).normal(0, 0.01, self.RATE * 2)
        self.heard[self.RATE * 3:self.RATE * 5] += user
        self.assertTrue(self._is_noticed(self.heard))

"""Keeping recent sound."""
import unittest

import numpy as np

from jarvis.audio.ears import KEPT_SECONDS, RecentSound
from jarvis.core.ports import SAMPLE_RATE


class RecentSoundTest(unittest.TestCase):
    def test_returns_sound_by_its_position_also_after_old_sound_was_dropped(self):
        sound = RecentSound()
        for second in range(KEPT_SECONDS + 5):
            sound.add(np.full(SAMPLE_RATE, second, dtype=np.float32))
        latest = KEPT_SECONDS + 4
        self.assertEqual(set(sound.between(latest * SAMPLE_RATE, (latest + 1) * SAMPLE_RATE)), {latest})
        self.assertEqual(len(sound.between(0, 2 * SAMPLE_RATE)), 0)

    def test_a_position_before_the_start_gives_the_sound_from_the_start(self):
        sound = RecentSound()
        sound.add(np.arange(10, dtype=np.float32))
        self.assertEqual(list(sound.between(-5, 3)), [0, 1, 2])

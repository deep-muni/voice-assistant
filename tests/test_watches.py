"""Noticing meetings and playing sound."""
import time
import unittest
from unittest.mock import patch

from jarvis.audio.meeting_guard import STALE_SECONDS, MeetingGuard
from jarvis.audio.playback import PlaybackWatch


class SilentWatch:
    def __init__(self, name, script, on_line): self.on_line = on_line
    def close(self): pass


class MeetingGuardTest(unittest.TestCase):
    def test_a_meeting_and_silence_from_windows_both_count_as_busy(self):
        with patch("jarvis.audio.meeting_guard.ScriptWatch", SilentWatch):
            guard = MeetingGuard(["Loom"])
        self.assertTrue(guard.is_busy())
        guard._watch.on_line("free")
        self.assertFalse(guard.is_busy())
        with patch("jarvis.audio.meeting_guard.time.monotonic", return_value=time.monotonic() + STALE_SECONDS + 1):
            self.assertTrue(guard.is_busy())
        guard._watch.on_line("busy")
        self.assertTrue(guard.is_busy())


class PlaybackWatchTest(unittest.TestCase):
    def test_counts_only_sound_since_the_given_moment(self):
        with patch("jarvis.audio.playback.ScriptWatch", SilentWatch):
            playback = PlaybackWatch()
        started_at = time.monotonic()
        for line in ("playing", "silent", "playing"):
            playback._watch.on_line(line)
        self.assertAlmostEqual(playback.seconds_played_since(started_at), 0.2)
        self.assertEqual(playback.seconds_played_since(time.monotonic() + 1), 0)

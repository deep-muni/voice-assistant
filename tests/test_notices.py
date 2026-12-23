"""Spoken notices about Claude Code sessions."""
import json
import subprocess
import tempfile
import unittest
from dataclasses import replace
from datetime import UTC, datetime, time, timedelta
from pathlib import Path
from unittest.mock import patch

from jarvis.notices import FALLBACK_LINE, is_quiet_hour, line_about, summarise
from jarvis.settings import load_settings


class QuietHoursTest(unittest.TestCase):
    def test_quiet_hours_may_pass_midnight(self):
        for now, is_quiet in ((time(23), True), (time(3), True), (time(12), False)):
            with self.subTest(now):
                self.assertEqual(is_quiet_hour("22:00", "07:00", now), is_quiet)
        self.assertTrue(is_quiet_hour("12:00", "13:00", time(12, 30)))
        self.assertFalse(is_quiet_hour("", "", time(3)))


class FinishedTurnTest(unittest.TestCase):
    def _line_after(self, seconds, reason=""):
        started_at = datetime.now(UTC) - timedelta(seconds=seconds)
        with tempfile.TemporaryDirectory() as folder:
            transcript = Path(folder) / "session.jsonl"
            transcript.write_text(json.dumps({"promptId": "p-1", "timestamp": started_at.isoformat()}) + "\n")
            event = {"last_assistant_message": "Done.", "transcript_path": str(transcript), "prompt_id": "p-1"}
            with patch("jarvis.notices.silence_reason", return_value=reason), patch("jarvis.notices.summarise", return_value="It is done, sir."):
                return line_about(event, replace(load_settings(), min_turn_seconds=20))

    def test_only_long_turns_are_told_about(self):
        self.assertEqual(self._line_after(60), "It is done, sir.")
        self.assertEqual(self._line_after(5), "")

    def test_nothing_is_said_while_muted(self):
        self.assertEqual(self._line_after(60, reason="muted"), "")


class SummaryTest(unittest.TestCase):
    def test_a_missing_or_endless_summary_becomes_a_plain_line(self):
        for printed, line in (("All good,\n sir.", "All good, sir."), ("", FALLBACK_LINE), ("long " * 100, FALLBACK_LINE)):
            with self.subTest(printed[:10]), patch("jarvis.notices.subprocess.run", return_value=subprocess.CompletedProcess([], 0, printed)):
                self.assertEqual(summarise("Done."), line)
        with patch("jarvis.notices.subprocess.run", side_effect=subprocess.TimeoutExpired("claude", 1)), self.assertLogs("jarvis"):
            self.assertEqual(summarise("Done."), FALLBACK_LINE)

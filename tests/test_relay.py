"""Typing into a running session."""
import unittest

from jarvis.claude.relay import as_message, message_box_row


class TypingIntoTheTabTest(unittest.TestCase):
    RULE = "─" * 40

    def test_finds_the_message_box(self):
        self.assertEqual(message_box_row(["● done", self.RULE, "❯ ", self.RULE, "  auto mode on"]), 2)
        self.assertEqual(message_box_row([self.RULE, "❯ a long message", "  on two lines", self.RULE]), 1)

    def test_an_approval_question_is_not_a_message_box(self):
        self.assertIsNone(message_box_row(["❯ push it", self.RULE, " Do you want to proceed?", " ❯ 1. Yes", "   2. No"]))
        self.assertIsNone(message_box_row([self.RULE, "❯ 1. Yes", "  2. No", "", " esc to cancel"]))

    def test_spoken_text_cannot_become_a_command(self):
        self.assertEqual(as_message("/clear\r now"), "clear now")
        self.assertEqual(as_message("! rm\x1b[A"), "rm [A")

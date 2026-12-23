"""Reading requests, answers and highlights."""
import unittest

from jarvis.core.requests import Request, find_requests, highlight, is_clear_yes, speakable


class SpokenRequestTest(unittest.TestCase):
    def test_reads_the_number_and_selection(self):
        self.assertEqual(find_requests("[[review 6312]]"), [Request("review", 6312, "all of them")])
        self.assertEqual(find_requests("[[post: all except 2]] [[approve-with-suggestions 7]]"),
                         [Request("post", None, "all except 2"), Request("approve-with-suggestions", 7, "all of them")])
        self.assertEqual(find_requests("I could review it, sir."), [])

    def test_a_copied_placeholder_means_that_no_number_was_named(self):
        self.assertEqual(find_requests("[[post NUMBER: only 1 and 3]]"), [Request("post", None, "only 1 and 3")])
        self.assertEqual(find_requests("[[approve SOMETHING]]"), [])

    def test_only_a_clear_yes_counts(self):
        for text in ("Yes.", "Yeah, go ahead", "Okay sir", "Yes, post them on the PR", "Yes, approve it with suggestions"):
            with self.subTest(text):
                self.assertTrue(is_clear_yes(text))
        for text in ("No", "Yes, no wait", "Okay, don't", "What?", "I said yesterday", "", "Okay, standby, Javis.", "Okay, tell me the time"):
            with self.subTest(text):
                self.assertFalse(is_clear_yes(text))

    def test_titles_are_spoken_without_symbols(self):
        self.assertEqual(speakable("🐛 Keep `inactive` users #42"), "Keep inactive users 42")


class HighlightTest(unittest.TestCase):
    ANSWER = "The tests pass. I ran all of them twice. Nothing else changed. Shall I push it?"

    def test_only_the_highlight_and_a_question_are_spoken(self):
        self.assertEqual(highlight(self.ANSWER), "The tests pass. Shall I push it?")
        self.assertEqual(highlight("Version 2.5 is live. More text."), "Version 2.5 is live.")

    def test_a_rambling_sentence_is_cut(self):
        self.assertLess(len(highlight("word " * 200)), 230)

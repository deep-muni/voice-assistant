"""Recognising the assistant's name in text."""
import unittest

from jarvis.core.names import is_addressed, without_name


class NameTest(unittest.TestCase):
    def test_accepts_near_misses_of_the_name(self):
        for text in ("Javis, hello", "K. Jarvis, hello", "Darvis, hello", "Okay Jarvish, hello", "Here Jarvis, hello"):
            with self.subTest(text):
                self.assertEqual(without_name(text, "Jarvis"), "hello")

    def test_rejects_similar_everyday_words(self):
        for text in ("Travis is here", "Java is slow", "Java's fine", "James left", "Just do it", "Davis called", ""):
            with self.subTest(text):
                self.assertFalse(is_addressed(text, "Jarvis"))

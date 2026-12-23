"""Recognises the assistant's name in transcribed speech, allowing for near misses such as "Javis"."""
import re
from difflib import SequenceMatcher

SIMILARITY_WITH_SAME_INITIAL = 0.61
SIMILARITY_WITH_OTHER_INITIAL = 0.8
OTHER_WORDS = re.compile(r"java\b", re.I)
OPENING = re.compile(r"^\W*(?:(?:hey|hang|hi|here|hear|k|ok|okay|uh|um)\b\W*)?(?P<first>[\w']+)\W*", re.I)


def _opening_with_name(text, name):
    opening = OPENING.match(text)
    if not opening or OTHER_WORDS.match(opening["first"]):
        return None
    first, name = opening["first"].lower(), name.lower()
    required = SIMILARITY_WITH_SAME_INITIAL if first[0] == name[0] else SIMILARITY_WITH_OTHER_INITIAL
    return opening if SequenceMatcher(None, first, name).ratio() >= required else None


def is_addressed(text, name):
    return _opening_with_name(text, name) is not None


def without_name(text, name):
    opening = _opening_with_name(text, name)
    return text[opening.end():].strip() if opening else text.strip()

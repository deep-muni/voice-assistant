"""Reads requests, confirmations and goodbyes out of text."""
import re
from dataclasses import dataclass

MARKER = re.compile(r"\[\[(?P<action>[a-z]+(?:-[a-z]+)*)(?:\s+(?:(?P<number>\d+)|NUMBER))?(?:\s*:\s*(?P<selection>[^\]]+))?\]\]")
YES = re.compile(r"^\W*(yes|yeah|yep|yup|sure|ok|okay|correct|go ahead|please do|do it|start it|post it|post them|approve it)\b", re.I)
YES_WORDS = frozenset("""yes yeah yep yup sure ok okay correct right go ahead please do it that this them those these all of course now sir
    jarvis javis start post approve review with suggestions the a pr pull request comments findings on in and thanks thank you i am sure absolutely
    definitely fine good sounds continue""".split())
DOUBT = re.compile(r"\b(no|not|don't|dont|wait|stop|cancel|wrong|hold on|never mind)\b", re.I)
NO = re.compile(r"^\W*(no|nope|don't|dont|do not|cancel|stop|never mind|deny|refuse|reject)\b", re.I)
SENTENCE_END = re.compile(r"(?<=[.!?])\s+(?=[A-Z\"])")
MAX_HIGHLIGHT_CHARACTERS = 220
UNSPEAKABLE = re.compile(r"[^\w\s.,'/&()-]")
COMMIT_TYPE = re.compile(r"^\w+(\([^)]*\))?!?:\s*")
EVERYTHING = "all of them"
GOODBYE = re.compile(r"\b(goodbye|good bye|bye|that's all|that is all|that will be all|go to sleep)\b|\bstand ?by\W*((now|please|sir|[jd]\w*r?vis\w*)\W*)*$", re.I)
FILLER = re.compile(r"\W*((m+|h+m+|u+h+|u+m+|a+h+)\W*)+", re.I)
SHUTDOWN = re.compile(r"\bstop listening\b", re.I)


class SpokenError(Exception):
    """Carries a message that is safe to say aloud."""


@dataclass(frozen=True)
class Request:
    action: str
    number: int | None
    selection: str


def find_requests(reply):
    """A request that copies the word NUMBER from the instructions names no number."""
    return [_read(marker) for marker in MARKER.finditer(reply)]


def _read(marker):
    number = int(marker["number"]) if marker["number"] else None
    return Request(marker["action"], number, (marker["selection"] or EVERYTHING).strip())


def is_clear_yes(text):
    """Only a plain yes counts, because "Okay, stand by" starts like one."""
    words = re.findall(r"[a-z']+", text.lower())
    return bool(YES.search(text)) and not DOUBT.search(text) and YES_WORDS.issuperset(words)


def is_clear_no(text):
    return bool(NO.search(text))


def is_goodbye(text):
    return bool(GOODBYE.search(text)) or is_shutdown(text)


def is_shutdown(text):
    return bool(SHUTDOWN.search(text))


def is_filler(text):
    return bool(FILLER.fullmatch(text))


def shorten(text, most):
    return text if len(text) <= most else text[:most].rpartition(" ")[0]


def highlight(answer, sentences=1):
    """Keeps the start of an answer, and the question at its end when it asks the user something."""
    parts = SENTENCE_END.split(" ".join(answer.split()))
    kept = parts[:sentences] + ([parts[-1]] if len(parts) > sentences and parts[-1].endswith("?") else [])
    return " ".join(part if len(part) <= MAX_HIGHLIGHT_CHARACTERS else part[:MAX_HIGHLIGHT_CHARACTERS].rpartition(" ")[0] + "."
                    for part in kept)


def short_title(title, words=6):
    return " ".join(speakable(COMMIT_TYPE.sub("", title)).split()[:words])


def speakable(title):
    return " ".join(UNSPEAKABLE.sub(" ", title).split())

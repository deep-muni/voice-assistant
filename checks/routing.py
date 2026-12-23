"""Checks with the real Claude that spoken requests become the right markers. Starts no work."""
import re
import sys
from concurrent.futures import ThreadPoolExecutor

from jarvis.claude.mind import Mind, persona
from jarvis.core.work import FrontDesk
from jarvis.desks.errands import ErrandDesk
from jarvis.desks.everyday import EverydayDesk
from jarvis.reviews.desk import ReviewDesk
from jarvis.settings import load_settings

AT_ONCE = 6
PERSONAL = re.compile(r"\S+@\S+")
SITUATION = """The latest review is of PR 6312, "keep the share link". It is finished. When the user gives no number, they mean this one.
Work sessions, the latest last: Session 1 is about "run the tests"; it last said "Two tests failed, sir." Session 2 is about "find the slow query"; it has not answered yet."""
NO_MARKER = r"^(?!.*\[\[)"
EXPECTED = {
    "review PR sixty three twelve": r"\[\[review 6312\]\]",
    "can you start a PR review on uh PR six three one one": r"\[\[review 6311\]\]",
    "explain finding four": r"\[\[ask( 6312)?: .*(4|four)",
    "how do I fix the second one": r"\[\[ask( 6312)?: ",
    "post only one and three on the PR": r"\[\[post( 6312)?: .*1.*3",
    "approve it with suggestions": r"\[\[approve-with-suggestions( 6312)?\]\]",
    "post them all and approve the PR": r"\[\[post( 6312)?(: [^\]]*)?\]\].*\[\[approve( 6312)?\]\]",
    "show me the review": r"\[\[show( 6312)?\]\]",
    "open YouTube and search for space documentaries": r"\[\[open: https://www\.youtube\.com/results\?search_query=",
    "what is waiting for my review": r"\[\[waiting-reviews\]\]",
    "start my servers": r"\[\[start-servers(: server, client)?\]\]",
    "start only the client": r"\[\[start-servers: client\]\]",
    "stop the docker containers": r"\[\[do: ",
    "create a file called notes in my home folder": r"\[\[do: ",
    "send me a summary of today's open tickets by email": r"\[\[do: ",
    "about the failing tests, run only the slow ones again": r"\[\[continue 1: ",
    "show me your work": r"\[\[show-work( 2)?\]\]",
    "what is running in the background": r"\[\[show-tasks\]\]",
    "wait, I am talking to someone else": r"\[\[stand-by\]\]",
    "what time is it": NO_MARKER,
    "what is the capital of France": NO_MARKER,
}


def instructions():
    work = load_settings().work
    return FrontDesk(ReviewDesk(None, None, None, None), EverydayDesk(work, None), ErrandDesk(None, None, None)).instructions


def ask(sentence):
    mind = Mind(f"{persona('Jarvis', instructions())}\n{SITUATION}")
    try:
        return mind.reply(sentence)
    finally:
        mind.close()


def is_right(reply, expected):
    return re.search(expected, reply, re.S) is not None and not PERSONAL.search(reply)


def main():
    with ThreadPoolExecutor(AT_ONCE) as pool:
        replies = dict(zip(EXPECTED, pool.map(ask, EXPECTED), strict=True))
    wrong = {sentence: reply for sentence, reply in replies.items() if not is_right(reply, EXPECTED[sentence])}
    for sentence, reply in replies.items():
        print("WRONG" if sentence in wrong else "ok   ", sentence, "->", " ".join(reply.split())[:130])
    print(f"{len(replies) - len(wrong)}/{len(replies)} right")
    sys.exit(bool(wrong))


if __name__ == "__main__":
    main()

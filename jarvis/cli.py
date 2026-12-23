"""The jarvis command."""
import argparse
import json
import os
import subprocess
import sys

from jarvis.core.requests import EVERYTHING, SpokenError
from jarvis.settings import CLAUDE, STATE_DIR, ConfigError, load_settings, set_up_log

VOTE_CHOICES = {"": "approve", "with suggestions": "approve-with-suggestions"}


def start(_arguments):
    subprocess.run(["systemctl", "--user", "start", "jarvis"], check=True)
    print("Jarvis is starting. Watch it with: jarvis log")


def stop(_arguments):
    subprocess.run(["systemctl", "--user", "stop", "jarvis"], check=True)
    print("Jarvis is off.")


def listen(_arguments):
    from jarvis.app import listen
    listen(load_settings())


def log(_arguments):
    from jarvis.screen.journal import follow
    follow()


def status(_arguments):
    from jarvis.notices import silence_reason
    settings = load_settings()
    result = subprocess.run(["systemctl", "--user", "is-active", "jarvis"], capture_output=True, text=True)
    print(f"background listener: {'running' if result.stdout.strip() == 'active' else 'not running'}\nvoice: {settings.voice}\n"
          f"notices are silent because: {silence_reason(settings) or 'they are not silent'}")


def tasks(_arguments):
    os.execv(CLAUDE, [str(CLAUDE), "agents"])


def review(arguments):
    reviewer = _reviews().reviewer
    pull_request = reviewer.find(arguments.number)
    reviewer.start(pull_request)
    print(f"Reviewing PR {arguments.number} in the background: {pull_request.title}")


def show(arguments):
    reviews = _reviews()
    reviews.reviewer.show(reviews.store.reviewed(arguments.number))


def post(arguments):
    reviews = _reviews()
    reviews.reviewer.post(reviews.store.finished(arguments.number), " ".join(arguments.selection) or EVERYTHING)
    print(f"Posting on PR {arguments.number} in the background.")


def approve(arguments):
    from jarvis.azure import VOTE_NAMES, VOTES
    choice = VOTE_CHOICES.get(" ".join(arguments.how))
    if choice is None:
        sys.exit("Use: jarvis approve NUMBER [with suggestions]")
    reviews = _reviews()
    reviews.azure.vote(reviews.reviewer.find(arguments.number).number, choice)
    print(f"PR {arguments.number} is {VOTE_NAMES[VOTES[choice]]}.")


def pr_state(arguments):
    print(_reviews().reviewer.state(arguments.number))


def say(arguments):
    _speak(" ".join(arguments.text), load_settings())


def mute(_arguments):
    from jarvis.notices import MUTE_FILE
    MUTE_FILE.touch()
    print("Muted. `jarvis unmute` to bring the voice back.")


def unmute(_arguments):
    from jarvis.notices import MUTE_FILE
    MUTE_FILE.unlink(missing_ok=True)
    print("Unmuted.")


def on_stop(_arguments):
    from jarvis.notices import line_about, silence_reason
    settings = load_settings()
    line = line_about(json.load(sys.stdin), settings)
    if line and not silence_reason(settings):
        _speak(line, settings)


def on_notify(_arguments):
    from jarvis.notices import APPROVAL_LINE, silence_reason
    settings = load_settings()
    if not silence_reason(settings):
        _speak(APPROVAL_LINE, settings)


def _reviews():
    from jarvis.app import create_reviews
    return create_reviews(load_settings())


def _speak(text, settings):
    from jarvis.app import create_speaker
    from jarvis.notices import speak
    speaker = create_speaker(settings)
    try:
        speak(text, speaker)
    finally:
        speaker.close()


def create_parser():
    parser = argparse.ArgumentParser(prog="jarvis", description="A hands-free voice assistant that hands work to Claude.")
    commands = parser.add_subparsers(title="commands", metavar="COMMAND", required=True)

    def add(name, run, explanation, **arguments):
        command = commands.add_parser(name, help=explanation, description=explanation)
        for argument, options in arguments.items():
            command.add_argument(argument, **options)
        command.set_defaults(run=run)

    number = {"type": int, "metavar": "NUMBER", "help": "the pull request"}
    add("start", start, "start listening in the background")
    add("stop", stop, "stop listening")
    add("status", status, "tell whether it is listening")
    add("log", log, "follow what it hears and says")
    add("listen", listen, "listen in this terminal")
    add("tasks", tasks, "list the Claude sessions")
    add("review", review, "review a pull request in the background", number=number)
    add("show", show, "open a review in a tab", number=number)
    add("post", post, "post the findings of a finished review", number=number, selection={"nargs": "*", "help": "such as: only 1 and 3"})
    add("approve", approve, "approve a pull request in your name", number=number, how={"nargs": "*", "metavar": "with suggestions"})
    add("pr-state", pr_state, "print votes and comments of a pull request", number=number)
    add("say", say, "say something", text={"nargs": "+"})
    add("mute", mute, "keep spoken notices silent")
    add("unmute", unmute, "bring spoken notices back")
    add("on-stop", on_stop, "Claude Code hook: tell about a finished turn")
    add("on-notify", on_notify, "Claude Code hook: tell that an approval is needed")
    return parser


def main():
    if os.environ.get("JARVIS_SPEAKING"):
        return
    arguments = create_parser().parse_args()
    STATE_DIR.mkdir(parents=True, exist_ok=True)
    set_up_log()
    try:
        arguments.run(arguments)
    except (SpokenError, ConfigError) as error:
        sys.exit(str(error))

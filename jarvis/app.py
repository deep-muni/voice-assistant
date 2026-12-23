"""Puts the assistant together. The only place that knows every part."""
import fcntl
import logging
import os
import signal
import sys
import threading
import time
from dataclasses import dataclass

from jarvis.audio.ears import RECOGNISER, VOICE_DETECTOR, Ears
from jarvis.audio.local_voice import FOLDER as LOCAL_VOICE
from jarvis.audio.local_voice import LocalVoice
from jarvis.audio.meeting_guard import MeetingGuard
from jarvis.audio.microphone import Microphone
from jarvis.audio.playback import PlaybackWatch
from jarvis.audio.speaker import Speaker
from jarvis.audio.voices import OnlineVoice, Voices
from jarvis.azure import Azure
from jarvis.claude.mind import Mind, persona
from jarvis.claude.sessions import Sessions
from jarvis.core.assistant import Assistant
from jarvis.core.faults import keep_doing, record
from jarvis.core.lines import USUAL_LINES
from jarvis.core.ports import Buttons, Devices
from jarvis.core.standby import StandbySwitch
from jarvis.core.work import FrontDesk
from jarvis.desks.errands import ErrandDesk
from jarvis.desks.everyday import EverydayDesk
from jarvis.reviews.desk import ReviewDesk
from jarvis.reviews.reviewer import Reviewer
from jarvis.reviews.store import ReviewStore
from jarvis.screen.job_board import JobBoard
from jarvis.screen.journal import Journal
from jarvis.screen.popup import Popup
from jarvis.settings import CLAUDE, REVIEWS_DIR, STATE_DIR

KILL_GRACE_SECONDS = 2
ERRANDS_DIR = STATE_DIR / "errands"
TIDY_SECONDS = 5 * 60
NEEDED_FILES = (RECOGNISER, VOICE_DETECTOR, LOCAL_VOICE, CLAUDE)
logger = logging.getLogger("jarvis")


def create_speaker(settings):
    online = OnlineVoice(settings.voice, settings.rate, settings.pitch) if settings.prefer_online_voice else None
    return Speaker(Voices(LocalVoice(), online))


@dataclass(frozen=True)
class Reviews:
    store: ReviewStore
    azure: Azure
    reviewer: Reviewer
    desk: ReviewDesk


def create_reviews(settings):
    store, sessions = ReviewStore(REVIEWS_DIR), Sessions()
    azure = Azure(settings.work.azure_organisation, settings.work.azure_project)
    reviewer = Reviewer(store, azure, sessions, settings.work.repositories)
    return Reviews(store, azure, reviewer, ReviewDesk(reviewer, store, azure, sessions))


def missing_files():
    return [str(file) for file in NEEDED_FILES if not file.exists()]


def kill_switch():
    """Stops at once, even mid-sentence; exits by force if a normal stop hangs."""
    os.kill(os.getpid(), signal.SIGTERM)
    time.sleep(KILL_GRACE_SECONDS)
    os._exit(0)


def claim_only_instance():
    lock = (STATE_DIR / "listener.lock").open("w")
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        raise SystemExit("Jarvis is already running. See it with: jarvis log")
    return lock


def listen(settings):
    """Runs until the user stops it."""
    if missing := missing_files():
        raise SystemExit(f"Missing: {', '.join(missing)}. Run bin/setup first.")
    signal.signal(signal.SIGTERM, signal.default_int_handler)
    with claim_only_instance():
        journal = Journal(echo=sys.stdout if sys.stdout.isatty() else None)
        journal.write("Starting…")
        opened = [journal]
        try:
            _create_assistant(settings, journal, opened).run()
        except KeyboardInterrupt:
            journal.write("Stopped.")
        except ConnectionError as error:
            logger.warning("stopped: %s", error)
            raise SystemExit(f"Stopped: {error}")
        except Exception as error:
            record("listening", error)
            raise SystemExit("Stopped by a failure. See jarvis.log.")
        finally:
            for part in reversed(opened):
                part.close()


def _create_assistant(settings, journal, opened):
    """Adds to the opened parts whatever has to be closed at the end, also when starting fails halfway."""
    def opening(part):
        opened.append(part)
        return part

    sessions = Sessions()
    reviews = create_reviews(settings)
    ERRANDS_DIR.mkdir(parents=True, exist_ok=True)
    errand_desk = ErrandDesk(ERRANDS_DIR, sessions, settings.work.main_folder)
    desk = FrontDesk(reviews.desk, EverydayDesk(settings.work, reviews.azure), errand_desk)
    board = JobBoard(desk, sessions.idle)
    buttons = Buttons(interrupt=threading.Event(), talk=threading.Event(), standby=StandbySwitch())
    popup = opening(Popup(kill_switch, board.open, buttons.interrupt.set, buttons.standby.request, buttons.talk.set))
    guard, playback = opening(MeetingGuard(settings.recording_apps)), opening(PlaybackWatch())
    microphone, speaker = opening(Microphone()), opening(create_speaker(settings))
    board.keep_showing(popup)
    threading.Thread(target=keep_doing, args=("closing unused sessions", errand_desk.close_unused, TIDY_SECONDS), daemon=True).start()
    speaker.prepare(*USUAL_LINES)
    devices = Devices(Ears(settings.wake_word), microphone, speaker, guard, playback, popup, journal)
    system_prompt = persona(settings.wake_word, desk.instructions)
    return Assistant(settings.wake_word, settings.conversation_timeout_seconds, devices, buttons, desk,
                     lambda situation: Mind(f"{system_prompt}\n{situation}"))

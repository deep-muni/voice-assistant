"""Keeps the assistant running when something unexpected fails, and records what failed without recording what was said."""
import logging
import time
import traceback
from pathlib import Path

REST_AFTER_FAULT_SECONDS = 30
logger = logging.getLogger("jarvis")


def record(doing, error):
    place = traceback.extract_tb(error.__traceback__)[-1:]
    where = f" in {Path(place[0].filename).name}:{place[0].lineno}" if place else ""
    logger.error("%s failed: %s%s", doing, type(error).__name__, where)


def keep_doing(name, work, every_seconds):
    """Repeats the work for ever. A failure is recorded and followed by a longer rest."""
    while True:
        rest = every_seconds
        try:
            work()
        except Exception as error:
            record(name, error)
            rest = max(every_seconds, REST_AFTER_FAULT_SECONDS)
        time.sleep(rest)

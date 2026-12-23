"""Quick daily requests that need no Claude session: web pages, pull requests waiting for a review, and the user's servers."""
import re
from urllib.parse import urlsplit

from jarvis.core.requests import EVERYTHING, SpokenError, find_requests, short_title
from jarvis.core.work import Desk, Proposal
from jarvis.windows import open_in_browser, open_tab

MOST_NAMED = 3
INSTRUCTIONS = """- Open a web page: [[open: ADDRESS]] with the full https address. For something to watch or find, open that site's search results, such as [[open: https://www.youtube.com/results?search_query=space+documentary]].
- Tell which pull requests wait for the user's review: [[waiting-reviews]].
- Start the user's {repository} servers on this laptop: [[start-servers]] for the usual ones, or name them: [[start-servers: {servers}]]. This only starts them: stopping, restarting or asking about servers or containers is other work, so [[do: TASK]]."""


def is_web_page(address):
    try:
        parts = urlsplit(address)
        return parts.scheme in ("http", "https") and "." in (parts.hostname or "") and not parts.username and not re.search(r"\s", address)
    except ValueError:
        return False


def spoken_list(pull_requests):
    if not pull_requests:
        return "Nothing is waiting for your review, sir."
    named = "; ".join(f"{pull_request['pullRequestId']}, {short_title(pull_request['title'])}" for pull_request in pull_requests[:MOST_NAMED])
    count = "One PR is" if len(pull_requests) == 1 else f"{len(pull_requests)} PRs are"
    latest = "The latest are " if len(pull_requests) > MOST_NAMED else ""
    return f"{count} waiting for your review, sir. {latest}{named}."


class EverydayDesk(Desk):
    def __init__(self, work, azure, open_page=open_in_browser, open_tab=open_tab):
        self._work, self._azure = work, azure
        self._open_page, self._open_tab = open_page, open_tab
        self.instructions = INSTRUCTIONS.format(repository=work.main_repository, servers=", ".join(work.servers))

    def find_errand(self, reply):
        for request in find_requests(reply):
            if request.action == "open":
                return lambda: self._open(request.selection)
            if request.action == "waiting-reviews":
                return lambda: spoken_list(self._azure.waiting_reviews())
        return None

    def _open(self, address):
        if not is_web_page(address):
            raise SpokenError("I couldn't work out which page you mean, sir.")
        self._open_page(address)
        return "It's open, sir."

    def propose(self, reply):
        request = next((request for request in find_requests(reply) if request.action == "start-servers"), None)
        if request is None:
            return None
        servers = self._requested_servers(request.selection)
        if not servers:
            raise SpokenError("I don't know that server, sir.")
        return Proposal(f"Start the {self._work.main_repository} {' and '.join(servers)}. Shall I?", lambda: self._start(servers), is_harmless=True)

    def _requested_servers(self, selection):
        if selection == EVERYTHING:
            return self._work.usual_servers
        wanted = [part.strip().lower() for part in selection.split(",")]
        return [server for server in self._work.servers if server in wanted]

    def _start(self, servers):
        for server in servers:
            self._open_tab(f"{self._work.main_repository} {server}", self._work.repositories, [[self._work.servers[server]]])
        return f"Starting, sir. You can follow it in the new {'tabs' if len(servers) > 1 else 'tab'}."

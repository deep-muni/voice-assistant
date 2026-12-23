"""Quick daily requests."""
import unittest

from jarvis.azure import waiting_for
from jarvis.core.requests import SpokenError
from jarvis.core.work import Desk, FrontDesk
from jarvis.desks.everyday import EverydayDesk, spoken_list
from jarvis.settings import Work

WORK = Work("~/projects", "Example", "https://example.com/org", "Example", ["server", "client"],
            {"server": "start-server", "client": "start-client", "docker": "start-docker"})


class EverydayTest(unittest.TestCase):
    def setUp(self):
        self.pages, self.tabs = [], []
        self.desk = EverydayDesk(WORK, None, self.pages.append, lambda title, folder, commands: self.tabs.append(commands))

    def test_opens_a_web_page_without_a_claude_session(self):
        self.assertEqual(self.desk.find_errand("[[open: https://www.youtube.com/results?search_query=space]]")(), "It's open, sir.")
        self.assertEqual(self.pages, ["https://www.youtube.com/results?search_query=space"])

    def test_opens_nothing_but_web_pages(self):
        for address in ("file:///etc/passwd", "calc.exe", "https://user@example.com", "https://a.com\ncalc.exe", "javascript:alert(1)", "https://localhost"):
            with self.subTest(address), self.assertRaises(SpokenError):
                self.desk.find_errand(f"[[open: {address}]]")()
        self.assertEqual(self.pages, [])

    def test_lists_only_open_reviews_that_still_need_the_users_vote(self):
        def pull_request(number, vote, is_draft=False, reviewer="Me@x.co"):
            return {"pullRequestId": number, "title": f"feat(share): keep title {number}", "isDraft": is_draft,
                    "reviewers": [{"uniqueName": reviewer, "vote": vote}]}
        found = waiting_for("me@x.co", [pull_request(1, 0), pull_request(2, 5), pull_request(3, 0, is_draft=True), pull_request(4, 0),
                                        pull_request(5, 0, reviewer="other@x.co")])
        self.assertEqual(spoken_list(found), "2 PRs are waiting for your review, sir. 4, keep title 4; 1, keep title 1.")
        self.assertEqual(spoken_list([]), "Nothing is waiting for your review, sir.")

    def test_starts_the_usual_servers_in_tabs_after_a_yes(self):
        proposal = self.desk.propose("[[start-servers]]")
        self.assertEqual(proposal.question, "Start the Example server and client. Shall I?")
        self.assertEqual(self.tabs, [])
        proposal.start()
        self.assertEqual(self.tabs, [[["start-server"]], [["start-client"]]])

    def test_starts_only_known_servers(self):
        self.assertEqual(self.desk.propose("[[start-servers: docker, rm -rf]]").question, "Start the Example docker. Shall I?")
        with self.assertRaises(SpokenError):
            self.desk.propose("[[start-servers: payroll]]")

    def test_the_front_desk_passes_a_request_to_the_desk_that_knows_it(self):
        front = FrontDesk(Desk(), self.desk)
        self.assertIsNotNone(front.find_errand("[[waiting-reviews]]"))
        self.assertIsNone(front.find_errand("Good morning, sir."))

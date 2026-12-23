"""Pull requests in Azure DevOps, through the Azure command line."""
import json
import subprocess

from jarvis.core.requests import SpokenError

LOOKUP_TIMEOUT_SECONDS = 30
MOST_LISTED = 100
APPROVE, APPROVE_WITH_SUGGESTIONS = "approve", "approve-with-suggestions"
VOTES = {APPROVE: 10, APPROVE_WITH_SUGGESTIONS: 5}
VOTE_NAMES = {10: "approved", 5: "approved with suggestions", 0: "no vote yet", -5: "waiting for the author", -10: "rejected"}


class Azure:
    def __init__(self, organisation, project):
        self._organisation, self._project = organisation, project

    def pull_request(self, number):
        return self._ask(["repos", "pr", "show", "--id", str(number)],
                         f"I couldn't find PR {number}, sir. The number may be wrong, or Azure needs a new login.")

    def pull_request_page(self, repository, number):
        return f"{self._organisation}/{self._project}/_git/{repository}/pullrequest/{number}"

    def threads(self, repository, number):
        return self._ask(["devops", "invoke", "--area", "git", "--resource", "pullRequestThreads", "--api-version", "7.1",
                          "--route-parameters", f"project={self._project}", f"repositoryId={repository}", f"pullRequestId={number}"],
                         f"I couldn't read the comments on PR {number}, sir.")["value"]

    def vote(self, number, choice):
        """Votes in the user's name, and makes sure that Azure recorded it."""
        result = self._ask(["repos", "pr", "set-vote", "--id", str(number), "--vote", choice], f"Azure didn't accept the vote on PR {number}, sir.")
        if result.get("vote") != VOTES[choice]:
            raise SpokenError(f"I couldn't confirm the vote on PR {number}, sir. Please check it in Azure.")

    def waiting_reviews(self):
        """The active pull requests that the user has not voted on yet, the newest first."""
        user = self._ask(["account", "show"], "Azure needs a new login, sir.", in_organisation=False)["user"]["name"]
        found = self._ask(["repos", "pr", "list", "--project", self._project, "--reviewer", user, "--status", "active", "--top", str(MOST_LISTED)],
                          "I couldn't read the list of pull requests, sir.")
        return waiting_for(user, found)

    def _ask(self, arguments, failure, in_organisation=True):
        command = ["az", *arguments, *(["--org", self._organisation] if in_organisation else []), "-o", "json"]
        try:
            result = subprocess.run(command, capture_output=True, text=True, timeout=LOOKUP_TIMEOUT_SECONDS)
        except subprocess.TimeoutExpired:
            raise SpokenError("Azure is not answering, sir. Please try again in a moment.")
        if result.returncode:
            raise SpokenError(failure)
        return json.loads(result.stdout)


def waiting_for(user, pull_requests):
    """Leaves out drafts and pull requests that the user already voted on."""
    def is_waiting(pull_request):
        return not pull_request["isDraft"] and any(reviewer["uniqueName"].lower() == user.lower() and not reviewer["vote"]
                                                   for reviewer in pull_request["reviewers"])
    return sorted(filter(is_waiting, pull_requests), key=lambda pull_request: -pull_request["pullRequestId"])


def describe_state(details, threads, reviewed_commit):
    """The pull request as text, without people's names."""
    commit = details["lastMergeSourceCommit"]["commitId"]
    since = {"": "unknown", commit: "none"}.get(reviewed_commit, "yes")
    votes = [VOTE_NAMES.get(reviewer["vote"], "unknown") for reviewer in details["reviewers"]]
    lines = [f"status: {details['status']}, merge check: {details.get('mergeStatus')}, latest commit: {commit[:10]}",
             f"new commits since the review: {since}", f"votes: {', '.join(votes) or 'no reviewers'}"]
    for thread in threads:
        comments = [comment for comment in thread["comments"] if comment.get("commentType") != "system" and comment.get("content")]
        if not comments:
            continue
        place = thread.get("threadContext") or {}
        line = (place.get("rightFileStart") or {}).get("line", "")
        lines.append(f"\n[{thread.get('status', 'no status')}] {place.get('filePath', 'general comment')}:{line}")
        lines += [f"{'reply' if position else 'comment'}: {comment['content']}" for position, comment in enumerate(comments)]
    return "\n".join(lines)

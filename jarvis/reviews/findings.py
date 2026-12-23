"""The list of findings that a review writes, which starts with its counts."""
import re

COUNTS = re.compile(r"^bugs: (\d+), issues: (\d+), nits: (\d+)\s*$")


def read_counts(findings_file):
    """Bugs, issues and nits, or None while the review is still running."""
    if not findings_file.exists():
        return None
    counts = COUNTS.match(findings_file.read_text().partition("\n")[0])
    return tuple(map(int, counts.groups())) if counts else None


def spoken_counts(counts):
    named = [f"{count} {name}{'' if count == 1 else 's'}" for count, name in zip(counts, ("bug", "issue", "nit"), strict=True) if count]
    if not named:
        return "nothing to report"
    return " and ".join(filter(None, [", ".join(named[:-1]), named[-1]]))

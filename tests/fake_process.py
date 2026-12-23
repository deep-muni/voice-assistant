"""Stands in for a PowerShell process."""


class Process:
    """Prints its lines and then ends."""

    def __init__(self, *lines):
        self.stdout = iter(lines)
        self.stdin = self
        self.received = []

    def write(self, text): self.received.append(text.strip())
    def flush(self): pass
    def kill(self): pass

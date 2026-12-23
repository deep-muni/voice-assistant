"""Stands in for hidden Claude sessions."""


class FakeSessions:
    """Remembers what was asked of hidden sessions."""

    def __init__(self):
        self.started, self.sent, self.shown, self.stopped, self.answered = [], [], [], [], []
        self.known_statuses = {}
        self.quiet_seconds = 0
        self.has_ended = False
        self.is_ready = True
        self.on_start = lambda: None

    def start(self, title, folder, command):
        self.started.append(command)
        self.on_start()
        return f"s-{len(self.started)}"

    def send(self, session_id, text):
        if self.has_ended:
            raise OSError
        self.sent.append((session_id, text))
        return self.is_ready

    def answer_approval(self, session_id, on_screen, is_allowed):
        self.answered.append((session_id, on_screen, is_allowed))
        return self.is_ready

    def ask(self, command, folder, seconds):
        self.started.append(command)
        return "It fails on a retry."

    def show(self, title, folder, session_id): self.shown.append(session_id)
    def show_all(self): self.shown.append("all")
    def statuses(self): return self.known_statuses
    def idle(self): return frozenset(name for name, status in self.known_statuses.items() if status == "idle")
    def seconds_since_activity(self, session_id): return self.quiet_seconds
    def stop(self, session_id): self.stopped.append(session_id)

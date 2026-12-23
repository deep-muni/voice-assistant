"""Live log of the listener, held in memory only: jarvis log"""
import os
import socket
import sys
import threading
from collections import deque
from datetime import datetime
from pathlib import Path

SOCKET = Path(os.environ.get("XDG_RUNTIME_DIR", f"/run/user/{os.getuid()}")) / "jarvis.sock"
HISTORY_LINES = 200


class Journal:
    """Remembers conversation lines; overheard speech only reaches someone watching at that moment."""

    def __init__(self, path=SOCKET, echo=None):
        self._path, self._echo = path, echo
        self._history: deque[str] = deque(maxlen=HISTORY_LINES)
        self._watchers = []
        self._lock = threading.Lock()
        path.unlink(missing_ok=True)
        self._server = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        self._server.bind(str(path))
        path.chmod(0o600)
        self._server.listen()
        threading.Thread(target=self._welcome, daemon=True).start()

    def _welcome(self):
        while True:
            try:
                watcher, _ = self._server.accept()
            except OSError:
                return
            watcher.settimeout(1)
            with self._lock:
                if self._deliver(watcher, "".join(self._history)):
                    self._watchers.append(watcher)

    def write(self, text):
        line = self._stamp(text)
        with self._lock:
            self._history.append(line)
            self._broadcast(line)

    def overheard(self, text):
        with self._lock:
            self._broadcast(self._stamp(f"(not for me) {text}"))

    @staticmethod
    def _stamp(text):
        return f"{datetime.now():%H:%M:%S}  {text}\n"

    def _broadcast(self, line):
        if self._echo:
            self._echo.write(line)
            self._echo.flush()
        self._watchers = [watcher for watcher in self._watchers if self._deliver(watcher, line)]

    @staticmethod
    def _deliver(watcher, text):
        try:
            watcher.sendall(text.encode())
            return True
        except OSError:
            watcher.close()
            return False

    def close(self):
        self._server.close()
        self._path.unlink(missing_ok=True)
        with self._lock:
            for watcher in self._watchers:
                watcher.close()


def follow():
    with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as connection:
        try:
            connection.connect(str(SOCKET))
        except OSError:
            sys.exit("Jarvis isn't running. Start it with: jarvis start")
        print("Live log. Ctrl+C closes the log; Jarvis keeps running.", flush=True)
        try:
            with connection.makefile(encoding="utf-8") as lines:
                for line in lines:
                    print(line, end="", flush=True)
            print("Jarvis stopped.")
        except KeyboardInterrupt:
            print()

"""Plays spoken lines on Windows."""
import select
import subprocess
import tempfile
from pathlib import Path

import numpy as np
import soundfile

from jarvis.core.interruption import with_longer_pauses
from jarvis.core.ports import SAMPLE_RATE
from jarvis.windows import start_powershell

KEPT_REPLIES = 5
PLAYER_SCRIPT = """while (($path = [Console]::In.ReadLine()) -ne $null) {
  $player = New-Object System.Media.SoundPlayer $path
  $player.PlaySync()
  $player.Dispose()
  [Console]::Out.WriteLine('done'); [Console]::Out.Flush()
}"""


class Speaker:
    def __init__(self, voices):
        self._voices = voices
        self._folder = tempfile.TemporaryDirectory(prefix="jarvis-")
        self._usual_lines = ()
        self._ready_lines = {}
        self._replies = 0
        self._start_player()

    def _start_player(self):
        self._player = start_powershell(PLAYER_SCRIPT, stdin=subprocess.PIPE, stdout=subprocess.PIPE)

    def prepare(self, *lines):
        self._usual_lines = lines
        for line in lines:
            self.voice(line)

    def voice(self, text):
        """Returns what to play, and its sound as the microphone would hear it. Usual lines are kept for each voice."""
        voice = self._voices.current()
        if ready := self._ready_lines.get((text, voice)):
            return ready
        if text in self._usual_lines:
            line = self._synthesise(text, f"ready-{len(self._ready_lines)}")
            self._ready_lines[text, self._voices.current()] = line
            return line
        self._replies += 1
        return self._synthesise(text, f"reply-{self._replies % KEPT_REPLIES}")

    def _synthesise(self, text, name):
        samples, rate = self._voices.speak(text)
        samples = with_longer_pauses(np.asarray(samples, dtype=np.float32), rate)
        playable = Path(self._folder.name) / f"{name}.wav"
        soundfile.write(playable, samples, rate)
        path = subprocess.run(["wslpath", "-w", str(playable)], check=True, capture_output=True, text=True).stdout.strip()
        moments = np.arange(0, len(samples), rate / SAMPLE_RATE)
        return path, np.interp(moments, np.arange(len(samples)), samples).astype(np.float32)

    def play(self, line):
        try:
            self._send(line)
        except OSError:
            self._start_player()
            self._send(line)

    def _send(self, line):
        self._player.stdin.write(line + "\n")
        self._player.stdin.flush()

    def is_done(self):
        if not select.select([self._player.stdout], [], [], 0)[0]:
            return False
        self._player.stdout.readline()
        return True

    def stop(self):
        self._player.kill()
        self._start_player()

    def close(self):
        self._player.kill()
        self._folder.cleanup()

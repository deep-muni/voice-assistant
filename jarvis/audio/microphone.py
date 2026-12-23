"""Records the user, at a level that the speech models handle well."""
import queue
import subprocess
import threading

import numpy as np

from jarvis.core.ports import SAMPLE_RATE

CHUNK_SAMPLES = SAMPLE_RATE // 10
TARGET_PEAK = 0.5
MAX_GAIN = 40
PEAK_DECAY_PER_CHUNK = 0.98
SILENT_MICROPHONE_SECONDS = 2


class AutoGain:
    """Brings quiet microphones up to a level the speech models handle well."""

    def __init__(self):
        self._peak = 0.0

    def apply(self, chunk):
        self._peak = max(float(np.abs(chunk).max()), self._peak * PEAK_DECAY_PER_CHUNK, TARGET_PEAK / MAX_GAIN)
        return chunk * (TARGET_PEAK / self._peak)


class Microphone:
    def __init__(self):
        self._chunks: queue.Queue[np.ndarray] = queue.Queue()
        self._returned = []
        self._gain = AutoGain()
        self.level = 0.0
        self._process = None

    def open(self):
        if self._process:
            return
        self._process = subprocess.Popen(
            ["parecord", "--raw", f"--rate={SAMPLE_RATE}", "--channels=1", "--format=s16le", "--latency-msec=50"],
            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
        threading.Thread(target=self._pump, args=(self._process,), daemon=True).start()

    def _pump(self, process):
        while data := process.stdout.read(CHUNK_SAMPLES * 2):
            self._chunks.put(np.frombuffer(data, dtype=np.int16).astype(np.float32) / 32768)

    def read(self):
        chunk = self._gain.apply(self.read_unchanged())
        self.level = min(1.0, float(np.abs(chunk).max()) / TARGET_PEAK)
        return chunk

    def put_back(self, chunks):
        self._returned = [*chunks, *self._returned]

    def read_unchanged(self):
        if self._returned:
            return self._returned.pop(0)
        try:
            return self._chunks.get(timeout=SILENT_MICROPHONE_SECONDS)
        except queue.Empty:
            self.close()
            raise ConnectionError("the microphone stopped sending audio")

    def discard_pending(self):
        self._returned = []
        while not self._chunks.empty():
            self._chunks.get_nowait()

    def close(self):
        if self._process:
            self._process.kill()
            self._process.wait()
            self._process = None
        self.discard_pending()

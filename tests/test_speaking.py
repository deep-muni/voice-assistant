"""Playing lines and the choice of voice."""
import asyncio
import base64
import io
import json
import time
import unittest
from unittest.mock import patch

import numpy as np
import soundfile

from jarvis.audio.online_voice_server import serve
from jarvis.audio.speaker import Speaker
from jarvis.audio.voices import ONLINE_REST_SECONDS, OnlineVoice, Voices, VoiceUnavailable

RATE = 24000


def spoken_sound():
    return np.sin(np.arange(RATE // 2) / 20).astype(np.float32) / 2


class OnlineVoiceTest(unittest.TestCase):
    def _speak(self, *parts, delay=0.0):
        class Request:
            def __init__(self, text, voice, **how): pass

            async def stream(self):
                await asyncio.sleep(delay)
                for part in parts:
                    yield {"type": "audio", "data": part}

        return OnlineVoice("voice", "+0%", "+0Hz", Request).speak("hello")

    def test_returns_what_the_service_spoke(self):
        audio = io.BytesIO()
        soundfile.write(audio, spoken_sound(), RATE, format="WAV")
        samples, rate = self._speak(audio.getvalue()[:100], audio.getvalue()[100:])
        self.assertEqual((len(samples), rate), (RATE // 2, RATE))

    def test_gives_up_on_a_stalled_service_in_time(self):
        started_at = time.monotonic()
        with patch("jarvis.audio.voices.ONLINE_VOICE_SECONDS", 0.02), self.assertRaises(VoiceUnavailable):
            self._speak(b"late", delay=60)
        self.assertLess(time.monotonic() - started_at, 1)

    def test_sound_that_cannot_be_read_counts_as_unavailable(self):
        with self.assertRaises(VoiceUnavailable):
            self._speak(b"not a sound")


class Voice:
    def __init__(self, is_available=True):
        self.said = []
        self._is_available = is_available

    def speak(self, text):
        self.said.append(text)
        if not self._is_available:
            raise VoiceUnavailable("TimeoutError")
        return spoken_sound(), RATE


class VoicesTest(unittest.TestCase):
    def test_keeps_the_laptop_voice_for_a_while_after_the_online_voice_failed(self):
        local, online = Voice(), Voice(is_available=False)
        voices = Voices(local, online)
        with patch("jarvis.audio.voices.time.monotonic", return_value=1000), self.assertLogs("jarvis"):
            voices.speak("one")
            voices.speak("two")
        self.assertEqual((online.said, local.said), (["one"], ["one", "two"]))
        with patch("jarvis.audio.voices.time.monotonic", return_value=1000 + ONLINE_REST_SECONDS):
            self.assertIs(voices.current(), online)

    def test_the_laptop_voice_can_be_the_only_one(self):
        local = Voice()
        self.assertIs(Voices(local).current(), local)


class OnlineVoiceServerTest(unittest.TestCase):
    def _answers(self, voice, *texts):
        output = io.StringIO()
        serve(voice, [json.dumps({"text": text}) for text in texts], output)
        return [json.loads(line) for line in output.getvalue().splitlines()]

    def test_answers_each_text_with_its_sound(self):
        answers = self._answers(Voice(), "one", "two")
        self.assertEqual([answer["rate"] for answer in answers], [RATE, RATE])
        heard = np.frombuffer(base64.b64decode(answers[0]["sound"]), "<i2") / 32767
        np.testing.assert_allclose(heard, spoken_sound(), atol=1e-4)

    def test_says_when_the_service_is_unavailable_and_goes_on(self):
        self.assertEqual(self._answers(Voice(is_available=False), "one", "two"), [{"error": "TimeoutError"}] * 2)


class Player:
    """A Windows player that may have died."""

    def __init__(self, is_alive=True):
        self.played = []
        self.stdin, self.stdout = self, io.StringIO()
        self._is_alive = is_alive

    def write(self, line):
        if not self._is_alive:
            raise BrokenPipeError
        self.played.append(line.strip())

    def flush(self): pass
    def kill(self): pass


class SpeakerTest(unittest.TestCase):
    def _speaker(self, *players):
        self.voice = Voice()
        starting = patch("jarvis.audio.speaker.start_powershell", side_effect=players)
        path = patch("jarvis.audio.speaker.subprocess.run")
        starting.start()
        path.start().return_value.stdout = "C:\\line.wav\n"
        self.addCleanup(patch.stopall)
        speaker = Speaker(Voices(self.voice))
        self.addCleanup(speaker.close)
        return speaker

    def test_usual_lines_are_spoken_only_once(self):
        speaker = self._speaker(Player())
        speaker.prepare("Yes, sir?")
        for text in ("Yes, sir?", "Yes, sir?", "Something new."):
            speaker.voice(text)
        self.assertEqual(self.voice.said, ["Yes, sir?", "Something new."])

    def test_the_sound_is_given_as_the_microphone_would_hear_it(self):
        path, sound = self._speaker(Player()).voice("hello")
        self.assertEqual((path, len(sound)), ("C:\\line.wav", 8000))

    def test_a_player_that_died_is_replaced(self):
        replacement = Player()
        self._speaker(Player(is_alive=False), replacement).play("C:\\line.wav")
        self.assertEqual(replacement.played, ["C:\\line.wav"])

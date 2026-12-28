"""Chooses between the online voice and the one on this laptop."""
import asyncio
import io
import logging
import time

import aiohttp
import edge_tts
import soundfile
from edge_tts.exceptions import EdgeTTSException

ONLINE_VOICE_SECONDS = 2.5
VOICE_CHARACTERS_PER_SECOND = 100
ONLINE_REST_SECONDS = 10 * 60
logger = logging.getLogger("jarvis")


class VoiceUnavailable(Exception):
    """The voice could not speak in time."""


class OnlineVoice:
    def __init__(self, voice, rate, pitch, create_request=edge_tts.Communicate, patience=None):
        self._voice, self._rate, self._pitch = voice, rate, pitch
        self._create_request, self._patience = create_request, patience

    def speak(self, text):
        """Returns the sound and its sample rate."""
        request = self._create_request(text, self._voice, rate=self._rate, pitch=self._pitch)
        patience = ONLINE_VOICE_SECONDS if self._patience is None else self._patience
        try:
            audio = asyncio.run(asyncio.wait_for(self._collect(request), patience + len(text) / VOICE_CHARACTERS_PER_SECOND))
            return soundfile.read(io.BytesIO(audio), dtype="float32")
        except (EdgeTTSException, aiohttp.ClientError, soundfile.LibsndfileError, OSError, TimeoutError) as error:
            raise VoiceUnavailable(type(error).__name__)

    @staticmethod
    async def _collect(request):
        return b"".join([part["data"] async for part in request.stream() if part["type"] == "audio"])


class Voices:
    """After the online voice fails, stays with the laptop's voice for a while, so that the voice does not keep changing."""

    def __init__(self, local, online=None):
        self._local, self._online = local, online
        self._online_rests_until = 0.0

    def current(self):
        is_online = self._online and time.monotonic() >= self._online_rests_until
        return self._online if is_online else self._local

    def speak(self, text):
        voice = self.current()
        try:
            return voice.speak(text)
        except VoiceUnavailable as error:
            logger.warning("online voice failed (%s)", error)
            self._online_rests_until = time.monotonic() + ONLINE_REST_SECONDS
            return self._local.speak(text)

"""Measures wake word hits, false wakes and speech to text using generated voices. Never opens the microphone."""
import hashlib
import sys
import tempfile
import time
from pathlib import Path

import edge_tts
import numpy as np
import soundfile
from edge_tts.exceptions import EdgeTTSException

from jarvis.audio.ears import Ears
from jarvis.audio.microphone import CHUNK_SAMPLES, AutoGain
from jarvis.core.ports import SAMPLE_RATE
from jarvis.core.requests import is_clear_yes
from jarvis.settings import load_settings

VOICES = ["en-IN-PrabhatNeural", "en-IN-NeerjaNeural", "en-GB-RyanNeural", "en-GB-SoniaNeural", "en-US-GuyNeural", "en-US-JennyNeural",
          "en-AU-WilliamNeural", "en-IE-ConnorNeural", "en-ZA-LukeNeural", "en-KE-ChilembaNeural"]
WAKES = ["Jarvis.", "Jarvis?", "Hey Jarvis.", "Jarvis, what time is it?", "Okay Jarvis, review the pull request."]
OTHERS = ["The service failed because Java is missing from the server.", "Travis said the harvest was a nervous time for everyone.",
          "Java's garbage collector runs as a service.", "JavaScript and the jar files are in the other folder.",
          "Give this to Marvin or Davis, and ask what the job is.", "Yeah, that is fine."]
SOUNDS = {"normal": (0.2, 0.0005), "quiet": (0.03, 0.0005), "very quiet": (0.01, 0.0005), "background noise": (0.03, 0.003)}
AUDIO_CACHE = Path(tempfile.gettempdir()) / "voice-assistant-tests"
ATTEMPTS = 4


def synthesise(text, voice):
    AUDIO_CACHE.mkdir(exist_ok=True)
    audio = AUDIO_CACHE / f"{hashlib.sha1(f'{voice}{text}'.encode()).hexdigest()}.mp3"
    for attempt in range(ATTEMPTS):
        if audio.exists() and audio.stat().st_size:
            break
        try:
            edge_tts.Communicate(text, voice).save_sync(str(audio))
        except EdgeTTSException:
            audio.unlink(missing_ok=True)
            time.sleep(3 * (attempt + 1))
    samples, rate = soundfile.read(audio, dtype="float32")
    positions = np.arange(0, len(samples), rate / SAMPLE_RATE)
    return np.interp(positions, np.arange(len(samples)), samples).astype(np.float32)


def chunks(samples, volume, noise):
    padded = np.concatenate([np.zeros(SAMPLE_RATE), samples / np.abs(samples).max() * volume, np.zeros(SAMPLE_RATE * 5 // 4)])
    noisy = (padded + np.random.default_rng(1).normal(0, noise, len(padded))).astype(np.float32)
    gain = AutoGain()
    return [gain.apply(noisy[i:i + CHUNK_SAMPLES]) for i in range(0, len(noisy) - CHUNK_SAMPLES, CHUNK_SAMPLES)]


def listen_to(ears, audio):
    """Returns whether the name was noticed, and the sentences heard."""
    ears.forget()
    noticed, sentences = False, []
    for chunk in audio:
        sentence = ears.finished_sentence(chunk)
        noticed = noticed or ears.hears_name()
        if sentence:
            sentences.append(sentence)
    return noticed or any(map(ears.is_addressed, sentences)), sentences


def check(ears, sound, group, texts, should_wake, voices):
    results = [(voice, text, *listen_to(ears, chunks(synthesise(text, voice), *SOUNDS[sound]))) for text in texts for voice in voices]
    wrong = [result for result in results if result[2] != should_wake]
    taken_as_yes = [result for result in results if should_wake and any(is_clear_yes(ears.without_name(heard)) for heard in result[3])]
    print(f"{sound}: {group} {len(results) - len(wrong)}/{len(results)}, taken as a yes {len(taken_as_yes)}", flush=True)
    for label, problems in (("wrong", wrong), ("taken as yes", taken_as_yes)):
        for voice, text, _, sentences in problems:
            print(f"   {label}:", voice, text, sentences, flush=True)


def main():
    """Takes the sounds, "awake" or "asleep" for one half, and a part such as 1/3 of the voices, so that parts can run side by side."""
    part, parts = next(([int(number) for number in argument.split("/")] for argument in sys.argv[1:] if "/" in argument), (1, 1))
    sounds = [argument for argument in sys.argv[1:] if argument in SOUNDS] or SOUNDS
    halves = [half for half in ("awake", "asleep") if half in sys.argv[1:]] or ("awake", "asleep")
    ears = Ears(load_settings().wake_word)
    for sound in sounds:
        if "awake" in halves:
            check(ears, sound, "name heard", WAKES, True, VOICES[part - 1::parts])
        if "asleep" in halves:
            check(ears, sound, "stayed asleep", OTHERS, False, VOICES[part - 1::parts])


if __name__ == "__main__":
    main()

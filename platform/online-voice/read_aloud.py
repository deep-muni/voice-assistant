"""Reads text aloud for Jarvis. Gets a line of JSON for each text and answers with a line that holds its sound.

It is a program of its own, so that Jarvis needs neither Python nor this voice: any program that answers the same way
can take its place in jarvis.toml.
"""
import asyncio
import base64
import io
import json
import sys

LEAST_PATIENCE_SECONDS = 6
CHARACTERS_PER_SECOND = 100


def serve(speak, lines, output):
    for line in lines:
        output.write(json.dumps(answer(speak, json.loads(line)["text"])) + "\n")
        output.flush()


def answer(speak, text):
    try:
        sound, rate = speak(text)
    except Exception as error:  # Whatever went wrong, Jarvis goes on with its other voice.
        return {"error": type(error).__name__}
    return {"rate": rate, "sound": base64.b64encode(sound).decode()}


def online(voice):
    import edge_tts
    import soundfile

    async def fetch(text):
        return b"".join([part["data"] async for part in edge_tts.Communicate(text, voice).stream() if part["type"] == "audio"])

    def speak(text):
        patience = LEAST_PATIENCE_SECONDS + len(text) / CHARACTERS_PER_SECOND
        samples, rate = soundfile.read(io.BytesIO(asyncio.run(asyncio.wait_for(fetch(text), patience))), dtype="int16")
        return samples.astype("<i2").tobytes(), rate

    return speak


if __name__ == "__main__":
    serve(online(sys.argv[1]), sys.stdin, sys.stdout)

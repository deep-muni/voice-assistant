"""Lends the online voice to the new Jarvis: gets a line of JSON for each text and answers with its sound."""
import base64
import json
import sys

from jarvis.audio.voices import OnlineVoice, VoiceUnavailable

PATIENCE_SECONDS = 6
LOUDEST = 32767


def serve(voice, lines, output):
    for line in lines:
        output.write(json.dumps(answer(voice, json.loads(line)["text"])) + "\n")
        output.flush()


def answer(voice, text):
    try:
        samples, rate = voice.speak(text)
    except VoiceUnavailable as error:
        return {"error": str(error)}
    return {"rate": rate, "sound": base64.b64encode((samples * LOUDEST).astype("<i2").tobytes()).decode()}


if __name__ == "__main__":
    serve(OnlineVoice(sys.argv[1], "+0%", "+0Hz", patience=PATIENCE_SECONDS), sys.stdin, sys.stdout)

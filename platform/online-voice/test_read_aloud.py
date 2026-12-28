import io
import json
import unittest

from read_aloud import serve


def silence(text):
    return b"\0\0" * len(text), 24000


def no_internet(text):
    raise TimeoutError("nobody answered")


class ReadingAloud(unittest.TestCase):
    def answers(self, speak, *texts):
        output = io.StringIO()
        serve(speak, [json.dumps({"text": text}) for text in texts], output)
        return [json.loads(line) for line in output.getvalue().splitlines()]

    def test_every_text_gets_its_sound(self):
        self.assertEqual(self.answers(silence, "a", "bc"), [{"rate": 24000, "sound": "AAA="}, {"rate": 24000, "sound": "AAAAAA=="}])

    def test_a_failure_is_told_and_the_next_text_is_still_read(self):
        self.assertEqual(self.answers(no_internet, "a", "b"), [{"error": "TimeoutError"}] * 2)


if __name__ == "__main__":
    unittest.main()

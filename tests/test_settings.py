"""Reading config.toml."""
import tempfile
import unittest
from pathlib import Path

from jarvis.settings import CONFIG_FILE, ConfigError, load_settings


class SettingsTest(unittest.TestCase):
    def _load(self, change=lambda text: text, own_text=""):
        with tempfile.TemporaryDirectory() as folder:
            file, own_file = Path(folder) / "config.toml", Path(folder) / "config.local.toml"
            file.write_text(change(CONFIG_FILE.read_text()))
            own_file.write_text(own_text)
            return load_settings(file, own_file)

    def test_the_shipped_file_is_complete(self):
        settings = load_settings(own_file=Path("/nonexistent"))
        self.assertLessEqual(set(settings.work.usual_servers), set(settings.work.servers))

    def test_the_users_own_file_wins_and_leaves_the_rest(self):
        settings = self._load(own_text='wake_word = "Friday"')
        self.assertEqual((settings.wake_word, settings.work.main_repository), ("Friday", "Example"))

    def test_a_mistake_in_the_users_own_file_is_named(self):
        with self.assertRaisesRegex(ConfigError, "config.local.toml can't be read"):
            self._load(own_text="[")

    def test_names_the_line_that_needs_attention(self):
        for problem, change in {
            "wake_word is missing": lambda text: text.replace("wake_word", "# wake_word"),
            "volume is not a known setting": lambda text: f"volume = 3\n{text}",
            "conversation_timeout_seconds must be a int": lambda text: text.replace("conversation_timeout_seconds = 20", 'conversation_timeout_seconds = "20"'),
            "work.main_repository is missing": lambda text: text.replace("main_repository", "# main_repository"),
            "can't be read": lambda text: text + "[",
        }.items():
            with self.subTest(problem), self.assertRaisesRegex(ConfigError, problem):
                self._load(change)

"""Where things live, and what the user can change in config.toml, or in config.local.toml for values that stay on this laptop."""
import logging
import tomllib
from dataclasses import dataclass, fields
from logging.handlers import RotatingFileHandler
from pathlib import Path
from typing import Any, get_origin, get_type_hints

HOME = Path.home()
PROJECT_DIR = Path(__file__).resolve().parent.parent
CONFIG_FILE = PROJECT_DIR / "config.toml"
OWN_CONFIG_FILE = PROJECT_DIR / "config.local.toml"
MODELS_DIR = PROJECT_DIR / "models"
REVIEWS_DIR = PROJECT_DIR / "reviews"
LAUNCHER = PROJECT_DIR / "bin/jarvis"
STATE_DIR = HOME / ".local/state/jarvis"
LOG_FILE = STATE_DIR / "jarvis.log"
CLAUDE = HOME / ".local/bin/claude"
LARGEST_LOG_BYTES = 500_000


class ConfigError(Exception):
    """Says which setting needs attention."""


@dataclass(frozen=True)
class Work:
    repositories_dir: str
    main_repository: str
    azure_organisation: str
    azure_project: str
    usual_servers: list[str]
    servers: dict[str, str]

    @property
    def repositories(self) -> Path:
        return Path(self.repositories_dir).expanduser()

    @property
    def main_folder(self) -> Path:
        return self.repositories / self.main_repository


@dataclass(frozen=True)
class Settings:
    wake_word: str
    voice: str
    rate: str
    pitch: str
    prefer_online_voice: bool
    min_turn_seconds: int
    quiet_start: str
    quiet_end: str
    conversation_timeout_seconds: int
    recording_apps: list[str]
    work: Work


def load_settings(file: Path = CONFIG_FILE, own_file: Path = OWN_CONFIG_FILE) -> Settings:
    own_values = _parse(own_file) if own_file.exists() else {}
    return _read(Settings, _parse(file) | own_values, "")


def _parse(file: Path) -> dict[str, Any]:
    try:
        return tomllib.loads(file.read_text())
    except (OSError, tomllib.TOMLDecodeError) as error:
        raise ConfigError(f"{file.name} can't be read: {error}")


def _read(kind: type, values: dict[str, Any], section: str) -> Any:
    expected = get_type_hints(kind)
    for name in values.keys() - expected.keys():
        raise ConfigError(f"Settings: {section}{name} is not a known setting")
    for name in expected.keys() - values.keys():
        raise ConfigError(f"Settings: {section}{name} is missing")
    return kind(**{field.name: _checked(expected[field.name], values[field.name], f"{section}{field.name}") for field in fields(kind)})


def _checked(kind: Any, value: Any, name: str) -> Any:
    if kind is Work and isinstance(value, dict):
        return _read(Work, value, f"{name}.")
    plain = get_origin(kind) or kind
    if type(value) is not plain:
        raise ConfigError(f"Settings: {name} must be a {plain.__name__}")
    return value


def set_up_log() -> None:
    """Records failures only, never what was said."""
    STATE_DIR.mkdir(parents=True, exist_ok=True)
    handler = RotatingFileHandler(LOG_FILE, maxBytes=LARGEST_LOG_BYTES, backupCount=1)
    handler.setFormatter(logging.Formatter("%(asctime)s %(levelname)s %(message)s", "%F %T"))
    logger = logging.getLogger("jarvis")
    logger.addHandler(handler)
    logger.setLevel(logging.INFO)
    logger.propagate = False

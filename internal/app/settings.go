package app

import (
	"fmt"

	"github.com/BurntSushi/toml"

	"github.com/deep-muni/voice-assistant/internal/desktop"
	"github.com/deep-muni/voice-assistant/internal/models"
)

type settings struct {
	CallsYou  string                     `toml:"calls_you"`
	Models    map[string]models.Setting  `toml:"models"`
	Jobs      jobs                       `toml:"jobs"`
	Nicknames map[string]string          `toml:"nicknames"`
	Websites  map[string]desktop.Website `toml:"websites"`
	Windows   windows                    `toml:"windows"`
	Voice     voiceSettings              `toml:"voice"`
}

type voiceSettings struct {
	Name              string   `toml:"name"`
	StaysAwakeSeconds int      `toml:"stays_awake_seconds"`
	Models            string   `toml:"models"`
	Online            string   `toml:"online"`
	Python            string   `toml:"python"`
	LogWords          bool     `toml:"log_words"`
	NotCalls          []string `toml:"not_calls"`
}

type windows struct {
	Dotnet string `toml:"dotnet"`
}

// jobs names the models to try for each kind of work, in order.
type jobs struct {
	Conversation []string `toml:"conversation"`
}

// readSettings refuses unknown names, so a spelling mistake is not silently ignored.
func readSettings(path string) (settings, error) {
	var read settings
	found, err := toml.DecodeFile(path, &read)
	if err != nil {
		return settings{}, fmt.Errorf("read the settings: %w", err)
	}
	if unknown := found.Undecoded(); len(unknown) > 0 {
		return settings{}, fmt.Errorf("%s has a setting Jarvis does not know: %s", path, unknown[0])
	}
	return read, nil
}

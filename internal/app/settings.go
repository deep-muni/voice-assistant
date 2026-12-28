package app

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/deep-muni/voice-assistant/internal/adapters/llm"
	"github.com/deep-muni/voice-assistant/internal/adapters/mcpserver"
	"github.com/deep-muni/voice-assistant/internal/adapters/programs"
	"github.com/deep-muni/voice-assistant/internal/core/desktop"
)

type settings struct {
	CallsYou  string                     `toml:"calls_you"`
	Models    map[string]llm.Setting     `toml:"models"`
	Jobs      jobs                       `toml:"jobs"`
	Nicknames map[string]string          `toml:"nicknames"`
	Websites  map[string]desktop.Website `toml:"websites"`
	Windows   windows                    `toml:"windows"`
	Tools     toolSettings               `toml:"tools"`
	// Programs are command-line programs that Jarvis may use.
	Programs map[string]programs.CLISetting     `toml:"programs"`
	MCP      map[string]mcpserver.ServerSetting `toml:"mcp"`
	// Notes are facts about the user's world for the AI model.
	Notes string        `toml:"notes"`
	Voice voiceSettings `toml:"voice"`
}

type toolSettings struct {
	Commands bool `toml:"commands"`
	// ClaudeCode lets Jarvis give coding work to the Claude Code program.
	ClaudeCode bool `toml:"claude_code"`
	Hands      bool `toml:"hands"`
	// NeverLookInto names apps and websites that hold private messages or passwords.
	NeverLookInto []string `toml:"never_look_into"`
}

type voiceSettings struct {
	Name              string   `toml:"name"`
	StaysAwakeSeconds int      `toml:"stays_awake_seconds"`
	Models            string   `toml:"models"`
	Online            string   `toml:"online"`
	Python            string   `toml:"python"`
	LogWords          bool     `toml:"log_words"`
	ShowWords         bool     `toml:"show_words"`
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
// A file beside it called jarvis.local.toml, for example, adds to jarvis.toml or changes it for this computer only.
func readSettings(path string) (settings, error) {
	var read settings
	if err := readInto(&read, path); err != nil {
		return settings{}, err
	}
	ending := filepath.Ext(path)
	err := readInto(&read, strings.TrimSuffix(path, ending)+".local"+ending)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return settings{}, err
	}
	return read, nil
}

func readInto(read *settings, path string) error {
	found, err := toml.DecodeFile(path, read)
	if err != nil {
		return fmt.Errorf("read the settings: %w", err)
	}
	if unknown := found.Undecoded(); len(unknown) > 0 {
		return fmt.Errorf("%s has a setting Jarvis does not know: %s", path, unknown[0])
	}
	return nil
}

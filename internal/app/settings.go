package app

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/deep-muni/voice-assistant/internal/adapters/llm"
	"github.com/deep-muni/voice-assistant/internal/adapters/mcpserver"
	"github.com/deep-muni/voice-assistant/internal/adapters/programs"
	"github.com/deep-muni/voice-assistant/internal/core/commands"
	"github.com/deep-muni/voice-assistant/internal/core/desktop"
)

type settings struct {
	CallsYou  string                 `toml:"calls_you"`
	Models    map[string]llm.Setting `toml:"models"`
	Jobs      jobs                   `toml:"jobs"`
	Nicknames map[string]string      `toml:"nicknames"`
	Websites  map[string]website     `toml:"websites"`
	Search    search                 `toml:"search"`
	Windows   windows                `toml:"windows"`
	Tools     toolSettings           `toml:"tools"`
	// Programs are command-line programs that Jarvis may use.
	Programs map[string]programs.CLISetting     `toml:"programs"`
	MCP      map[string]mcpserver.ServerSetting `toml:"mcp"`
	// Notes are facts about the user's world for the AI model.
	Notes string        `toml:"notes"`
	Voice voiceSettings `toml:"voice"`
}

// website can be opened by its name. The words to look for go at the end of Search.
type website struct {
	Address string `toml:"address"`
	Search  string `toml:"search"`
	// About tells the AI model when to search it, such as "for music".
	About string `toml:"about"`
}

// search names the websites to look things up on when the user names none.
type search struct {
	Usual string `toml:"usual"`
	Media string `toml:"media"`
}

type toolSettings struct {
	Commands bool `toml:"commands"`
	// ClaudeCode lets Jarvis give coding work to the Claude Code program.
	ClaudeCode bool `toml:"claude_code"`
	Hands      bool `toml:"hands"`
	// Memory lets Jarvis keep what the user tells it, and the commands that worked.
	Memory bool `toml:"memory"`
	// Reminders lets Jarvis set timers and reminders.
	Reminders bool `toml:"reminders"`
	// NeverLookInto names apps and websites that hold private messages or passwords.
	NeverLookInto []string `toml:"never_look_into"`
}

type voiceSettings struct {
	Name              string   `toml:"name"`
	StaysAwakeSeconds int      `toml:"stays_awake_seconds"`
	Models            string   `toml:"models"`
	Online            string   `toml:"online"`
	OnlineReader      []string `toml:"online_reader"`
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
	return read, read.check()
}

// check finds names in the settings that lead nowhere.
func (s settings) check() error {
	for use, name := range map[string]string{"usual": s.Search.Usual, "media": s.Search.Media} {
		if name != "" && s.Websites[name].Search == "" {
			return fmt.Errorf("%s under [search] is %q, but [websites] has no address to search it", use, name)
		}
	}
	return nil
}

func (s settings) websites() map[string]desktop.Website {
	all := make(map[string]desktop.Website, len(s.Websites))
	for name, site := range s.Websites {
		all[name] = desktop.Website{Address: site.Address, Search: site.Search}
	}
	return all
}

func (s settings) addresses() []string {
	var all []string
	for _, site := range s.Websites {
		all = append(all, site.Address, site.Search)
	}
	return all
}

// sites are the websites that can be searched.
func (s settings) sites() commands.Sites {
	sites := commands.Sites{Usual: s.Search.Usual, Media: s.Search.Media}
	for _, name := range slices.Sorted(maps.Keys(s.Websites)) {
		if s.Websites[name].Search != "" {
			sites.All = append(sites.All, commands.Site{Name: name, About: s.Websites[name].About})
		}
	}
	return sites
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

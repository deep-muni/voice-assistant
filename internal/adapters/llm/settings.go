// Package llm connects Jarvis to AI models. Which ones, and which is tried first, is a matter of settings.
package llm

import (
	"fmt"
	"os"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/models"
)

const (
	usualWait         = 60 * time.Second
	usualAnswerTokens = 300
)

// Setting describes one model in the settings file.
type Setting struct {
	Type            string `toml:"type"`
	Address         string `toml:"address"`
	Model           string `toml:"model"`
	KeyVariable     string `toml:"key_variable"`
	TimeoutSeconds  int    `toml:"timeout_seconds"`
	MaxAnswerTokens int    `toml:"max_answer_tokens"`
	// Reasoning is how much the model thinks before it answers. Not every service knows it, so it is sent only when set.
	Reasoning string `toml:"reasoning"`
	// Temperature is how freely the model words and chooses things. The service decides when it is not set.
	Temperature *float64 `toml:"temperature"`
	// OnlySimpleTools keeps a small model away from tools it would get wrong.
	OnlySimpleTools bool `toml:"only_simple_tools"`
	// SeesPictures lets a model of type "openai" look at pictures of windows.
	SeesPictures bool `toml:"sees_pictures"`
}

// To support another kind of connection, write a Model for it and add it here.
var connections = map[string]func(Setting) (models.Model, error){
	"openai":      newOpenAIStyle,
	"claude-code": newClaudeCode,
}

// Choose returns the named models in the order given.
func Choose(settings map[string]Setting, names []string) (models.InOrder, error) {
	chosen := make(models.InOrder, 0, len(names))
	for _, name := range names {
		model, err := connect(settings, name)
		if err != nil {
			return nil, err
		}
		chosen = append(chosen, models.Named{Name: name, Model: model})
	}
	return chosen, nil
}

func connect(settings map[string]Setting, name string) (models.Model, error) {
	setting, exists := settings[name]
	if !exists {
		return nil, fmt.Errorf("the settings use a model called %q but have no [models.%s]", name, name)
	}
	build, known := connections[setting.Type]
	if !known {
		return nil, fmt.Errorf("[models.%s] has type %q, which Jarvis does not know", name, setting.Type)
	}
	if setting.Model == "" {
		return nil, fmt.Errorf("[models.%s] needs a model", name)
	}
	model, err := build(setting)
	if err != nil {
		return nil, fmt.Errorf("[models.%s] %w", name, err)
	}
	return model, nil
}

func (s Setting) wait() time.Duration {
	if s.TimeoutSeconds > 0 {
		return time.Duration(s.TimeoutSeconds) * time.Second
	}
	return usualWait
}

func (s Setting) answerTokens() int {
	if s.MaxAnswerTokens > 0 {
		return s.MaxAnswerTokens
	}
	return usualAnswerTokens
}

func (s Setting) key() string {
	if s.KeyVariable == "" {
		return ""
	}
	return os.Getenv(s.KeyVariable)
}

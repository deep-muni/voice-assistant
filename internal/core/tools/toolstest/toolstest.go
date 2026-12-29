// Package toolstest helps to test whatever offers tools, and holds what all of them have to keep to.
package toolstest

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

const soon = 5 * time.Second

// acceptedName is what every AI model takes as the name of a tool.
var acceptedName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// Call is what a model sends to use a tool.
func Call(t *testing.T, tool string, arguments any) models.Call {
	t.Helper()
	line, err := json.Marshal(arguments)
	if err != nil {
		t.Fatal(err)
	}
	return models.Call{ID: "1", Tool: tool, Arguments: line}
}

// Agree uses a tool that has to ask first, and says yes.
func Agree(t *testing.T, box tools.Box, call models.Call) (tools.Result, error) {
	t.Helper()
	_, err := box.Use(t.Context(), call, "")
	needs, isQuestion := errors.AsType[tools.NeedsYes](err)
	if !isQuestion {
		t.Fatalf("it did not ask: %v", err)
	}
	return box.Use(t.Context(), call, needs.Agreement())
}

// Do uses a tool, and says yes in case it asks.
func Do(t *testing.T, box tools.Box, call models.Call) (tools.Result, error) {
	t.Helper()
	result, err := box.Use(t.Context(), call, "")
	if needs, isQuestion := errors.AsType[tools.NeedsYes](err); isQuestion {
		return box.Use(t.Context(), call, needs.Agreement())
	}
	return result, err
}

// Check is the contract of a box: a model can understand what it offers, and a call that makes no sense is explained to
// the model or turned down, never carried out and never a crash.
func Check(t *testing.T, box tools.Box) {
	t.Helper()
	offers := box.Offers()
	if len(offers) == 0 {
		t.Fatal("it offers nothing")
	}
	for i, offer := range offers {
		if !acceptedName.MatchString(offer.Name) || offer.Description == "" {
			t.Errorf("a model can't use %q, described as %q", offer.Name, offer.Description)
		}
		if slices.ContainsFunc(offers[:i], func(other models.Tool) bool { return other.Name == offer.Name }) {
			t.Errorf("it offers %s twice", offer.Name)
		}
		checkParameters(t, offer)
		for _, nonsense := range []string{`[]`, `"x"`, `{`, ``} {
			result, err := box.Use(t.Context(), models.Call{ID: "1", Tool: offer.Name, Arguments: json.RawMessage(nonsense)}, "")
			if err == nil && result.Text == "" {
				t.Errorf("%s took %q without a word", offer.Name, nonsense)
			}
		}
	}
}

func checkParameters(t *testing.T, offer models.Tool) {
	t.Helper()
	line, err := json.Marshal(offer.Parameters)
	if err != nil {
		t.Fatalf("%s: %v", offer.Name, err)
	}
	var schema struct {
		Type       string         `json:"type"`
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}
	if err := json.Unmarshal(line, &schema); err != nil || schema.Type != "object" || schema.Properties == nil {
		t.Errorf("the arguments of %s are described as %s", offer.Name, line)
	}
	for _, name := range schema.Required {
		if _, isDescribed := schema.Properties[name]; !isDescribed {
			t.Errorf("%s needs %q but does not describe it", offer.Name, name)
		}
	}
}

// Watched is a background whose changes and news can be waited for.
type Watched struct {
	*tools.Background
	Running chan []tools.Running
	News    chan tools.News
	Shown   chan []string
}

func Watch() Watched {
	seen := Watched{Running: make(chan []tools.Running, 20), News: make(chan tools.News, 20), Shown: make(chan []string, 5)}
	seen.Background = tools.NewBackground(seen.ShowInTerminal)
	seen.Watch(func(now []tools.Running) { seen.Running <- now }, func(news tools.News) { seen.News <- news })
	return seen
}

// ShowInTerminal stands in for a terminal.
func (w Watched) ShowInTerminal(commandLine []string) error {
	w.Shown <- commandLine
	return nil
}

// Say uses a tool on a job in the background and gives what it says.
func (w Watched) Say(t *testing.T, tool, id string) string {
	t.Helper()
	result, err := w.Use(t.Context(), Call(t, tool, map[string]any{"id": id}), "")
	if err != nil {
		t.Fatal(err)
	}
	return result.Text
}

// Next waits for what comes next, but not for long.
func Next[T any](t *testing.T, from <-chan T) T {
	t.Helper()
	select {
	case value := <-from:
		return value
	case <-time.After(soon):
		t.Fatal("nothing happened")
		panic("unreachable")
	}
}

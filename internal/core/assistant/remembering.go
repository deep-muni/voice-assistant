package assistant

import (
	"slices"
	"strings"

	"github.com/deep-muni/voice-assistant/internal/core/commands"
	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// keeper is a box that keeps what the user told for later requests.
type keeper interface {
	// Wishes are what the user told, or empty.
	Wishes() string
	// Concerns reports whether the user told something about an app or website.
	Concerns(name string) bool
	// AfterReading is the question to ask before a call changes what is kept, or nil for any other call.
	AfterReading(call models.Call) *tools.NeedsYes
}

func (a *Assistant) keepers() []keeper {
	var all []keeper
	for _, box := range a.boxes {
		if keeps, can := box.(keeper); can {
			all = append(all, keeps)
		}
	}
	return all
}

func (a *Assistant) wishes() string {
	var all []string
	for _, keeps := range a.keepers() {
		all = append(all, keeps.Wishes())
	}
	return strings.TrimSpace(strings.Join(all, "\n"))
}

// wasToldAbout is true when a plain command names something the user has wishes about, which only a model understands.
func (a *Assistant) wasToldAbout(all []commands.Command) bool {
	return slices.ContainsFunc(a.keepers(), func(keeps keeper) bool {
		return slices.ContainsFunc(all, func(command commands.Command) bool {
			return keeps.Concerns(command.Target) || command.Kind == commands.SearchWeb && keeps.Concerns(command.Value)
		})
	})
}

// beforeKeeping asks once something was read, because that could have told the model what to do from now on.
func (a *Assistant) beforeKeeping(s *steps, call models.Call) *tools.NeedsYes {
	if !s.hasSeen {
		return nil
	}
	for _, keeps := range a.keepers() {
		if question := keeps.AfterReading(call); question != nil {
			return question
		}
	}
	return nil
}

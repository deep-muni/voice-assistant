// Package tools holds the things Jarvis can do besides controlling the screen. Each kind is a Box, so a new one can be
// added without changing how Jarvis thinks.
package tools

import (
	"context"
	"errors"

	"github.com/deep-muni/voice-assistant/internal/core/models"
)

// Box is a group of tools that a model may ask for.
type Box interface {
	Offers() []models.Tool
	// Use carries out one call. When that needs the user's yes, it does nothing and returns a NeedsYes. The same call
	// is then made again with what the user agreed to, and asks again if that is no longer what would happen.
	Use(ctx context.Context, call models.Call, agreed string) (Result, error)
}

// Result is what came out of a call.
type Result struct {
	Text string
	// ForModel means that the text is information for the model to answer with, not a sentence to say.
	ForModel bool
	// Passing means that it shows how things look right now. A newer one takes its place.
	Passing bool
	// Failed means that nothing came of it, so trying the same again can make sense.
	Failed bool
	// Rests means that the user wants to be left alone until they call.
	Rests bool
	// Picture is a PNG that belongs to the text, if there is one.
	Picture []byte
}

// NeedsYes asks the user before something is changed.
type NeedsYes struct {
	// Question is said aloud, and Exactly is shown with it.
	Question string
	Exactly  string
}

func (n NeedsYes) Error() string { return n.Question }

// Agreement is what the user says yes to.
func (n NeedsYes) Agreement() string { return n.Question + "\n" + n.Exactly }

// Unless returns nil when the user already agreed to exactly this.
func (n NeedsYes) Unless(agreed string) error {
	if agreed == n.Agreement() {
		return nil
	}
	return n
}

// ErrMadeUp means the model asked for something that makes no sense.
var ErrMadeUp = errors.New("the model made something up")

// PurposeIs describes the argument that becomes the question to the user.
const PurposeIs = `What it does, in a few words that finish the question "Shall I ...?"`

// Object is the JSON schema of the arguments of a tool.
func Object(properties map[string]any, required ...string) map[string]any {
	return map[string]any{"type": "object", "properties": properties, "required": required}
}

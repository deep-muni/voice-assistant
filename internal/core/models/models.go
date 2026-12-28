// Package models is what Jarvis needs from an AI model, in its own words. The llm adapter connects the real ones.
package models

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
)

// Model is all Jarvis needs from an AI model, whether it is installed here or online.
type Model interface {
	Ask(ctx context.Context, question Question) (Answer, error)
}

type Question struct {
	Instructions string
	// Examples show a small model what to do. A model that needs none would take them for things that happened.
	Examples     []Message
	Conversation []Message
	// Situation is what is true right now, such as which windows are open.
	Situation string
	Tools     []Tool
}

type Speaker string

const (
	User      Speaker = "user"
	Assistant Speaker = "assistant"
	// Computer reports how a call the model asked for went.
	Computer Speaker = "tool"
)

type Message struct {
	From Speaker
	Text string
	// Calls are what the assistant asked for in this message.
	Calls []Call
	// CallID says which call the computer is reporting on.
	CallID string
	// Picture is a PNG to look at with the text. A model that sees none gets the text alone.
	Picture []byte
}

// Tool is something the model may ask Jarvis to do. Parameters is a JSON schema.
type Tool struct {
	Name        string
	Description string
	Parameters  map[string]any
	// Demanding tools are too much for a small model.
	Demanding bool
}

// Answer holds words, tool calls, or both.
type Answer struct {
	Text  string
	Calls []Call
}

type Call struct {
	ID        string
	Tool      string
	Arguments json.RawMessage
}

// ErrNoModel means the settings name no model for this work, or none of them answered.
var ErrNoModel = errors.New("no AI model answered")

// Named pairs a model with its name in the settings.
type Named struct {
	Name  string
	Model Model
}

// InOrder asks each model in turn until one answers.
type InOrder []Named

func (m InOrder) Ask(ctx context.Context, question Question) (Answer, error) {
	for _, candidate := range m {
		answer, err := candidate.Model.Ask(ctx, question)
		if err == nil {
			return answer, nil
		}
		if ctx.Err() != nil {
			return Answer{}, ctx.Err()
		}
		slog.Warn("model did not answer", "model", candidate.Name, "error", err)
	}
	return Answer{}, fmt.Errorf("%d tried: %w", len(m), ErrNoModel)
}

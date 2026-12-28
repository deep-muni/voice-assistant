// Package modelstest holds what every connection to an AI model has to do, however it reaches the model.
package modelstest

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/models"
)

// Service is a stand-in for the other end of a connection, which gives one answer over and over.
type Service struct {
	Text  string
	Calls []models.Call
	// Fails means that it reports a failure, whatever text comes with it, and Hangs that nothing ever comes.
	Fails, Hangs bool
}

// Check runs the same tests for every connection. connect gives a model behind which the service answers.
func Check(t *testing.T, connect func(t *testing.T, service Service) models.Model) {
	t.Helper()
	question := models.Question{
		Instructions: "Be brief.",
		Conversation: []models.Message{{From: models.User, Text: "Say hello."}},
		Tools:        []models.Tool{{Name: "open_app", Description: "Open an app.", Parameters: map[string]any{"type": "object"}}},
	}
	t.Run("words arrive without space around them", func(t *testing.T) {
		answer, err := connect(t, Service{Text: "  Hello, sir.\n"}).Ask(t.Context(), question)
		if err != nil || answer.Text != "Hello, sir." || len(answer.Calls) > 0 {
			t.Errorf("got %+v, %v", answer, err)
		}
	})
	t.Run("everything it asks for arrives, and can be told apart", func(t *testing.T) {
		asked := []models.Call{{ID: "a", Tool: "open_app", Arguments: json.RawMessage(`{"name":"Paint"}`)}, {ID: "b", Tool: "open_app", Arguments: json.RawMessage(`{"name":"Notepad"}`)}}
		answer, err := connect(t, Service{Calls: asked}).Ask(t.Context(), question)
		if err != nil || len(answer.Calls) != len(asked) || answer.Calls[0].ID == answer.Calls[1].ID {
			t.Fatalf("got %+v, %v", answer, err)
		}
		for i, call := range answer.Calls {
			if call.Tool != asked[i].Tool || string(call.Arguments) != string(asked[i].Arguments) {
				t.Errorf("got %s %s, want %s %s", call.Tool, call.Arguments, asked[i].Tool, asked[i].Arguments)
			}
		}
	})
	t.Run("a failure is never taken for an answer", func(t *testing.T) {
		if answer, err := connect(t, Service{Text: "Hello.", Fails: true}).Ask(t.Context(), question); err == nil {
			t.Errorf("got %+v", answer)
		}
	})
	t.Run("it stops when the user does", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		started := time.Now()
		if _, err := connect(t, Service{Hangs: true}).Ask(ctx, question); !errors.Is(err, context.DeadlineExceeded) || time.Since(started) > 5*time.Second {
			t.Errorf("got %v after %s", err, time.Since(started))
		}
	})
}

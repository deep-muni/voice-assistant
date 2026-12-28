package app

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"time"

	"github.com/deep-muni/voice-assistant/internal/adapters/llm"
	"github.com/deep-muni/voice-assistant/internal/core/models"
)

// timeModels lets the user compare the AI models in the settings.
func timeModels(ctx context.Context, settings settings, out io.Writer) error {
	chosen, err := llm.Choose(settings.Models, slices.Sorted(maps.Keys(settings.Models)))
	if err != nil {
		return err
	}
	if len(chosen) == 0 {
		fmt.Fprintln(out, "The settings name no models.")
	}
	greeting := models.Question{Instructions: "Answer in one short sentence.", Conversation: []models.Message{{From: models.User, Text: "Say hello."}}}
	for _, candidate := range chosen {
		started := time.Now()
		answer, err := candidate.Model.Ask(ctx, greeting)
		took := time.Since(started).Round(100 * time.Millisecond)
		if err != nil {
			fmt.Fprintf(out, "%s: failed after %s: %v\n", candidate.Name, took, err)
			continue
		}
		fmt.Fprintf(out, "%s: %s: %s\n", candidate.Name, took, answer.Text)
	}
	return nil
}

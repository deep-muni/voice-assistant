package llm

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/deep-muni/voice-assistant/internal/core/models"
)

// writtenCall is a call that a model wrote as text, because it was told to or because it is small and got it wrong.
type writtenCall struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// answerIn reads what a model wrote: calls when there are any, otherwise words.
func answerIn(text string) (models.Answer, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return models.Answer{}, errors.New("the model's answer was empty")
	}
	if calls := callsIn(text); len(calls) > 0 {
		return models.Answer{Calls: calls}, nil
	}
	return models.Answer{Text: text}, nil
}

func callsIn(text string) []models.Call {
	start := strings.Index(text, `{"name"`)
	if start < 0 {
		return nil
	}
	var calls []models.Call
	reader := json.NewDecoder(strings.NewReader(text[start:]))
	for {
		var call writtenCall
		if reader.Decode(&call) != nil || call.Name == "" || len(call.Arguments) == 0 {
			return calls
		}
		calls = append(calls, models.Call{ID: fmt.Sprintf("written%d", len(calls)+1), Tool: call.Name, Arguments: call.Arguments})
	}
}

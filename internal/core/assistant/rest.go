package assistant

import (
	"context"

	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// restBox lets the model understand a wish to be left alone that is worded in an unusual way or said along with something else.
type restBox struct{}

func (restBox) Offers() []models.Tool {
	return []models.Tool{{
		Name:        "stand_by",
		Description: "Stop listening until your name is called. Use it whenever the user tells you to stand by, wait, be quiet or leave, also when they add that you should tell them once something is done, which happens by itself.",
		Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
		Demanding:   true,
	}}
}

func (restBox) Use(context.Context, models.Call, string) (tools.Result, error) {
	return tools.Result{Text: "You stand by after your next words, which should be few.", ForModel: true, Rests: true}, nil
}

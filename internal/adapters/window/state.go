package window

import (
	"github.com/deep-muni/voice-assistant/internal/core/screen"
	"github.com/deep-muni/voice-assistant/internal/core/work"
)

// state is what the page in the window draws, as ui/ expects it.
type state struct {
	Mode     screen.Mode `json:"mode"`
	Text     string      `json:"text"`
	Paused   bool        `json:"paused"`
	Listens  bool        `json:"listens"`
	ListOpen bool        `json:"listOpen"`
	Work     []item      `json:"work"`
}

type item struct {
	ID     string      `json:"id"`
	Status work.Status `json:"status"`
	Title  string      `json:"title"`
	Detail string      `json:"detail"`
	Ask    *ask        `json:"ask,omitempty"`
}

type ask struct {
	Question string `json:"question"`
	Exactly  string `json:"exactly"`
	Yes      string `json:"yes"`
}

func drawn(now screen.State) state {
	// Never nil, because the page expects a list.
	items := make([]item, len(now.Work))
	for i, one := range now.Work {
		items[i] = item{ID: one.ID, Status: one.Status, Title: one.Title, Detail: one.Detail, Ask: (*ask)(one.Ask)}
	}
	return state{Mode: now.Mode, Text: now.Text, Paused: now.Paused, Listens: now.Listens, ListOpen: now.ListOpen, Work: items}
}

// press is one line from the page.
type press struct {
	Did  string `json:"did"`
	ID   string `json:"id"`
	Text string `json:"text"`
}

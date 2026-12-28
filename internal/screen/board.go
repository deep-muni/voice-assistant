// Package screen decides what the user sees, and shows it in a window.
package screen

import (
	"sync"
	"time"

	"github.com/deep-muni/voice-assistant/internal/voice"
	"github.com/deep-muni/voice-assistant/internal/work"
)

type Mode string

const (
	Idle      Mode = "idle"
	Listening Mode = "listening"
	Working   Mode = "working"
	Succeeded Mode = "done"
	Failed    Mode = "problem"

	resultStays = 6 * time.Second
)

// State is all the window needs to draw itself.
type State struct {
	Mode     Mode        `json:"mode"`
	Text     string      `json:"text"`
	Paused   bool        `json:"paused"`
	ListOpen bool        `json:"listOpen"`
	Work     []work.Item `json:"work"`
}

// Board gathers what is going on and shows a new state after every change.
type Board struct {
	show func(State)

	mu        sync.Mutex
	attention voice.Attention
	items     []work.Item
	result    result
	listOpen  bool
}

type result struct {
	mode  Mode
	text  string
	until time.Time
}

func NewBoard(show func(State)) *Board { return &Board{show: show, items: []work.Item{}} }

func (b *Board) Attention(now voice.Attention) { b.change(func() { b.attention = now }) }
func (b *Board) Work(items []work.Item)        { b.change(func() { b.items = items }) }
func (b *Board) ToggleList()                   { b.change(func() { b.listOpen = !b.listOpen }) }

// Result shows for a moment how the latest request went.
func (b *Board) Result(text string, worked bool) {
	mode := Failed
	if worked {
		mode = Succeeded
	}
	b.change(func() { b.result = result{mode: mode, text: text, until: time.Now().Add(resultStays)} })
	time.AfterFunc(resultStays, func() { b.change(func() {}) })
}

func (b *Board) change(apply func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	apply()
	b.show(b.state())
}

func (b *Board) state() State {
	mode, text := b.headline()
	return State{Mode: mode, Text: text, Paused: b.attention == voice.Paused, ListOpen: b.listOpen, Work: b.items}
}

// headline is the most important thing going on.
func (b *Board) headline() (Mode, string) {
	for _, item := range b.items {
		if item.Status == work.Doing {
			return Working, item.Title
		}
	}
	if time.Now().Before(b.result.until) {
		return b.result.mode, b.result.text
	}
	if b.attention == voice.Awake {
		return Listening, "Say what you want done"
	}
	return Idle, ""
}

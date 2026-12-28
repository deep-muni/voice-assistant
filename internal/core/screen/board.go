// Package screen decides what the user sees. An adapter shows it.
package screen

import (
	"slices"
	"sync"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/voice"
	"github.com/deep-muni/voice-assistant/internal/core/work"
)

type Mode string

const (
	Idle      Mode = "idle"
	Listening Mode = "listening"
	Working   Mode = "working"
	Speaking  Mode = "speaking"
	Asking    Mode = "asking"
	Succeeded Mode = "done"
	Failed    Mode = "problem"

	resultStays = 6 * time.Second
)

// State is all the window needs to draw itself.
type State struct {
	Mode   Mode   `json:"mode"`
	Text   string `json:"text"`
	Paused bool   `json:"paused"`
	// Listens means that the next words need no name, whatever else is shown.
	Listens  bool        `json:"listens"`
	ListOpen bool        `json:"listOpen"`
	Work     []work.Item `json:"work"`
}

// Board gathers what is going on and shows a new state after every change.
type Board struct {
	show func(State)
	// ShowsWords also writes what is said. Otherwise the orb alone tells what goes on.
	ShowsWords bool

	mu        sync.Mutex
	attention voice.Attention
	items     []work.Item
	running   []work.Item
	question  []work.Item
	result    result
	saying    string
	// isPreparing means that the answer is known and its voice is being made.
	isPreparing bool
	// tellsFailure means that what is being said is why something did not work.
	tellsFailure bool
	listOpen     bool
}

type result struct {
	mode  Mode
	text  string
	until time.Time
}

func NewBoard(show func(State)) *Board { return &Board{show: show, items: []work.Item{}} }

func (b *Board) Attention(now voice.Attention) { b.change(func() { b.attention = now }) }

// Work tells what is being done for the user right now.
func (b *Board) Work(items []work.Item) { b.change(func() { b.items = items }) }

// Running lists what goes on in the background. The list closes when nothing is left on it.
func (b *Board) Running(items []work.Item) {
	b.change(func() {
		b.running = items
		b.listOpen = b.listOpen && len(items) > 0
	})
}

// Asks shows a question until it is answered, which Settled tells.
func (b *Board) Asks(question work.Item) { b.change(func() { b.question = []work.Item{question} }) }

func (b *Board) Settled() { b.change(func() { b.question = nil }) }

// all is what goes on in the background, after what waits for the user. What is being answered now is no news to them.
func (b *Board) all() []work.Item {
	// Never nil, because the window expects a list.
	return append([]work.Item{}, slices.Concat(b.question, b.running)...)
}

func (b *Board) ToggleList() { b.change(func() { b.listOpen = !b.listOpen && len(b.running) > 0 }) }

// CloseList is for when the user turns to something else.
func (b *Board) CloseList() { b.change(func() { b.listOpen = false }) }

// Prepares shows that an answer is about to be said.
func (b *Board) Prepares() {
	b.change(func() { b.isPreparing, b.tellsFailure = true, b.hasFailed() })
}

func (b *Board) hasFailed() bool { return b.result.mode == Failed && time.Now().Before(b.result.until) }

// Says shows what Jarvis is saying, until it is told that nothing is said any more.
func (b *Board) Says(text string) {
	b.change(func() {
		b.saying = text
		b.tellsFailure = text != "" && (b.tellsFailure || b.hasFailed())
		b.isPreparing = false
		if text == "" {
			b.result = result{}
		}
	})
}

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
	if !b.ShowsWords && (b.saying != "" || mode == Working || mode == Listening) {
		text = ""
	}
	return State{Mode: mode, Text: text, Paused: b.attention == voice.Paused, Listens: b.attention == voice.Awake, ListOpen: b.listOpen, Work: b.all()}
}

// headline is the most important thing going on.
func (b *Board) headline() (Mode, string) {
	if b.tellsFailure {
		return Failed, b.saying
	}
	if b.saying != "" {
		return Speaking, b.saying
	}
	for _, item := range b.items {
		if item.Status == work.Doing {
			return Working, item.Title
		}
	}
	if b.isPreparing && len(b.question) == 0 {
		return Working, ""
	}
	if len(b.question) > 0 {
		return Asking, b.question[0].Title
	}
	if time.Now().Before(b.result.until) {
		return b.result.mode, b.result.text
	}
	if b.attention == voice.Awake {
		return Listening, "Say what you want done"
	}
	return Idle, ""
}

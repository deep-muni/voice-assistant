package screen

import (
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/voice"
	"github.com/deep-muni/voice-assistant/internal/core/work"
)

var openingNotepad = []work.Item{{ID: "1", Status: work.Doing, Title: "open notepad"}}

func TestTheScreenShowsTheMostImportantThingGoingOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var latest atomic.Pointer[State]
		board := NewBoard(func(state State) { latest.Store(&state) })
		board.ShowsWords = true
		expect := func(when string, mode Mode, text string) {
			t.Helper()
			synctest.Wait()
			shown := latest.Load()
			if shown.Mode != mode || shown.Text != text {
				t.Errorf("%s: shows %s %q, want %s %q", when, shown.Mode, shown.Text, mode, text)
			}
		}
		board.Attention(voice.Awake)
		expect("awake", Listening, "Say what you want done")
		board.Work(openingNotepad)
		expect("working", Working, "open notepad")
		board.Work(nil)
		board.Result("Notepad is open.", true)
		expect("finished", Succeeded, "Notepad is open.")
		time.Sleep(resultStays)
		expect("a moment later", Listening, "Say what you want done")
		board.Result("It is ten o'clock.", true)
		board.Says("It is ten o'clock.")
		expect("speaking", Speaking, "It is ten o'clock.")
		board.Says("")
		expect("after speaking", Listening, "Say what you want done")
		board.Attention(voice.Asleep)
		expect("asleep", Idle, "")
	})
}

func TestWithoutWordsOnlyAQuestionIsWritten(t *testing.T) {
	var shown State
	board := NewBoard(func(state State) { shown = state })
	for mode, happens := range map[Mode]func(){
		Listening: func() { board.Attention(voice.Awake) },
		Working:   func() { board.Work(openingNotepad) },
		Speaking:  func() { board.Says("It is ten o'clock.") },
	} {
		if happens(); shown.Text != "" {
			t.Errorf("%s shows %q", mode, shown.Text)
		}
	}
	board.Says("")
	board.Work(nil)
	board.Asks(work.Item{ID: "2", Status: work.NeedsYou, Title: "Shall I?"})
	if shown.Mode != Asking || shown.Text != "Shall I?" {
		t.Errorf("shows %+v", shown)
	}
}

func TestAProblemLooksDifferentFromSuccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var latest atomic.Pointer[State]
		NewBoard(func(state State) { latest.Store(&state) }).Result("Sorry, I couldn't find that.", false)
		if shown := latest.Load(); shown.Mode != Failed {
			t.Errorf("shows %s", shown.Mode)
		}
		time.Sleep(resultStays)
	})
}

func TestTheScreenSaysWhenJarvisIsNotListening(t *testing.T) {
	var shown State
	NewBoard(func(state State) { shown = state }).Attention(voice.Paused)
	if !shown.Paused || shown.Mode != Idle {
		t.Errorf("shows %+v", shown)
	}
}

func TestTheWorkListOpensAndCloses(t *testing.T) {
	var shown State
	board := NewBoard(func(state State) { shown = state })
	board.Running(openingNotepad)
	if board.ToggleList(); !shown.ListOpen {
		t.Error("the list did not open")
	}
	if board.ToggleList(); shown.ListOpen {
		t.Error("the list did not close")
	}
}

func TestTheWorkListClosesWhenTheUserTurnsToSomethingElse(t *testing.T) {
	var shown State
	board := NewBoard(func(state State) { shown = state })
	board.Running(openingNotepad)
	board.ToggleList()
	if board.CloseList(); shown.ListOpen {
		t.Error("the list stayed open")
	}
	if board.CloseList(); shown.ListOpen {
		t.Error("closing it twice opened it")
	}
}

func TestTheWorkListClosesWhenNothingIsLeft(t *testing.T) {
	var shown State
	board := NewBoard(func(state State) { shown = state })
	board.Running(openingNotepad)
	board.ToggleList()
	board.Running([]work.Item{})
	if shown.ListOpen {
		t.Error("an empty list stayed open")
	}
	if board.ToggleList(); shown.ListOpen {
		t.Error("an empty list opened")
	}
}

func TestAnEmptyWorkListIsStillAList(t *testing.T) {
	NewBoard(func(state State) {
		if line, err := json.Marshal(state); err != nil || !strings.Contains(string(line), `"work":[]`) {
			t.Errorf("sent %s, %v", line, err)
		}
	}).Attention(voice.Asleep)
}

func TestTheOrbKeepsItsColourWhileAnAnswerGetsItsVoice(t *testing.T) {
	for _, test := range []struct {
		worked bool
		want   Mode
	}{{true, Working}, {false, Failed}} {
		synctest.Test(t, func(t *testing.T) {
			var latest atomic.Pointer[State]
			board := NewBoard(func(state State) { latest.Store(&state) })
			board.Attention(voice.Awake)
			board.Result("", test.worked)
			board.Prepares()
			time.Sleep(2 * resultStays)
			synctest.Wait()
			if shown := latest.Load(); shown.Mode != test.want {
				t.Errorf("worked %t: shows %s, want %s", test.worked, shown.Mode, test.want)
			}
			board.Says("")
			if shown := latest.Load(); shown.Mode != Listening {
				t.Errorf("without a voice: shows %s", shown.Mode)
			}
		})
	}
}

func TestAFailureIsShownForAsLongAsItIsTold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var latest atomic.Pointer[State]
		board := NewBoard(func(state State) { latest.Store(&state) })
		board.Result("", false)
		board.Says("Sorry, that didn't work.")
		time.Sleep(2 * resultStays)
		synctest.Wait()
		if shown := latest.Load(); shown.Mode != Failed || shown.Text != "" {
			t.Errorf("while it is told: shows %s %q", shown.Mode, shown.Text)
		}
		board.Says("")
		board.Says("Standing by.")
		if shown := latest.Load(); shown.Mode != Speaking {
			t.Errorf("afterwards: shows %s", shown.Mode)
		}
	})
}

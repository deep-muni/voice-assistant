package app

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deep-muni/voice-assistant/internal/adapters/speech"
	"github.com/deep-muni/voice-assistant/internal/core/assistant"
	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/screen"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

const hearingRate = 100

// room stands in for the user, the window and the sound of the computer. How much longer than usual a
// sound is says which sentence of said it holds.
type room struct {
	said     []string
	recorder string
	presses  chan screen.Press
	loses    chan error

	mu     sync.Mutex
	spoken []string
	texts  map[float32]string
	seen   []screen.Mode
}

func newRoom(said ...string) *room {
	return &room{said: said, presses: make(chan screen.Press), loses: make(chan error, 1), texts: map[float32]string{}}
}

func (r *room) Hear(sound []float32) (string, bool) {
	if number := len(sound) - hearingRate; number > 0 {
		return r.said[number-1], true
	}
	return "", false
}
func (*room) Read([]float32) string { return "" }
func (*room) Speaking() bool        { return false }
func (*room) Forget()               {}

func (r *room) Speak(_ context.Context, text string) (speech.Speech, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	mark := float32(len(r.texts)+1) / hearingRate
	r.texts[mark] = text
	return speech.Speech{Sound: slices.Repeat([]float32{mark}, hearingRate), Rate: hearingRate}, nil
}

func (r *room) play(_ context.Context, sound []float32, _ int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.spoken = append(r.spoken, r.texts[sound[0]])
	return nil
}

// listen gives the sentences with a pause in between, and then silence.
func (r *room) listen(ctx context.Context, heard chan<- []float32) error {
	defer close(heard)
	for number := 0; ; number++ {
		chunk := make([]float32, hearingRate)
		if number > 0 && number <= len(r.said) {
			chunk = make([]float32, hearingRate+number)
		}
		select {
		case <-ctx.Done():
			return nil
		case err := <-r.loses:
			return err
		case heard <- chunk:
			time.Sleep(3 * time.Second)
		}
	}
}

type shownRoom struct{ *room }

func (s shownRoom) Show(state screen.State) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = append(s.seen, state.Mode)
}
func (shownRoom) Hear(float64)                   {}
func (s shownRoom) Presses() <-chan screen.Press { return s.presses }

func (r *room) MicrophoneUsers(context.Context) ([]string, error) {
	if r.recorder == "" {
		return nil, nil
	}
	return []string{r.recorder}, nil
}
func (*room) Played(context.Context, time.Duration) ([]float32, error) { return nil, nil }

// talk lets Jarvis listen in the room until it ends by itself or by what happens.
func (r *room) talk(t *testing.T, happens func()) (ended error) {
	t.Helper()
	settings := settings{Voice: voiceSettings{Name: "Jarvis", StaysAwakeSeconds: 8, NotCalls: []string{"Recorder"}}}
	noon := func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }
	jarvis := assistant.New(nil, models.InOrder{}, noon, assistant.World{})
	jobs := tools.NewBackground(nil)
	defer jobs.Close()
	go func() {
		time.Sleep(time.Minute)
		happens()
	}()
	senses := senses{ears: r, rate: hearingRate, voice: r, listen: r.listen, play: r.play}
	return converseAloud(t.Context(), settings, senses, shownRoom{r}, r, jarvis, jobs)
}

func TestASpokenRequestIsAnsweredAloudAndTheUserCanCloseJarvis(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		room := newRoom("What a nice day.", "Jarvis, what time is it?")
		if err := room.talk(t, func() { room.presses <- screen.Press{Did: "close"} }); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(room.spoken, []string{"It's 12:00 PM."}) {
			t.Errorf("it said %q", room.spoken)
		}
		if !slices.Contains(room.seen, screen.Speaking) {
			t.Errorf("the window showed %q", room.seen)
		}
	})
}

func TestNothingIsHeardDuringACall(t *testing.T) {
	for recorder, answers := range map[string]int{"Meetings": 0, "Recorder": 1} {
		synctest.Test(t, func(t *testing.T) {
			room := newRoom("Hello.", "Jarvis, what time is it?")
			room.recorder = recorder
			if err := room.talk(t, func() { room.presses <- screen.Press{Did: "close"} }); err != nil {
				t.Fatal(err)
			}
			if len(room.spoken) != answers {
				t.Errorf("while %s uses the microphone, it said %q", recorder, room.spoken)
			}
		})
	}
}

func TestJarvisNeverListensOnWithoutItsWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		room := newRoom()
		if err := room.talk(t, func() { close(room.presses) }); !errors.Is(err, errWindowLost) {
			t.Errorf("got %v", err)
		}
	})
}

func TestALostMicrophoneIsReported(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gone := errors.New("the microphone is gone")
		room := newRoom()
		defer close(room.presses)
		if err := room.talk(t, func() { room.loses <- gone }); !errors.Is(err, gone) {
			t.Errorf("got %v", err)
		}
	})
}

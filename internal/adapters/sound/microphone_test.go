package sound

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

// recorder delivers one chunk every 100 ms until it breaks after lasting this long. Zero means it never opens.
type recorder struct {
	lasts  []time.Duration
	opened int
	open   int
}

func (r *recorder) start(deliver func([]float32)) (func(), error) {
	if r.opened >= len(r.lasts) || r.lasts[r.opened] == 0 {
		r.opened++
		return nil, errors.New("no microphone")
	}
	lasts := r.lasts[r.opened]
	r.opened++
	r.open++
	done := make(chan struct{})
	go func() {
		for ends := time.Now().Add(lasts); time.Now().Before(ends); {
			select {
			case <-done:
				return
			case <-time.After(100 * time.Millisecond):
				deliver([]float32{0.1})
			}
		}
	}()
	return func() { close(done); r.open-- }, nil
}

func listenTo(t *testing.T, r *recorder, length time.Duration) (chunks int, err error) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), length)
		defer cancel()
		sound := make(chan []float32, 10)
		result := make(chan error, 1)
		go func() { result <- (&Microphone{open: r.start}).Listen(ctx, sound) }()
		for range sound {
			chunks++
		}
		err = <-result
	})
	return chunks, err
}

func TestSoundArrivesUntilListeningStops(t *testing.T) {
	r := &recorder{lasts: []time.Duration{time.Hour}}
	if chunks, err := listenTo(t, r, 1050*time.Millisecond); err != nil || chunks != 10 {
		t.Errorf("got %d chunks, %v", chunks, err)
	}
	if r.open != 0 {
		t.Error("the microphone was left on")
	}
}

func TestTheMicrophoneIsReconnectedAfterSleep(t *testing.T) {
	r := &recorder{lasts: []time.Duration{time.Second, 0, time.Hour}}
	if chunks, err := listenTo(t, r, 10*time.Second); err != nil || chunks < 40 || r.opened != 3 {
		t.Errorf("got %d chunks after opening %d times, %v", chunks, r.opened, err)
	}
	if r.open != 0 {
		t.Error("the microphone was left on")
	}
}

func TestAMicrophoneThatNeverComesBackIsReported(t *testing.T) {
	if _, err := listenTo(t, &recorder{}, time.Hour); err == nil {
		t.Error("the missing microphone went unnoticed")
	}
}

func TestAQuietVoiceIsMadeLouderAndALoudOneIsNot(t *testing.T) {
	var level Gain
	if got := level.Apply([]float32{0.05, -0.05}); got[0] < 0.49 || got[1] > -0.49 {
		t.Errorf("quiet became %v", got)
	}
	if got := level.Apply([]float32{1}); got[0] != 0.5 {
		t.Errorf("loud became %v", got)
	}
	var silent Gain
	if got := silent.Apply([]float32{0, 0}); got[0] != 0 {
		t.Errorf("silence became %v", got)
	}
}

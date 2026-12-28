package sound

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gen2brain/malgo"
)

const rate = 16000

// pretended devices keep time like real ones, but have no sound.
var pretended = Devices{systems: []malgo.Backend{malgo.BackendNull}}

func TestPlayingTakesAsLongAsTheSound(t *testing.T) {
	const length = 300 * time.Millisecond
	started := time.Now()
	if err := pretended.Play(t.Context(), make([]float32, int(rate*length.Seconds())), rate); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(started); took < length {
		t.Errorf("it was over after %s", took)
	}
}

func TestPlayingEndsAtOnceWhenItIsStopped(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	started := time.Now()
	err := pretended.Play(ctx, make([]float32, rate*60), rate)
	if took := time.Since(started); !errors.Is(err, context.DeadlineExceeded) || took > 10*time.Second {
		t.Errorf("got %v after %s", err, took)
	}
}

func TestTheMicrophoneDeliversSoundUntilItIsStopped(t *testing.T) {
	delivered := make(chan int, 100)
	stop, err := pretended.Record(rate, func(chunk []float32) { delivered <- len(chunk) })
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case samples := <-delivered:
			if samples == 0 {
				t.Error("a piece without sound arrived")
			}
		case <-time.After(10 * time.Second):
			t.Fatal("no sound arrived")
		}
	}
	stop()
}

func TestAComputerWithoutSoundIsReported(t *testing.T) {
	silent := Devices{systems: []malgo.Backend{malgo.BackendCustom}}
	if err := silent.Play(t.Context(), []float32{0}, rate); err == nil {
		t.Error("the missing speakers went unnoticed")
	}
	if _, err := silent.Record(rate, func([]float32) {}); err == nil {
		t.Error("the missing microphone went unnoticed")
	}
}

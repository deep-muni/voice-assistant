package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/screen"
)

// loading takes as long as real speech models can on a busy computer.
func loading(err error) <-chan openedSenses {
	return inBackground(func() (senses, func(), error) {
		time.Sleep(30 * time.Second)
		return senses{rate: hearingRate}, func() {}, err
	})
}

func TestTheOrbShowsThatJarvisIsBusyWhileItsSpeechModelsLoad(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		room := newRoom()
		go func() { room.presses <- screen.Press{Did: "listen"} }()
		waiting := time.Now()
		opened, err := awaitSenses(t.Context(), shownRoom{room}, loading(nil))
		if err != nil || opened.senses.rate != hearingRate || opened.close == nil {
			t.Fatalf("opened %+v, %v", opened, err)
		}
		if waited := time.Since(waiting); waited != 30*time.Second {
			t.Errorf("a press that means nothing yet ended the waiting after %v", waited)
		}
		if !slices.Equal(room.seen, []screen.Mode{screen.Working}) {
			t.Errorf("the window showed %q", room.seen)
		}
	})
}

func TestJarvisCanBeClosedBeforeItIsReady(t *testing.T) {
	broken := errors.New("a model is missing")
	for name, one := range map[string]struct {
		happens func(room *room, stop context.CancelFunc)
		ends    error
	}{
		"its cross is pressed":       {func(room *room, _ context.CancelFunc) { room.presses <- screen.Press{Did: "close"} }, errClosedEarly},
		"the program is told to end": {func(_ *room, stop context.CancelFunc) { stop() }, errClosedEarly},
		"the window disappears":      {func(room *room, _ context.CancelFunc) { close(room.presses) }, errWindowLost},
		"a model can't be loaded":    {func(*room, context.CancelFunc) {}, broken},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, stop := context.WithCancel(t.Context())
				defer stop()
				room := newRoom()
				go one.happens(room, stop)
				if _, err := awaitSenses(ctx, shownRoom{room}, loading(broken)); !errors.Is(err, one.ends) {
					t.Errorf("ended with %v", err)
				}
				time.Sleep(time.Minute)
			})
		})
	}
}

package voice

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

const lowRate = 1000

// stage stands in for everybody who follows what is said, and writes down what happens.
type stage struct {
	happened []string
	levels   []float64
}

func (s *stage) speaker(voice Voice) Speaker {
	return Speaker{
		Voice:    voice,
		Prepares: func() { s.happened = append(s.happened, "prepares") },
		Says:     func(text string) { s.happened = append(s.happened, "says "+text) },
		Moves:    func(level float64) { s.levels = append(s.levels, level) },
		Play: func(ctx context.Context, sound []float32, rate int) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(len(sound)) * time.Second / time.Duration(rate)):
				s.happened = append(s.happened, "played")
				return nil
			}
		},
	}
}

type soundOf func(text string) (Speech, error)

func (s soundOf) Speak(_ context.Context, text string) (Speech, error) { return s(text) }

func TestEverybodyFollowsWhatIsBeingSaid(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		silenceThenSpeech := append(make([]float32, 50), slices.Repeat([]float32{1}, 60)...)
		var stage stage
		speaker := stage.speaker(soundOf(func(string) (Speech, error) { return Speech{Sound: silenceThenSpeech, Rate: lowRate}, nil }))
		if err := speaker.Say(t.Context(), "hello", func([]float32, int) { stage.happened = append(stage.happened, "starts") }); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if want := []string{"prepares", "says hello", "starts", "played", "says "}; !slices.Equal(stage.happened, want) {
			t.Errorf("got %q, want %q", stage.happened, want)
		}
		if !slices.Equal(stage.levels, []float64{0, 1}) {
			t.Errorf("moved by %v", stage.levels)
		}
	})
}

func TestNothingIsPlayedWithoutAVoice(t *testing.T) {
	hoarse := errors.New("no voice")
	var stage stage
	speaker := stage.speaker(soundOf(func(string) (Speech, error) { return Speech{}, hoarse }))
	err := speaker.Say(t.Context(), "hello", func([]float32, int) { t.Error("it started") })
	if !errors.Is(err, hoarse) || !slices.Equal(stage.happened, []string{"prepares", "says "}) {
		t.Errorf("got %v after %q", err, stage.happened)
	}
}

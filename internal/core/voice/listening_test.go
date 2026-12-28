package voice

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

type listener struct{ heard []float32 }

func (l *listener) Hear(sound []float32) (string, bool) { l.heard = sound; return "", false }
func (*listener) Speaking() bool                        { return false }
func (*listener) Forget()                               {}

func TestAQuietUserIsHeardLouderAndMovesTheOrb(t *testing.T) {
	var ears listener
	var level float64
	loud := &LoudEars{Ears: &ears, Moves: func(now float64) { level = now }}
	loud.Hear(slices.Repeat([]float32{0.05}, 10))
	if ears.heard[0] < 0.49 || level != 1 {
		t.Errorf("heard %v at level %v", ears.heard[0], level)
	}
}

func TestOnlySoundThatCanBeHeardCountsAsPlayed(t *testing.T) {
	music := slices.Repeat([]float32{0.1}, 100)
	for name, example := range map[string]struct {
		sound []float32
		err   error
		want  string
	}{
		"nothing": {},
		"hiss":    {sound: slices.Repeat([]float32{0.0001}, 100)},
		"music":   {sound: music, want: "la la la"},
		"unknown": {err: errors.New("nobody knows")},
	} {
		speakers := PlayedSound{
			Recent: func(context.Context, time.Duration) ([]float32, error) { return example.sound, example.err },
			Read:   func([]float32) string { return "la la la" },
		}
		if words := speakers.Words(t.Context(), time.Second); words != example.want {
			t.Errorf("%s: the words were %q", name, words)
		}
		if played := speakers.Played(t.Context(), time.Second); played != (example.want != "") {
			t.Errorf("%s: played is %v", name, played)
		}
	}
}

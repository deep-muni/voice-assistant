package voice

import (
	"slices"
	"testing"
)

func TestLouderSoundHasAHigherLevel(t *testing.T) {
	for _, example := range []struct {
		sample float32
		count  int
		want   float64
	}{{0, 0, 0}, {0, 100, 0}, {0.125, 100, 0.5}, {-0.125, 100, 0.5}, {1, 100, 1}} {
		if got := Level(slices.Repeat([]float32{example.sample}, example.count)); got != example.want {
			t.Errorf("%d samples of %v have level %v, want %v", example.count, example.sample, got, example.want)
		}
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

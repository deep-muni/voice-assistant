package sound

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

package app

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestTheOrbMovesInTimeWithTheVoice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const rate = 1000
		silenceThenSpeech := append(make([]float32, 50), slices.Repeat([]float32{1}, 50)...)
		var levels []float64
		started := time.Now()
		moveAlong(t.Context(), silenceThenSpeech, rate, func(level float64) { levels = append(levels, level) })
		if took := time.Since(started); !slices.Equal(levels, []float64{0, 1}) || took != 2*orbStep {
			t.Errorf("moved by %v in %s", levels, took)
		}
	})
}

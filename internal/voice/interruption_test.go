package voice

import (
	"math/rand/v2"
	"slices"
	"testing"
)

const testRate = 16000

// speechLike is noise that rises and falls like syllables, with a pause after every five.
func speechLike(seed uint64, seconds int) []float32 {
	random := rand.New(rand.NewPCG(seed, seed))
	var sound []float32
	for syllable := 0; len(sound) < seconds*testRate; syllable++ {
		loudness := 0.05 + 0.15*random.Float64()
		if syllable%6 == 5 {
			loudness = 0
		}
		sound = append(sound, noise(random, loudness, testRate/5)...)
	}
	return sound
}

func userTalking(seconds int) []float32 {
	return noise(rand.New(rand.NewPCG(4, 4)), 0.01, seconds*testRate)
}

func noise(random *rand.Rand, loudness float64, length int) []float32 {
	sound := make([]float32, length)
	for i := range sound {
		sound[i] = float32(random.NormFloat64() * loudness)
	}
	return sound
}

// echoOf is how the microphone hears Jarvis: half a second later and quieter.
func echoOf(own []float32, volume float32) []float32 {
	heard := make([]float32, testRate/2, len(own)+testRate)
	for _, sample := range own {
		heard = append(heard, sample*volume)
	}
	return append(heard, make([]float32, testRate/2)...)
}

func overlap(heard, user []float32, second int) []float32 {
	both := slices.Clone(heard)
	for i, sample := range user {
		both[second*testRate+i] += sample
	}
	return both
}

func isNoticed(own, heard []float32) bool {
	detector := newInterruption(own, testRate, testRate)
	for chunk := range slices.Chunk(heard, testRate/10) {
		if detector.hears(chunk) {
			return true
		}
	}
	return false
}

func TestJarvisIsNotInterruptedByItsOwnVoice(t *testing.T) {
	for seed := range uint64(10) {
		own := LongerPauses(speechLike(seed, 8), testRate)
		for _, volume := range []float32{0.02, 0.1, 0.5, 1} {
			if isNoticed(own, echoOf(own, volume)) {
				t.Errorf("speech %d interrupted itself at volume %.2f", seed, volume)
			}
		}
	}
}

func TestSomeoneTalkingOverJarvisIsNoticed(t *testing.T) {
	for seed := range uint64(10) {
		own := LongerPauses(speechLike(seed, 8), testRate)
		if !isNoticed(own, overlap(echoOf(own, 0.5), userTalking(3), 3)) {
			t.Errorf("nobody was noticed over speech %d", seed)
		}
	}
}

func TestSomeoneIsNoticedWhenTheMicrophoneDoesNotHearJarvis(t *testing.T) {
	own := LongerPauses(speechLike(1, 8), testRate)
	silence := make([]float32, len(own))
	if isNoticed(own, silence) {
		t.Error("silence interrupted Jarvis")
	}
	if !isNoticed(own, overlap(silence, userTalking(2), 3)) {
		t.Error("nobody was noticed")
	}
}

func TestOnlyShortPausesAreMadeLonger(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 1))
	pauseOf := func(milliseconds int) []float32 { return make([]float32, testRate*milliseconds/1000) }
	word := noise(random, 0.1, testRate/2)
	sound := slices.Concat(word, pauseOf(200), word, pauseOf(500), word, pauseOf(30), word)
	if longer := len(LongerPauses(sound, testRate)) - len(sound); longer != len(pauseOf(120)) {
		t.Errorf("made it %d samples longer", longer)
	}
}

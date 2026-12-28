package voice

import "math"

const (
	// Speech is mostly far quieter than its loudest moments.
	speechToFull = 4

	// Quiet microphones are brought up to a level that the speech models handle well.
	usualPeak = 0.5
	mostGain  = 40
	peakFades = 0.98
)

// Level is how loud a sound seems, from 0 for silence to 1.
func Level(sound []float32) float64 {
	if len(sound) == 0 {
		return 0
	}
	var energy float64
	for _, sample := range sound {
		energy += float64(sample) * float64(sample)
	}
	return min(1, speechToFull*math.Sqrt(energy/float64(len(sound))))
}

// Gain makes a quiet microphone louder.
type Gain struct{ peak float32 }

func (g *Gain) Apply(chunk []float32) []float32 {
	loudest := float32(0)
	for _, sample := range chunk {
		loudest = max(loudest, sample, -sample)
	}
	g.peak = max(loudest, g.peak*peakFades, float32(usualPeak)/mostGain)
	louder := make([]float32, len(chunk))
	for i, sample := range chunk {
		louder[i] = sample * usualPeak / g.peak
	}
	return louder
}

package sound

import "math"

// Speech is mostly far quieter than its loudest moments.
const speechToFull = 4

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

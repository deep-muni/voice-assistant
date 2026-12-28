package voice

// Recent is the last part of a sound, whose places are counted from its start.
type Recent struct {
	// Keeps is how many samples are kept.
	Keeps int

	sound []float32
	heard int
}

func (r *Recent) Add(sound []float32) {
	r.sound = append(r.sound, sound...)
	if extra := len(r.sound) - r.Keeps; extra > 0 {
		r.sound = append(r.sound[:0], r.sound[extra:]...)
	}
	r.heard += len(sound)
}

// Between leaves out what is no longer kept.
func (r *Recent) Between(start, end int) []float32 {
	first := r.heard - len(r.sound)
	return r.sound[max(0, start-first):max(0, end-first)]
}

func (r *Recent) Forget() { r.sound, r.heard = r.sound[:0], 0 }

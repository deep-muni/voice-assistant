package voice

import (
	"math"
	"slices"
)

// Sound is compared in frames of 10 ms.
const (
	framesPerSecond = 100

	silentShare    = 0.03
	echoFrames     = 9
	earlyFrames    = 5
	leastListening = 8

	pauseShare       = 0.06
	shortPauseFrames = 8
	pauseFrames      = 32

	recentFrames   = 25
	leastLoudness  = 0.002
	talkingShare   = 0.7
	comparedFrames = 600
	leastCompared  = 150
	longestDelay   = 300
	leastLikeness  = 0.6
	noEchoShare    = 0.05
)

// LongerPauses stretches the short pauses in speech, so that there are enough moments to hear someone else.
func LongerPauses(sound []float32, rate int) []float32 {
	frame := rate / framesPerSecond
	loudness := loudnessOf(sound, frame)
	longer, copied := make([]float32, 0, len(sound)), 0
	for _, pause := range stretches(below(loudness, pauseShare)) {
		length := pause.end - pause.start
		if pause.start == 0 || length < shortPauseFrames || length >= pauseFrames {
			continue
		}
		middle := (pause.start + pause.end) / 2 * frame
		longer = append(longer, sound[copied:middle]...)
		longer = append(longer, make([]float32, (pauseFrames-length)*frame)...)
		copied = middle
	}
	return append(longer, sound[copied:]...)
}

// interruption notices someone talking over Jarvis, by listening in the pauses of its own speech.
type interruption struct {
	own    []float64
	pauses []bool
	frame  int
	rest   []float32
	heard  []float64
	// behind is how many frames the microphone runs behind the speech, once that is known.
	behind int
	known  bool
}

// newInterruption takes what Jarvis is about to say, and the rate of the sound that will be heard meanwhile.
func newInterruption(own []float32, ownRate, heardRate int) *interruption {
	loudness := loudnessOf(own, ownRate/framesPerSecond)
	return &interruption{own: loudness, pauses: listeningMoments(loudness), frame: heardRate / framesPerSecond}
}

// listeningMoments marks where Jarvis is silent and the echo of the room has faded.
func listeningMoments(own []float64) []bool {
	moments := make([]bool, len(own))
	for _, silence := range stretches(below(own, silentShare)) {
		start, end := silence.start+echoFrames, silence.end-earlyFrames
		for i := start; end-start >= leastListening && i < end; i++ {
			moments[i] = true
		}
	}
	return moments
}

// hears takes the sound from the microphone, from the moment Jarvis starts to speak.
func (n *interruption) hears(chunk []float32) bool {
	n.rest = append(n.rest, chunk...)
	whole := len(n.rest) / n.frame * n.frame
	n.heard = append(n.heard, loudnessOf(n.rest[:whole], n.frame)...)
	n.rest = append(n.rest[:0], n.rest[whole:]...)
	if n.hasNoEcho() {
		return isTalking(n.heard[len(n.heard)-recentFrames:])
	}
	// A loud voice hides the echo, so what was found before counts until something better is found.
	if delay, known := n.delay(); known {
		n.behind, n.known = delay, true
	}
	if !n.known {
		return false
	}
	now := len(n.heard) - n.behind
	var between []float64
	for i := max(0, now-recentFrames); i < min(now, len(n.pauses)); i++ {
		if n.pauses[i] {
			between = append(between, n.heard[i+n.behind])
		}
	}
	return len(between) >= leastListening && isTalking(between)
}

// share is how much of its speech Jarvis has said.
func (n *interruption) share() float64 {
	return float64(len(n.heard)) / float64(max(1, len(n.own)))
}

// hasNoEcho is true with headphones, or when the system removes Jarvis's voice from the microphone.
func (n *interruption) hasNoEcho() bool {
	earlier := len(n.heard) - recentFrames
	return earlier >= leastCompared && shareAbove(n.heard[:earlier], leastLoudness) < noEchoShare
}

// delay is how many frames the microphone runs behind the speech.
func (n *interruption) delay() (frames int, known bool) {
	start, likeness := max(0, len(n.heard)-comparedFrames), leastLikeness
	for delay := range max(0, min(longestDelay, len(n.heard)-leastCompared)) {
		first := max(start, delay)
		from, to := first-delay, min(len(n.heard)-delay, len(n.own))
		if to-from < leastCompared {
			continue
		}
		if found := alike(n.own[from:to], n.heard[first:first+to-from]); found > likeness {
			likeness, frames, known = found, delay, true
		}
	}
	return frames, known
}

func isTalking(loudness []float64) bool { return shareAbove(loudness, leastLoudness) >= talkingShare }

func shareAbove(loudness []float64, least float64) float64 {
	count := 0
	for _, one := range loudness {
		if one > least {
			count++
		}
	}
	return float64(count) / float64(len(loudness))
}

func loudnessOf(sound []float32, frame int) []float64 {
	loudness := make([]float64, len(sound)/frame)
	for i := range loudness {
		var energy float64
		for _, sample := range sound[i*frame : (i+1)*frame] {
			energy += float64(sample) * float64(sample)
		}
		loudness[i] = math.Sqrt(energy / float64(frame))
	}
	return loudness
}

func below(loudness []float64, share float64) []bool {
	marks := make([]bool, len(loudness))
	if len(loudness) == 0 {
		return marks
	}
	limit := slices.Max(loudness) * share
	for i, one := range loudness {
		marks[i] = one < limit
	}
	return marks
}

type stretch struct{ start, end int }

// stretches are the unbroken runs of marks.
func stretches(marks []bool) []stretch {
	var found []stretch
	for i, marked := range marks {
		if !marked {
			continue
		}
		if last := len(found) - 1; last >= 0 && found[last].end == i {
			found[last].end++
			continue
		}
		found = append(found, stretch{i, i + 1})
	}
	return found
}

// alike is the correlation of two lines of loudness: 1 when they rise and fall together.
func alike(a, b []float64) float64 {
	var sumA, sumB, sumAA, sumBB, sumAB float64
	for i := range a {
		x, y := math.Sqrt(a[i]), math.Sqrt(b[i])
		sumA, sumB = sumA+x, sumB+y
		sumAA, sumBB, sumAB = sumAA+x*x, sumBB+y*y, sumAB+x*y
	}
	count := float64(len(a))
	spread := math.Sqrt((count*sumAA - sumA*sumA) * (count*sumBB - sumB*sumB))
	if !(spread > 0) {
		return 0
	}
	return (count*sumAB - sumA*sumB) / spread
}

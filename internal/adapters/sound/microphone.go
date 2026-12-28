// Package sound records from the microphone and plays through the speakers, the same way on every system.
package sound

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

const (
	silentTooLong = 2 * time.Second
	giveUpAfter   = time.Minute

	// Quiet microphones are brought up to a level that the speech models handle well.
	usualPeak     = 0.5
	mostGain      = 40
	peakFades     = 0.98
	chunksWaiting = 50
)

// opener starts recording. The recorder calls deliver with each piece of sound until it is stopped.
type opener func(deliver func([]float32)) (stop func(), err error)

type Microphone struct{ open opener }

// NewMicrophone records one channel at the rate given, from the microphone chosen in the system's settings.
func NewMicrophone(rate int) *Microphone {
	return &Microphone{open: func(deliver func([]float32)) (func(), error) { return record(rate, deliver) }}
}

// Listen sends sound as it is until ctx ends. It reconnects by itself, because the sound system goes away when a laptop sleeps.
func (m *Microphone) Listen(ctx context.Context, sound chan<- []float32) error {
	defer close(sound)
	lastHeard := time.Now()
	for time.Since(lastHeard) <= giveUpAfter {
		incoming := make(chan []float32, chunksWaiting)
		stop, err := m.open(func(chunk []float32) { sendIfRoom(incoming, chunk) })
		if err != nil {
			slog.Warn("the microphone could not be opened", "error", err)
			stop = func() {}
		}
		for heard := true; heard; {
			select {
			case <-ctx.Done():
				stop()
				return nil
			case chunk := <-incoming:
				lastHeard = time.Now()
				sendIfRoom(sound, chunk)
			case <-time.After(silentTooLong):
				heard = false
			}
		}
		slog.Warn("the microphone stopped sending sound; reconnecting")
		stop()
	}
	return errors.New("the microphone did not come back")
}

// sendIfRoom drops sound nobody has time for, instead of falling further and further behind.
func sendIfRoom(sound chan<- []float32, chunk []float32) {
	select {
	case sound <- chunk:
	default:
	}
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

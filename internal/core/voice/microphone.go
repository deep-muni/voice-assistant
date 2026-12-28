package voice

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

const (
	silentTooLong = 2 * time.Second
	giveUpAfter   = time.Minute
	chunksWaiting = 50
)

// Recorder starts recording. It calls deliver with each piece of sound until it is stopped.
type Recorder func(deliver func([]float32)) (stop func(), err error)

// Microphone keeps a recorder going.
type Microphone struct{ Open Recorder }

// Listen sends sound as it is until ctx ends. It reconnects by itself, because the sound system goes away when a laptop sleeps.
func (m Microphone) Listen(ctx context.Context, sound chan<- []float32) error {
	defer close(sound)
	lastHeard := time.Now()
	for time.Since(lastHeard) <= giveUpAfter {
		incoming := make(chan []float32, chunksWaiting)
		stop, err := m.Open(func(chunk []float32) { sendIfRoom(incoming, chunk) })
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

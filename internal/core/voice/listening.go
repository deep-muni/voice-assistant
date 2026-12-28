package voice

import (
	"context"
	"log/slog"
	"time"
)

// audible is the level from which sound of the speakers counts.
const audible = 0.004

// LoudEars bring quiet sound up before others hear it, and let something move with it.
type LoudEars struct {
	Ears
	Moves func(level float64)

	gain Gain
}

func (e *LoudEars) Hear(sound []float32) (string, bool) {
	sound = e.gain.Apply(sound)
	e.Moves(Level(sound))
	return e.Ears.Hear(sound)
}

// PlayedSound are the Speakers whose sound can be had. The words in it are read with the same ears that listen to the
// user, so both are misheard alike.
type PlayedSound struct {
	Recent func(ctx context.Context, last time.Duration) ([]float32, error)
	Read   func(sound []float32) string
}

func (p PlayedSound) Words(ctx context.Context, last time.Duration) string {
	if played := p.audible(ctx, last); len(played) > 0 {
		return p.Read(played)
	}
	return ""
}

func (p PlayedSound) Played(ctx context.Context, last time.Duration) bool {
	return len(p.audible(ctx, last)) > 0
}

func (p PlayedSound) audible(ctx context.Context, last time.Duration) []float32 {
	played, err := p.Recent(ctx, last)
	if err != nil {
		slog.Warn("cannot tell what this computer plays", "error", err)
	}
	if Level(played) < audible {
		return nil
	}
	return played
}

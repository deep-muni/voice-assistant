package voice

import (
	"context"
	"log/slog"
	"slices"
	"time"
)

// moveStep is how often what shows the voice moves with it.
const moveStep = 50 * time.Millisecond

// Speaker is a Mouth that speaks with a voice and lets others follow what it says.
type Speaker struct {
	Voice Voice
	// Play returns when the sound was heard.
	Play func(ctx context.Context, sound []float32, rate int) error
	// Prepares is told when a text is being turned into sound.
	Prepares func()
	// Says is told each text when it begins, and nothing when it ends.
	Says func(text string)
	// Moves is told how loud the voice is, in time with it.
	Moves func(level float64)
}

func (s Speaker) Say(ctx context.Context, text string, starts func(sound []float32, rate int)) error {
	started := time.Now()
	s.Prepares()
	defer s.Says("")
	spoken, err := s.Voice.Speak(ctx, text)
	if err != nil {
		return err
	}
	slog.Info("speaks", "after", time.Since(started).Round(time.Millisecond))
	s.Says(text)
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	words := LongerPauses(spoken.Sound, spoken.Rate)
	go s.moveAlong(ctx, words, spoken.Rate)
	starts(words, spoken.Rate)
	return s.Play(ctx, words, spoken.Rate)
}

func (s Speaker) moveAlong(ctx context.Context, spoken []float32, rate int) {
	each := time.NewTicker(moveStep)
	defer each.Stop()
	for piece := range slices.Chunk(spoken, int(float64(rate)*moveStep.Seconds())) {
		select {
		case <-ctx.Done():
			return
		case <-each.C:
			s.Moves(Level(piece))
		}
	}
}

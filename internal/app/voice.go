package app

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/deep-muni/voice-assistant/internal/adapters/sound"
	"github.com/deep-muni/voice-assistant/internal/adapters/speech"
	"github.com/deep-muni/voice-assistant/internal/core/assistant"
	"github.com/deep-muni/voice-assistant/internal/core/desktop"
	"github.com/deep-muni/voice-assistant/internal/core/screen"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
	"github.com/deep-muni/voice-assistant/internal/core/voice"
)

const (
	chunksWaiting = 100
	orbStep       = 50 * time.Millisecond
	// audible is the level from which sound of the speakers counts.
	audible = 0.004
)

// senses are what Jarvis hears and speaks with.
type senses struct {
	ears ears
	// rate is how many samples a second the ears need.
	rate   int
	voice  speaker
	listen func(ctx context.Context, heard chan<- []float32) error
	play   func(ctx context.Context, sound []float32, rate int) error
}

type ears interface {
	voice.Ears
	// Read gives the words in a sound that is already complete.
	Read(sound []float32) string
}

type speaker interface {
	Speak(ctx context.Context, text string) (speech.Speech, error)
}

// display shows what Jarvis does and passes on what the user presses.
type display interface {
	Show(state screen.State)
	Hear(level float64)
	Presses() <-chan screen.Press
}

// surroundings are what else happens with the sound of this computer.
type surroundings interface {
	MicrophoneUsers(ctx context.Context) ([]string, error)
	Played(ctx context.Context, last time.Duration) ([]float32, error)
}

func converseAloud(ctx context.Context, settings settings, senses senses, shown display, around surroundings, jarvis *assistant.Assistant, jobs *tools.Background) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	session := newSession(jarvis, shown.Show)
	session.logsWords = settings.Voice.LogWords
	session.board.ShowsWords = settings.Voice.ShowWords
	session.jobs = jobs
	jobs.Watch(session.showRunning, session.tell)
	greeting, farewell := assistant.Address("Yes?", settings.CallsYou), assistant.Address("Standing by.", settings.CallsYou)
	conversation := &voice.Conversation{
		Name:        settings.Voice.Name,
		Greeting:    greeting,
		Farewell:    farewell,
		StaysAwake:  time.Duration(settings.Voice.StaysAwakeSeconds) * time.Second,
		Ears:        movingEars{Ears: senses.ears, move: shown.Hear, louder: &sound.Gain{}},
		HearingRate: senses.rate,
		Mouth:       mouth{voice: senses.voice, play: senses.play, prepares: session.board.Prepares, says: session.board.Says, move: shown.Hear},
		Answer:      session.answerAloud,
		InCall:      desktop.WatchCalls(ctx, around.MicrophoneUsers, settings.Voice.NotCalls).InCall,
		Speakers:    speakers{around: around, ears: senses.ears},
		News:        session.news,
		Attends:     session.board.Attention,
	}
	session.voice = conversation
	// From now on it is remembered what this computer plays.
	conversation.Speakers.Played(ctx, time.Second)
	// These should come at once when they are needed.
	go func() {
		_, _ = senses.voice.Speak(ctx, greeting)
		_, _ = senses.voice.Speak(ctx, farewell)
	}()
	go jarvis.GetReady(ctx)
	closed := make(chan error, 1)
	go func() {
		defer cancel()
		closed <- session.follow(ctx, shown.Presses())
	}()
	slog.Info("listening")
	fmt.Printf("Say %q and what you want. Ctrl+C ends.\n", settings.Voice.Name)
	if err := listen(ctx, cancel, senses, conversation); err != nil {
		return err
	}
	select {
	case err := <-closed:
		return err
	default:
		return nil
	}
}

func listen(ctx context.Context, cancel context.CancelFunc, senses senses, conversation *voice.Conversation) error {
	heard, lost := make(chan []float32, chunksWaiting), make(chan error, 1)
	go func() { lost <- senses.listen(ctx, heard) }()
	conversation.Hold(ctx, heard)
	cancel()
	return <-lost
}

// movingEars let the orb move with what they hear.
type movingEars struct {
	voice.Ears
	move   func(level float64)
	louder *sound.Gain
}

func (e movingEars) Hear(chunk []float32) (string, bool) {
	chunk = e.louder.Apply(chunk)
	e.move(sound.Level(chunk))
	return e.Ears.Hear(chunk)
}

// speakers read the words in what this computer plays with the same ears that listen to the user, so both are misheard alike.
type speakers struct {
	around surroundings
	ears   ears
}

func (s speakers) Words(ctx context.Context, last time.Duration) string {
	if played := s.played(ctx, last); len(played) > 0 {
		return s.ears.Read(played)
	}
	return ""
}

func (s speakers) Played(ctx context.Context, last time.Duration) bool {
	return len(s.played(ctx, last)) > 0
}

func (s speakers) played(ctx context.Context, last time.Duration) []float32 {
	played, err := s.around.Played(ctx, last)
	if err != nil {
		slog.Warn("cannot tell what this computer plays", "error", err)
	}
	if sound.Level(played) < audible {
		return nil
	}
	return played
}

type mouth struct {
	voice    speaker
	play     func(ctx context.Context, sound []float32, rate int) error
	prepares func()
	says     func(text string)
	move     func(level float64)
}

func (m mouth) Say(ctx context.Context, text string, starts func(sound []float32, rate int)) error {
	started := time.Now()
	m.prepares()
	defer m.says("")
	spoken, err := m.voice.Speak(ctx, text)
	if err != nil {
		return err
	}
	slog.Info("speaks", "after", time.Since(started).Round(time.Millisecond))
	m.says(text)
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	words := voice.LongerPauses(spoken.Sound, spoken.Rate)
	go moveAlong(ctx, words, spoken.Rate, m.move)
	starts(words, spoken.Rate)
	return m.play(ctx, words, spoken.Rate)
}

// moveAlong lets the orb move with what is being said.
func moveAlong(ctx context.Context, spoken []float32, rate int, move func(level float64)) {
	each := time.NewTicker(orbStep)
	defer each.Stop()
	for piece := range slices.Chunk(spoken, int(float64(rate)*orbStep.Seconds())) {
		select {
		case <-ctx.Done():
			return
		case <-each.C:
			move(sound.Level(piece))
		}
	}
}

package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/assistant"
	"github.com/deep-muni/voice-assistant/internal/core/desktop"
	"github.com/deep-muni/voice-assistant/internal/core/screen"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
	"github.com/deep-muni/voice-assistant/internal/core/voice"
)

const chunksWaiting = 100

// senses are what Jarvis hears and speaks with.
type senses struct {
	ears ears
	// rate is how many samples a second the ears need.
	rate   int
	voice  voice.Voice
	listen func(ctx context.Context, heard chan<- []float32) error
	play   func(ctx context.Context, sound []float32, rate int) error
}

type ears interface {
	voice.Ears
	// Read gives the words in a sound that is already complete.
	Read(sound []float32) string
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
		Ears:        &voice.LoudEars{Ears: senses.ears, Moves: shown.Hear},
		HearingRate: senses.rate,
		Mouth:       voice.Speaker{Voice: senses.voice, Play: senses.play, Prepares: session.board.Prepares, Says: session.board.Says, Moves: shown.Hear},
		Answer:      session.answerAloud,
		InCall:      desktop.WatchCalls(ctx, around.MicrophoneUsers, settings.Voice.NotCalls).InCall,
		Speakers:    voice.PlayedSound{Recent: around.Played, Read: senses.ears.Read},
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

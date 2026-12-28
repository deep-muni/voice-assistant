package app

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"time"

	"github.com/deep-muni/voice-assistant/internal/assistant"
	"github.com/deep-muni/voice-assistant/internal/desktop"
	"github.com/deep-muni/voice-assistant/internal/screen"
	"github.com/deep-muni/voice-assistant/internal/sound"
	"github.com/deep-muni/voice-assistant/internal/speech"
	"github.com/deep-muni/voice-assistant/internal/voice"
)

const (
	chunksWaiting = 100
	orbStep       = 50 * time.Millisecond
)

func converseAloud(ctx context.Context, settings voiceSettings, folder string, helper *desktop.Helper, jarvis *assistant.Assistant, windowCommand []string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ears, reader, closeSpeech, err := openSpeech(settings.Models, folder)
	if err != nil {
		return err
	}
	defer closeSpeech()

	show, move := func(screen.State) {}, func(float64) {}
	window, err := screen.OpenWindow(windowCommand...)
	if err != nil {
		slog.Warn("the window could not be opened", "error", err)
		fmt.Println("The window could not be opened, so Jarvis goes on in this terminal:", err)
	} else {
		defer window.Close()
		show, move = window.Show, window.Hear
	}
	session := newSession(jarvis, show)
	conversation := &voice.Conversation{
		Name:       settings.Name,
		StaysAwake: time.Duration(settings.StaysAwakeSeconds) * time.Second,
		Ears:       movingEars{Ears: ears, move: move},
		Mouth:      mouth{voice: reader, move: move},
		Answer:     session.carryOut,
		InCall:     desktop.WatchCalls(ctx, helper.MicrophoneUsers, settings.NotCalls).InCall,
		Attends:    session.board.Attention,
	}
	session.voice = conversation
	if window != nil {
		go func() {
			// Without its window nobody could see that Jarvis still listens, so it ends too.
			defer cancel()
			session.follow(ctx, window.Presses())
		}()
	}
	fmt.Printf("Say %q and what you want. Ctrl+C ends.\n", settings.Name)
	return listen(ctx, cancel, conversation)
}

func listen(ctx context.Context, cancel context.CancelFunc, conversation *voice.Conversation) error {
	heard, lost := make(chan []float32, chunksWaiting), make(chan error, 1)
	go func() { lost <- sound.NewMicrophone(speech.HearingRate).Listen(ctx, heard) }()
	conversation.Hold(ctx, heard)
	cancel()
	return <-lost
}

func openSpeech(models, folder string) (*speech.Ears, *speech.Voice, func(), error) {
	if !filepath.IsAbs(models) {
		models = filepath.Join(folder, models)
	}
	ears, err := speech.NewEars(models)
	if err != nil {
		return nil, nil, nil, err
	}
	reader, err := speech.NewVoice(models)
	if err != nil {
		ears.Close()
		return nil, nil, nil, err
	}
	return ears, reader, func() { reader.Close(); ears.Close() }, nil
}

// movingEars let the orb move with what they hear.
type movingEars struct {
	*speech.Ears
	move func(level float64)
}

func (e movingEars) Hear(chunk []float32) (string, bool) {
	e.move(sound.Level(chunk))
	return e.Ears.Hear(chunk)
}

type mouth struct {
	voice *speech.Voice
	move  func(level float64)
}

func (m mouth) Say(ctx context.Context, text string) error {
	spoken, rate := m.voice.Speak(text)
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go moveAlong(ctx, spoken, rate, m.move)
	return sound.Play(ctx, spoken, rate)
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

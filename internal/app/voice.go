package app

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"time"

	"github.com/deep-muni/voice-assistant/internal/adapters/helper"
	"github.com/deep-muni/voice-assistant/internal/adapters/sound"
	"github.com/deep-muni/voice-assistant/internal/adapters/speech"
	"github.com/deep-muni/voice-assistant/internal/adapters/window"
	"github.com/deep-muni/voice-assistant/internal/core/assistant"
	"github.com/deep-muni/voice-assistant/internal/core/desktop"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
	"github.com/deep-muni/voice-assistant/internal/core/voice"
)

const (
	chunksWaiting = 100
	orbStep       = 50 * time.Millisecond
	// audible is the level from which sound of the speakers counts.
	audible = 0.004

	onlineVoiceProgram = "jarvis.audio.online_voice_server"
)

func converseAloud(ctx context.Context, settings voiceSettings, callsYou string, folder string, helper *helper.Helper, jarvis *assistant.Assistant, jobs *tools.Background, windowCommand []string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ears, reader, closeSpeech, err := openSpeech(settings, folder)
	if err != nil {
		return err
	}
	defer closeSpeech()

	// Without its window nobody could see that Jarvis listens, so it never listens without one.
	window, err := window.OpenWindow(windowCommand...)
	if err != nil {
		return err
	}
	defer window.Close()
	session := newSession(jarvis, window.Show)
	session.logsWords = settings.LogWords
	session.board.ShowsWords = settings.ShowWords
	greeting, farewell := assistant.Address("Yes?", callsYou), assistant.Address("Standing by.", callsYou)
	session.jobs = jobs
	jobs.Watch(session.showRunning, session.tell)
	conversation := &voice.Conversation{
		Name:        settings.Name,
		Greeting:    greeting,
		Farewell:    farewell,
		StaysAwake:  time.Duration(settings.StaysAwakeSeconds) * time.Second,
		Ears:        movingEars{Ears: ears, move: window.Hear, louder: &sound.Gain{}},
		HearingRate: speech.HearingRate,
		Mouth:       mouth{voice: reader, prepares: session.board.Prepares, says: session.board.Says, move: window.Hear},
		Answer:      session.answerAloud,
		InCall:      desktop.WatchCalls(ctx, helper.MicrophoneUsers, settings.NotCalls).InCall,
		Speakers:    speakers{helper: helper, ears: ears},
		News:        session.news,
		Attends:     session.board.Attention,
	}
	session.voice = conversation
	conversation.Speakers.Played(ctx, time.Second)
	// These should come at once when they are needed.
	go func() {
		_, _ = reader.Speak(ctx, greeting)
		_, _ = reader.Speak(ctx, farewell)
	}()
	go jarvis.GetReady(ctx)
	closed := make(chan error, 1)
	go func() {
		defer cancel()
		closed <- session.follow(ctx, window.Presses())
	}()
	slog.Info("listening")
	fmt.Printf("Say %q and what you want. Ctrl+C ends.\n", settings.Name)
	if err := listen(ctx, cancel, conversation); err != nil {
		return err
	}
	select {
	case err := <-closed:
		return err
	default:
		return nil
	}
}

func listen(ctx context.Context, cancel context.CancelFunc, conversation *voice.Conversation) error {
	heard, lost := make(chan []float32, chunksWaiting), make(chan error, 1)
	go func() { lost <- sound.NewMicrophone(speech.HearingRate).Listen(ctx, heard) }()
	conversation.Hold(ctx, heard)
	cancel()
	return <-lost
}

func openSpeech(settings voiceSettings, folder string) (*speech.Ears, *speech.Voices, func(), error) {
	models := within(folder, settings.Models)
	ears, err := speech.NewEars(models)
	if err != nil {
		return nil, nil, nil, err
	}
	local, err := speech.NewVoice(models)
	if err != nil {
		ears.Close()
		return nil, nil, nil, err
	}
	closeLocal := func() { local.Close(); ears.Close() }
	if settings.Online == "" {
		return ears, speech.NewVoices(nil, local), closeLocal, nil
	}
	online := speech.NewOnlineVoice(within(folder, settings.Python), "-m", onlineVoiceProgram, settings.Online)
	return ears, speech.NewVoices(online, local), func() { online.Close(); closeLocal() }, nil
}

func within(folder, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(folder, path)
}

// movingEars let the orb move with what they hear.
type movingEars struct {
	*speech.Ears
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
	helper *helper.Helper
	ears   *speech.Ears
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
	played, err := s.helper.Played(ctx, last)
	if err != nil {
		slog.Warn("cannot tell what this computer plays", "error", err)
	}
	if sound.Level(played) < audible {
		return nil
	}
	return played
}

type mouth struct {
	voice    *speech.Voices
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
	return sound.Play(ctx, words, spoken.Rate)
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

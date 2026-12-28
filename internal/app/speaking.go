package app

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"

	"github.com/deep-muni/voice-assistant/internal/adapters/sound"
	"github.com/deep-muni/voice-assistant/internal/adapters/speech"
	"github.com/deep-muni/voice-assistant/internal/adapters/window"
	"github.com/deep-muni/voice-assistant/internal/core/assistant"
	"github.com/deep-muni/voice-assistant/internal/core/screen"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
	"github.com/deep-muni/voice-assistant/internal/core/voice"
)

// speak opens the real ears, voice and window, and talks with the user until they close Jarvis.
func speak(ctx context.Context, settings settings, folder string, reached reached, jarvis *assistant.Assistant, jobs *tools.Background) error {
	if reached.helper == nil {
		return errNoWindow
	}
	// Loading the speech models takes longest by far, so the window opens meanwhile.
	opening := inBackground(func() (senses, func(), error) { return openSenses(settings.Voice, folder) })
	// Without its window nobody could see that Jarvis listens, so it never listens without one.
	shown, err := window.OpenWindow(append(reached.command, "window")...)
	if err != nil {
		return err
	}
	defer shown.Close()
	opened, err := awaitSenses(ctx, shown, opening)
	if errors.Is(err, errClosedEarly) {
		slog.Info("closed before it was ready")
		return nil
	}
	if err != nil {
		return err
	}
	defer opened.close()
	return converseAloud(ctx, settings, opened.senses, shown, reached.helper, jarvis, jobs)
}

// errClosedEarly means that the user closed Jarvis before it could hear them, which is no failure.
var errClosedEarly = errors.New("closed before it was ready")

type openedSenses struct {
	senses senses
	close  func()
	err    error
}

func inBackground(open func() (senses, func(), error)) <-chan openedSenses {
	opening := make(chan openedSenses, 1)
	go func() {
		senses, closeSenses, err := open()
		opening <- openedSenses{senses: senses, close: closeSenses, err: err}
	}()
	return opening
}

// awaitSenses shows that Jarvis is busy until it can hear and speak. It can be closed meanwhile.
func awaitSenses(ctx context.Context, shown display, opening <-chan openedSenses) (openedSenses, error) {
	shown.Show(screen.State{Mode: screen.Working})
	for {
		select {
		case opened := <-opening:
			return opened, opened.err
		case press, isOpen := <-shown.Presses():
			if !isOpen {
				return openedSenses{}, errWindowLost
			}
			if press.Did == "close" {
				return openedSenses{}, errClosedEarly
			}
		case <-ctx.Done():
			return openedSenses{}, errClosedEarly
		}
	}
}

func openSenses(settings voiceSettings, folder string) (senses, func(), error) {
	models := within(folder, settings.Models)
	var (
		ears            *speech.Ears
		local           *speech.Voice
		noEars, noVoice error
		both            sync.WaitGroup
	)
	both.Go(func() { ears, noEars = speech.NewEars(models) })
	both.Go(func() { local, noVoice = speech.NewVoice(models) })
	both.Wait()
	// Jarvis ends without either of them, which also frees the other.
	if err := errors.Join(noEars, noVoice); err != nil {
		return senses{}, nil, err
	}
	devices := sound.Devices{}
	microphone := voice.Microphone{Open: func(deliver func([]float32)) (func(), error) { return devices.Record(speech.HearingRate, deliver) }}
	opened := senses{ears: ears, rate: speech.HearingRate, voice: voice.NewVoices(nil, local), listen: microphone.Listen, play: devices.Play}
	closeLocal := func() { local.Close(); ears.Close() }
	if settings.Online == "" || len(settings.OnlineReader) == 0 {
		return opened, closeLocal, nil
	}
	online := speech.NewOnlineVoice(folder, append(slices.Clone(settings.OnlineReader), settings.Online)...)
	opened.voice = voice.NewVoices(online, local)
	return opened, func() { online.Close(); closeLocal() }, nil
}

func within(folder, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(folder, path)
}

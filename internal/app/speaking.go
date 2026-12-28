package app

import (
	"context"
	"path/filepath"
	"slices"

	"github.com/deep-muni/voice-assistant/internal/adapters/sound"
	"github.com/deep-muni/voice-assistant/internal/adapters/speech"
	"github.com/deep-muni/voice-assistant/internal/adapters/window"
	"github.com/deep-muni/voice-assistant/internal/core/assistant"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
	"github.com/deep-muni/voice-assistant/internal/core/voice"
)

// speak opens the real ears, voice and window, and talks with the user until they close Jarvis.
func speak(ctx context.Context, settings settings, folder string, screen reached, jarvis *assistant.Assistant, jobs *tools.Background) error {
	if screen.helper == nil {
		return errNoWindow
	}
	senses, closeSenses, err := openSenses(settings.Voice, folder)
	if err != nil {
		return err
	}
	defer closeSenses()
	// Without its window nobody could see that Jarvis listens, so it never listens without one.
	shown, err := window.OpenWindow(append(screen.command, "window")...)
	if err != nil {
		return err
	}
	defer shown.Close()
	return converseAloud(ctx, settings, senses, shown, screen.helper, jarvis, jobs)
}

func openSenses(settings voiceSettings, folder string) (senses, func(), error) {
	models := within(folder, settings.Models)
	ears, err := speech.NewEars(models)
	if err != nil {
		return senses{}, nil, err
	}
	local, err := speech.NewVoice(models)
	if err != nil {
		ears.Close()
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

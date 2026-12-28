package app

import (
	"context"
	"path/filepath"

	"github.com/deep-muni/voice-assistant/internal/adapters/sound"
	"github.com/deep-muni/voice-assistant/internal/adapters/speech"
	"github.com/deep-muni/voice-assistant/internal/adapters/window"
	"github.com/deep-muni/voice-assistant/internal/core/assistant"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

const onlineVoiceProgram = "jarvis.audio.online_voice_server"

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
	opened := senses{ears: ears, rate: speech.HearingRate, voice: speech.NewVoices(nil, local), listen: sound.NewMicrophone(speech.HearingRate).Listen, play: sound.Play}
	closeLocal := func() { local.Close(); ears.Close() }
	if settings.Online == "" {
		return opened, closeLocal, nil
	}
	online := speech.NewOnlineVoice(within(folder, settings.Python), "-m", onlineVoiceProgram, settings.Online)
	opened.voice = speech.NewVoices(online, local)
	return opened, func() { online.Close(); closeLocal() }, nil
}

func within(folder, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(folder, path)
}

package speech

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func onlineVoiceThat(t *testing.T, script string) *OnlineVoice {
	t.Helper()
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "voice"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	voice := NewOnlineVoice(folder, "./voice")
	t.Cleanup(voice.Close)
	return voice
}

func TestTheOnlineVoiceSendsSound(t *testing.T) {
	voice := onlineVoiceThat(t, `while read x; do echo '{"rate":24000,"sound":"AAD/fwGA"}'; done`)
	for range 2 {
		spoken, err := voice.Speak(t.Context(), "hello")
		if err != nil || spoken.Rate != 24000 || !slices.Equal(spoken.Sound, []float32{0, 1, -1}) {
			t.Errorf("got %+v, %v", spoken, err)
		}
	}
}

func TestABrokenOnlineVoiceIsReported(t *testing.T) {
	for name, script := range map[string]string{
		"service fails": `read x; echo '{"error":"TimeoutError"}'; read x`,
		"no sound":      `read x; echo '{"rate":24000,"sound":""}'; read x`,
		"bad sound":     `read x; echo '{"rate":24000,"sound":"?"}'; read x`,
		"nonsense":      `read x; echo nonsense; read x`,
		"crash":         `exit 1`,
	} {
		if _, err := onlineVoiceThat(t, script).Speak(t.Context(), "hello"); err == nil {
			t.Errorf("%s: went unnoticed", name)
		}
	}
	if _, err := NewOnlineVoice("", "/nowhere/voice").Speak(t.Context(), "hello"); err == nil {
		t.Error("a missing program went unnoticed")
	}
}

func TestStoppingDoesNotWaitForTheOnlineVoice(t *testing.T) {
	voice := onlineVoiceThat(t, `read x; read x`)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := voice.Speak(ctx, "hello"); !errors.Is(err, context.DeadlineExceeded) || time.Since(started) > 5*time.Second {
		t.Errorf("got %v after %s", err, time.Since(started))
	}
}

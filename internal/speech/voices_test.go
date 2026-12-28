package speech

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

type fakeVoice struct {
	said []string
	err  error
}

func (f *fakeVoice) Speak(_ context.Context, text string) (Speech, error) {
	f.said = append(f.said, text)
	return Speech{Sound: []float32{0}, Rate: 1}, f.err
}

func say(t *testing.T, voices *Voices, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if _, err := voices.Speak(t.Context(), text); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestTheVoiceOnThisComputerTakesOverWhileTheOnlineOneFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		online, local := &fakeVoice{err: errors.New("no internet")}, &fakeVoice{}
		voices := NewVoices(online, local)
		say(t, voices, "one", "two")
		if !slices.Equal(online.said, []string{"one"}) || !slices.Equal(local.said, []string{"one", "two"}) {
			t.Errorf("online said %v, local said %v", online.said, local.said)
		}
		time.Sleep(onlineRest)
		online.err = nil
		say(t, voices, "three")
		if len(local.said) != 2 {
			t.Errorf("the online voice was not tried again: %v", local.said)
		}
	})
}

func TestShortSentencesAreFetchedOnlyOnce(t *testing.T) {
	online := &fakeVoice{}
	say(t, NewVoices(online, &fakeVoice{}), "Yes?", "Yes?")
	if len(online.said) != 1 {
		t.Errorf("fetched %d times", len(online.said))
	}
}

func TestStoppingJarvisIsNotAFailureOfTheVoice(t *testing.T) {
	online, local := &fakeVoice{err: context.Canceled}, &fakeVoice{}
	voices := NewVoices(online, local)
	stopped, stop := context.WithCancel(t.Context())
	stop()
	if _, err := voices.Speak(stopped, "one"); err == nil || len(local.said) != 0 || voices.rests() {
		t.Errorf("got %v, local said %v", err, local.said)
	}
}

func TestTheVoiceOnThisComputerCanBeTheOnlyOne(t *testing.T) {
	local := &fakeVoice{}
	say(t, NewVoices(nil, local), "one")
	if len(local.said) != 1 {
		t.Error("nothing was said")
	}
}

func onlineVoiceThat(t *testing.T, script string) *OnlineVoice {
	t.Helper()
	path := filepath.Join(t.TempDir(), "voice")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	voice := NewOnlineVoice(path)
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
	if _, err := NewOnlineVoice("/nowhere/voice").Speak(t.Context(), "hello"); err == nil {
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

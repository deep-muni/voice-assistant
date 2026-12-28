package voice

import (
	"context"
	"errors"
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

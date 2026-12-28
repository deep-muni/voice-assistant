package voice

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// room is a working stand-in: each sound is one spoken sentence, numbered by its first sample.
type room struct {
	sentences []string
	inCall    bool
	mute      error

	forgot  int
	asked   []string
	said    []string
	attends []Attention
	while   func()
}

func (r *room) Hear(sound []float32) (string, bool) { return r.sentences[int(sound[0])], true }
func (r *room) Forget()                             { r.forgot++ }
func (r *room) Say(_ context.Context, text string) error {
	r.said = append(r.said, text)
	return r.mute
}

func (r *room) conversation() *Conversation {
	return &Conversation{
		Name: "Jarvis", StaysAwake: 20 * time.Second, Ears: r, Mouth: r,
		InCall:  func() bool { return r.inCall },
		Attends: func(now Attention) { r.attends = append(r.attends, now) },
		Answer: func(_ context.Context, request string) string {
			r.asked = append(r.asked, request)
			if r.while != nil {
				r.while()
			}
			return "Done."
		},
	}
}

// speak says each sentence after the pause given before it.
func (r *room) speak(t *testing.T, pauses ...time.Duration) {
	synctest.Test(t, func(t *testing.T) {
		sound := make(chan []float32)
		go func() {
			defer close(sound)
			for i := range r.sentences {
				if i < len(pauses) {
					time.Sleep(pauses[i])
				}
				sound <- []float32{float32(i)}
				synctest.Wait()
			}
		}()
		r.conversation().Hold(t.Context(), sound)
	})
}

func expectAsked(t *testing.T, r *room, want ...string) {
	t.Helper()
	if !slices.Equal(r.asked, want) {
		t.Errorf("asked %q, want %q", r.asked, want)
	}
}

func TestOnlyWhatIsMeantForJarvisIsAnswered(t *testing.T) {
	r := &room{sentences: []string{"I had lunch with Travis.", "Jarvis, open notepad."}}
	r.speak(t)
	expectAsked(t, r, "open notepad.")
	if !slices.Equal(r.said, []string{"Done."}) {
		t.Errorf("said %q", r.said)
	}
}

func TestAFollowUpNeedsNoName(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, open notepad.", "Put it on the left."}}
	r.speak(t, 0, 19*time.Second)
	expectAsked(t, r, "open notepad.", "Put it on the left.")
}

func TestAfterAQuietWhileTheNameIsNeededAgain(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, open notepad.", "Put it on the left."}}
	r.speak(t, 0, 21*time.Second)
	expectAsked(t, r, "open notepad.")
}

func TestCallingItsNameAloneWakesJarvis(t *testing.T) {
	r := &room{sentences: []string{"Jarvis?", "Open notepad."}}
	r.speak(t)
	expectAsked(t, r, "Open notepad.")
	if r.said[0] != "Yes?" {
		t.Errorf("said %q", r.said)
	}
}

func TestNothingIsListenedToDuringACall(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, open notepad."}, inCall: true}
	r.speak(t)
	expectAsked(t, r)
	if r.forgot == 0 {
		t.Error("what was heard before the call was kept")
	}
	if !slices.Equal(r.attends, []Attention{Paused}) {
		t.Errorf("showed %q", r.attends)
	}
}

func TestACallEndsTheConversation(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, open notepad.", "Hello everyone.", "Let's begin."}}
	calls := 0
	conversation := r.conversation()
	conversation.InCall = func() bool { calls++; return calls == 2 }
	sound := make(chan []float32)
	go func() {
		defer close(sound)
		for i := range r.sentences {
			sound <- []float32{float32(i)}
		}
	}()
	conversation.Hold(t.Context(), sound)
	expectAsked(t, r, "open notepad.")
}

func TestJarvisDoesNotAnswerItself(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, open notepad.", "Done."}}
	sound := make(chan []float32, 2)
	sound <- []float32{0}
	r.while = func() { sound <- []float32{1}; close(sound) }
	r.conversation().Hold(t.Context(), sound)
	expectAsked(t, r, "open notepad.")
}

func TestABrokenSpeakerDoesNotEndTheConversation(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, open notepad.", "Mute."}, mute: errors.New("no speaker")}
	r.speak(t)
	expectAsked(t, r, "open notepad.", "Mute.")
}

func TestItIsShownWhenJarvisListensAndWhenItStops(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, open notepad.", "", ""}}
	r.speak(t, 0, time.Second, 21*time.Second)
	if !slices.Equal(r.attends, []Attention{Asleep, Awake, Asleep}) {
		t.Errorf("showed %q", r.attends)
	}
}

func TestPressingTheOrbWakesJarvisWithoutItsName(t *testing.T) {
	r := &room{sentences: []string{"Open notepad."}}
	conversation := r.conversation()
	conversation.Wake()
	conversation.hear(t.Context(), []float32{0})
	expectAsked(t, r, "Open notepad.")
}

func TestStoppingJarvisWhileItWorksKeepsItQuiet(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, open notepad.", "Hello everyone."}}
	conversation := r.conversation()
	r.while = conversation.Quiet
	conversation.hear(t.Context(), []float32{0})
	conversation.hear(t.Context(), []float32{1})
	expectAsked(t, r, "open notepad.")
	if len(r.said) != 0 {
		t.Errorf("said %q", r.said)
	}
}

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

	// couldNot makes every request fail.
	couldNot bool
	// asks makes the answer to "Delete it." a question.
	asks string
	// rests makes the answer to a request the last one until its name is called.
	rests    string
	speaking bool

	forgot  int
	reheard int
	asked   []string
	said    []string
	attends []Attention
	while   func()
	// prepares is how long it takes until Jarvis can say something.
	prepares time.Duration
	// speaks is the sound of everything Jarvis says. Without it, speaking takes no time.
	speaks   []float32
	speakers Speakers
}

func (r *room) Hear(sound []float32) (string, bool) {
	if len(sound) > 1 {
		r.reheard++
		return "", false
	}
	return r.sentences[int(sound[0])], true
}
func (r *room) Speaking() bool { return r.speaking }
func (r *room) Forget()        { r.forgot++ }
func (r *room) Say(ctx context.Context, text string, starts func([]float32, int)) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(r.prepares):
	}
	r.said = append(r.said, text)
	if r.speaks == nil {
		return r.mute
	}
	starts(r.speaks, testRate)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Duration(len(r.speaks)) * time.Second / testRate):
		return nil
	}
}

func (r *room) conversation() *Conversation {
	return &Conversation{
		Speakers: r.speakers,
		Name:     "Jarvis", Greeting: "Yes?", Farewell: "Standing by.", StaysAwake: 20 * time.Second, Ears: r, HearingRate: testRate, Mouth: r,
		InCall:  func() bool { return r.inCall },
		Attends: func(now Attention) { r.attends = append(r.attends, now) },
		Answer: func(_ context.Context, request string) Reply {
			r.asked = append(r.asked, request)
			if r.while != nil {
				r.while()
			}
			return Reply{Text: "Done.", Unclear: r.couldNot, Asks: r.asks != "" && request == r.asks, Rests: r.rests != "" && request == r.rests}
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

func TestAfterAWishToBeLeftAloneTheNameIsNeededAgain(t *testing.T) {
	r := &room{rests: "wait until it is done.", sentences: []string{"Jarvis, wait until it is done.", "Put it on the left.", "Jarvis, mute."}}
	r.speak(t)
	expectAsked(t, r, "wait until it is done.", "mute.")
}

func TestASentenceBegunInTimeMayTakeLonger(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &room{sentences: []string{"Jarvis, open notepad.", "Put it on the left.", "Hello everyone."}}
		conversation := r.conversation()
		conversation.hear(t.Context(), []float32{0}, nil)
		time.Sleep(19 * time.Second)
		r.speaking = true
		conversation.hear(t.Context(), []float32{1, 1}, nil)
		time.Sleep(5 * time.Second)
		r.speaking = false
		conversation.hear(t.Context(), []float32{1}, nil)
		time.Sleep(21 * time.Second)
		conversation.hear(t.Context(), []float32{2}, nil)
		expectAsked(t, r, "open notepad.", "Put it on the left.")
	})
}

func TestTalkThatIsNotForJarvisGetsNoAnswerAndDoesNotKeepItAwake(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, draw a cat.", "We had lunch.", "Then we left."}, couldNot: true}
	r.speak(t, 0, 12*time.Second, 12*time.Second)
	expectAsked(t, r, "draw a cat.", "We had lunch.")
	if len(r.said) != 1 {
		t.Errorf("said %q", r.said)
	}
}

func TestTheRequestAfterCallingJarvisIsAlwaysAnswered(t *testing.T) {
	r := &room{sentences: []string{"Jarvis?", "Draw a cat."}, couldNot: true}
	r.speak(t)
	if !slices.Equal(r.said, []string{"Yes?", "Done."}) {
		t.Errorf("said %q", r.said)
	}
}

func TestWhileJarvisAsksOnlyAYesOrANoCountsWithoutItsName(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, delete it.", "We had lunch.", "Yes."}, asks: "delete it."}
	r.speak(t, 0, 5*time.Second, 25*time.Second)
	expectAsked(t, r, "delete it.", "Yes.")
}

func TestAYesThatComesTooLateIsIgnored(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, delete it.", "Yes."}, asks: "delete it."}
	r.speak(t, 0, 46*time.Second)
	expectAsked(t, r, "delete it.")
}

func TestStoppingWhileJarvisAsksMeansNo(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, delete it.", "Stop."}, asks: "delete it."}
	r.speak(t, 0, time.Second)
	expectAsked(t, r, "delete it.", "no")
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
	synctest.Test(t, func(t *testing.T) {
		r := &room{sentences: []string{"Jarvis, open notepad.", "Hello everyone.", "Let's begin."}}
		sound := make(chan []float32)
		go func() {
			defer close(sound)
			for i := range r.sentences {
				synctest.Wait()
				r.inCall = i == 1
				sound <- []float32{float32(i)}
			}
		}()
		r.conversation().Hold(t.Context(), sound)
		expectAsked(t, r, "open notepad.")
	})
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
	conversation.hear(t.Context(), []float32{0}, nil)
	expectAsked(t, r, "Open notepad.")
}

func TestStoppingJarvisWhileItWorksKeepsItQuiet(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, open notepad.", "Hello everyone."}}
	conversation := r.conversation()
	r.while = conversation.Quiet
	conversation.hear(t.Context(), []float32{0}, nil)
	conversation.hear(t.Context(), []float32{1}, nil)
	expectAsked(t, r, "open notepad.")
	if len(r.said) != 0 {
		t.Errorf("said %q", r.said)
	}
}

func TestJarvisStaysAwakeAndSilentWhenNothingIsAsked(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, open notepad.", "Yeah.", "Hmm, okay.", "Mute."}}
	r.speak(t)
	expectAsked(t, r, "open notepad.", "Mute.")
}

func TestADismissalEndsTheConversation(t *testing.T) {
	for _, words := range []string{"Stop.", "Jarvis, stop!", "Thank you, Jarvis.", "Never mind.", "That's all.", "Jarvis, can you stand by?", "Go to standby mode.", "Okay, bye bye.", "Bye-bye, Jarvis.", "Okay thanks, stand by.", "Strand by.", "Goodbye.", "You can go to sleep now.", "Alright, that's all for now.", "Stand by, don't listen to me.", "Don't listen to me.", "Jarvis, stop listening to me."} {
		r := &room{sentences: []string{"Jarvis, open notepad.", words, "Hello everyone."}}
		r.speak(t)
		expectAsked(t, r, "open notepad.")
	}
}

func TestAGoodbyeIsAnsweredButStopIsObeyedInSilence(t *testing.T) {
	for words, last := range map[string]string{"Bye bye.": "Standing by.", "Stand by.": "Standing by.", "Stop.": "Done."} {
		r := &room{sentences: []string{"Jarvis, open notepad.", words, "Hello everyone."}}
		r.speak(t)
		expectAsked(t, r, "open notepad.")
		if r.said[len(r.said)-1] != last {
			t.Errorf("after %q it said %q", words, r.said)
		}
	}
}

func TestARequestThatOnlyStartsLikeADismissalIsAnswered(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, stop the music.", "Cancel my alarm."}}
	r.speak(t)
	expectAsked(t, r, "stop the music.", "Cancel my alarm.")
}

func TestItsOwnVoiceIsNoRequestAfterItWasCutOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &room{sentences: []string{"Jarvis, what is open?", "Another for the guard in plant.", "Another for the guard in plant."}}
		conversation := r.conversation()
		conversation.hear(t.Context(), []float32{0}, nil)
		conversation.cutOff = cutOffAt(longAnswer, 0.68)
		conversation.hear(t.Context(), []float32{1}, nil)
		expectAsked(t, r, "what is open?")
		conversation.hear(t.Context(), []float32{2}, nil)
		expectAsked(t, r, "what is open?", "Another for the guard in plant.")
	})
}

func TestTalkingOverJarvisStopsItAndIsHeard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &room{sentences: []string{"Jarvis, tell me a story."}, speaks: LongerPauses(speechLike(1, 8), testRate)}
		conversation, started := r.conversation(), time.Now()
		sound := make(chan []float32, 1000)
		go func() {
			defer close(sound)
			for chunk := range slices.Chunk(overlap(echoOf(r.speaks, 0.3), userTalking(2), 4), testRate/10) {
				time.Sleep(100 * time.Millisecond)
				sound <- chunk
			}
		}()
		defer func() {
			for range sound {
			}
		}()
		conversation.hear(t.Context(), []float32{0}, sound)
		if took := time.Since(started); took < 4*time.Second || took > 6*time.Second {
			t.Errorf("Jarvis stopped after %s", took)
		}
		if r.reheard != spokenOverChunks || !conversation.isAwake() {
			t.Errorf("heard %d moments again, awake: %t", r.reheard, conversation.isAwake())
		}
	})
}

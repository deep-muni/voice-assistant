package voice

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// newsDuring returns what is said when news arrives before a chunk of silence.
func newsDuring(t *testing.T, r *room, prepare func(*Conversation)) *Conversation {
	t.Helper()
	news := make(chan func(context.Context) string, 1)
	news <- func(context.Context) string { return "The review is finished." }
	conversation := r.conversation()
	conversation.News = news
	prepare(conversation)
	sound := make(chan []float32, 1)
	sound <- []float32{0, 0}
	close(sound)
	conversation.Hold(t.Context(), sound)
	return conversation
}

func TestNewsIsToldWithoutBeingAsked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &room{}
		conversation := newsDuring(t, r, func(*Conversation) {})
		if !slices.Equal(r.said, []string{"The review is finished."}) {
			t.Errorf("said %q", r.said)
		}
		if conversation.isAwake() {
			t.Error("news in standby made it listen")
		}
	})
}

func TestNewsWaitsWhileItWouldDisturb(t *testing.T) {
	for why, prepare := range map[string]func(*room, *Conversation){
		"someone talks":      func(r *room, _ *Conversation) { r.speaking = true },
		"there is a call":    func(r *room, _ *Conversation) { r.inCall = true },
		"a question is open": func(_ *room, c *Conversation) { c.asksUntil = time.Now().Add(time.Minute) },
	} {
		t.Run(why, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := &room{}
				conversation := newsDuring(t, r, func(c *Conversation) { prepare(r, c) })
				if len(r.said) > 0 || len(conversation.News) != 1 {
					t.Errorf("said %q", r.said)
				}
			})
		})
	}
}

// withNews holds a conversation in which a timer is up. The steps change what the microphone hears.
func (r *room) withNews(t *testing.T, steps func(hears func(isTalking bool, chunk ...float32))) {
	synctest.Test(t, func(t *testing.T) {
		news, sound := make(chan func(context.Context) string, 1), make(chan []float32)
		news <- func(context.Context) string { return "Your timer is up." }
		conversation := r.conversation()
		conversation.News = news
		go func() {
			defer close(sound)
			steps(func(isTalking bool, chunk ...float32) {
				synctest.Wait()
				r.speaking = isTalking
				sound <- chunk
				time.Sleep(100 * time.Millisecond)
			})
			time.Sleep(time.Minute)
		}()
		conversation.Hold(t.Context(), sound)
	})
}

func TestNewsWaitsForSomeoneWhoBeginsToTalkBeforeItIsSaid(t *testing.T) {
	r := &room{sentences: []string{"Jarvis, open notepad."}, prepares: time.Second}
	r.withNews(t, func(hears func(isTalking bool, chunk ...float32)) {
		hears(false, 0, 0)
		hears(true, 0, 0)
		hears(true, 0, 0)
		hears(false, 0)
		time.Sleep(5 * time.Second)
		hears(false, 0, 0)
	})
	expectAsked(t, r, "open notepad.")
	if !slices.Equal(r.said, []string{"Done.", "Your timer is up."}) {
		t.Errorf("said %q", r.said)
	}
}

func TestNewsDoesNotWaitForEver(t *testing.T) {
	r := &room{prepares: time.Second}
	r.withNews(t, func(hears func(isTalking bool, chunk ...float32)) {
		for range mostTimesHeld + 1 {
			hears(false, 0, 0)
			hears(true, 0, 0)
			time.Sleep(2 * time.Second)
		}
	})
	if !slices.Equal(r.said, []string{"Your timer is up."}) {
		t.Errorf("said %q", r.said)
	}
}

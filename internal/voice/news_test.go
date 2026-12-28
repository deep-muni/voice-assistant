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

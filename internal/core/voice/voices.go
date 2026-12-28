package voice

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const (
	onlineRest  = time.Minute
	mostKept    = 50
	longestKept = 60
)

// Speech is a sound with Rate samples a second.
type Speech struct {
	Sound []float32
	Rate  int
}

// Voice reads a text aloud.
type Voice interface {
	Speak(ctx context.Context, text string) (Speech, error)
}

// Voices speaks with the online voice, and with the one on this computer while the other fails.
type Voices struct {
	online, local Voice

	mu        sync.Mutex
	restUntil time.Time
	kept      map[string]Speech
}

// NewVoices takes nil for online when only the voice on this computer may be used.
func NewVoices(online, local Voice) *Voices {
	return &Voices{online: online, local: local, kept: map[string]Speech{}}
}

// Speak keeps short sentences in memory, because Jarvis says the same ones often.
func (v *Voices) Speak(ctx context.Context, text string) (Speech, error) {
	if ready, found := v.ready(text); found {
		return ready, nil
	}
	if v.online == nil || v.rests() {
		return v.local.Speak(ctx, text)
	}
	spoken, err := v.online.Speak(ctx, text)
	if ctx.Err() != nil {
		return Speech{}, ctx.Err()
	}
	if err != nil {
		slog.Warn("the online voice failed", "error", err)
		v.rest()
		return v.local.Speak(ctx, text)
	}
	v.keep(text, spoken)
	return spoken, nil
}

func (v *Voices) ready(text string) (Speech, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	speech, found := v.kept[text]
	return speech, found
}

func (v *Voices) keep(text string, spoken Speech) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.kept) < mostKept && len(text) <= longestKept {
		v.kept[text] = spoken
	}
}

// rest keeps the voice from changing with every sentence while the internet is slow.
func (v *Voices) rest() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.restUntil = time.Now().Add(onlineRest)
}

func (v *Voices) rests() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return time.Now().Before(v.restUntil)
}

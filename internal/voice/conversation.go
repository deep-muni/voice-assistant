// Package voice holds a spoken conversation: it wakes on its name, listens, answers and goes quiet again.
package voice

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Greeting answers its name when nothing else was said.
const Greeting = "Yes?"

// Attention is how much Jarvis is listening.
type Attention string

const (
	// Asleep waits for its name and forgets everything else.
	Asleep Attention = "asleep"
	// Awake takes everything it hears as a request.
	Awake Attention = "awake"
	// Paused hears nothing, because another app uses the microphone.
	Paused Attention = "paused"
)

// Ears turn sound into words. They return a sentence once it is finished.
type Ears interface {
	Hear(sound []float32) (sentence string, finished bool)
	Forget()
}

type Mouth interface {
	Say(ctx context.Context, text string) error
}

type Conversation struct {
	Name string
	// StaysAwake is how long it keeps listening without its name after an answer.
	StaysAwake time.Duration
	Ears       Ears
	Mouth      Mouth
	// Answer returns what to say. Nothing is said when it is empty.
	Answer func(ctx context.Context, request string) string
	// InCall reports whether another app uses the microphone. Nothing is listened to meanwhile.
	InCall func() bool
	// Attends is told whenever the attention changes.
	Attends func(Attention)

	last Attention

	mu         sync.Mutex
	awakeUntil time.Time
	stopTurn   context.CancelFunc
}

// Hold listens until the sound ends or ctx is cancelled.
func (c *Conversation) Hold(ctx context.Context, sound <-chan []float32) {
	for {
		select {
		case <-ctx.Done():
			return
		case chunk, open := <-sound:
			if !open {
				return
			}
			if c.hear(ctx, chunk) {
				c.ignoreOwnVoice(sound)
			}
		}
	}
}

// Wake makes it listen without its name.
func (c *Conversation) Wake() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.awakeUntil = time.Now().Add(c.StaysAwake)
}

// Quiet stops it at once, whatever it is doing or saying, until its name is heard again.
func (c *Conversation) Quiet() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.awakeUntil = time.Time{}
	if c.stopTurn != nil {
		c.stopTurn()
	}
}

// hear reports whether it answered, which takes a while.
func (c *Conversation) hear(ctx context.Context, chunk []float32) (answered bool) {
	if c.InCall() {
		c.Quiet()
		c.Ears.Forget()
		c.attend(Paused)
		return false
	}
	if c.isAwake() {
		c.attend(Awake)
	} else {
		c.attend(Asleep)
	}
	sentence, finished := c.Ears.Hear(chunk)
	return finished && c.respond(ctx, sentence)
}

func (c *Conversation) attend(now Attention) {
	if now != c.last {
		c.last = now
		slog.Info("attention", "now", now)
		c.Attends(now)
	}
}

func (c *Conversation) isAwake() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Before(c.awakeUntil)
}

// respond answers what is meant for Jarvis. What others say is not kept.
func (c *Conversation) respond(ctx context.Context, sentence string) bool {
	request, isAddressed := addressed(sentence, c.Name)
	if sentence == "" {
		return false
	}
	if !isAddressed && !c.isAwake() {
		slog.Info("ignored a sentence that did not start with its name")
		return false
	}
	turn, end := c.startTurn(ctx)
	defer end()
	answer := Greeting
	if request != "" {
		answer = c.Answer(turn, request)
	}
	if answer != "" && turn.Err() == nil {
		c.say(turn, answer)
	}
	if turn.Err() == nil {
		c.Wake()
	}
	return true
}

func (c *Conversation) startTurn(ctx context.Context) (context.Context, context.CancelFunc) {
	turn, end := context.WithCancel(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopTurn = end
	return turn, end
}

func (c *Conversation) say(ctx context.Context, text string) {
	if err := c.Mouth.Say(ctx, text); err != nil && ctx.Err() == nil {
		slog.Error("could not speak", "error", err)
	}
}

// ignoreOwnVoice drops what came in while Jarvis was busy or speaking.
func (c *Conversation) ignoreOwnVoice(sound <-chan []float32) {
	c.Ears.Forget()
	for {
		select {
		case _, open := <-sound:
			if !open {
				return
			}
		default:
			return
		}
	}
}

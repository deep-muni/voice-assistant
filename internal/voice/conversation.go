// Package voice holds a spoken conversation: it wakes on its name, listens, answers and goes quiet again.
package voice

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// spokenOverChunks are kept, because an interruption is noticed a moment after it starts.
const spokenOverChunks = 4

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
	// Speaking reports whether someone is in the middle of a sentence.
	Speaking() bool
	Forget()
}

type Mouth interface {
	// Say returns when all was said. It passes the sound to starts just before it plays.
	Say(ctx context.Context, text string, starts func(sound []float32, rate int)) error
}

type Conversation struct {
	Name string
	// Greeting answers its name when nothing else was said.
	Greeting string
	// StaysAwake is how long it keeps listening without its name after an answer.
	StaysAwake time.Duration
	Ears       Ears
	// HearingRate is how many samples a second the sound has.
	HearingRate int
	Mouth       Mouth
	// Answer returns what to say, if anything, and whether it did what was asked.
	Answer func(ctx context.Context, request string) (answer string, worked bool)
	// InCall reports whether another app uses the microphone. Nothing is listened to meanwhile.
	InCall func() bool
	// Attends is told whenever the attention changes.
	Attends func(Attention)

	last     Attention
	speaking bool

	mu         sync.Mutex
	awakeUntil time.Time
	// startedInTime means that the sentence being spoken began while Jarvis was awake.
	startedInTime bool
	// isExpecting means that Jarvis was called and now waits for the request.
	isExpecting bool
	stopTurn    context.CancelFunc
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
			c.hear(ctx, chunk, sound)
		}
	}
}

// Wake makes it wait for a request without its name.
func (c *Conversation) Wake() { c.stayAwake(true) }

func (c *Conversation) stayAwake(isExpecting bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.awakeUntil, c.isExpecting = time.Now().Add(c.StaysAwake), isExpecting
}

// Quiet stops it at once, whatever it is doing or saying, until its name is heard again.
func (c *Conversation) Quiet() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.awakeUntil, c.startedInTime, c.isExpecting = time.Time{}, false, false
	if c.stopTurn != nil {
		c.stopTurn()
	}
}

// hear answers when the chunk ends a request. That takes a while, in which more sound comes in.
func (c *Conversation) hear(ctx context.Context, chunk []float32, sound <-chan []float32) {
	if c.InCall() {
		c.Quiet()
		c.Ears.Forget()
		c.attend(Paused)
		return
	}
	if c.isAwake() {
		c.attend(Awake)
	} else {
		c.attend(Asleep)
	}
	sentence, finished := c.Ears.Hear(chunk)
	c.noticeSpeaking(c.Ears.Speaking())
	if finished {
		c.respond(ctx, sentence, sound)
		c.noticeSpeaking(false)
	}
}

// noticeSpeaking lets a sentence that began in time be finished, however long it is.
func (c *Conversation) noticeSpeaking(speaking bool) {
	begins := speaking && !c.speaking
	c.speaking = speaking
	if !begins {
		return
	}
	isInTime := c.isAwake()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.startedInTime = isInTime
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
	return time.Now().Before(c.awakeUntil) || c.startedInTime
}

// respond answers what is meant for Jarvis. What others say is not kept.
func (c *Conversation) respond(ctx context.Context, sentence string, sound <-chan []float32) {
	request, isAddressed := addressed(sentence, c.Name)
	if sentence == "" || !isAddressed && c.isAwake() && isNoRequest(sentence) {
		return
	}
	if !isAddressed && !c.isAwake() {
		slog.Info("ignored a sentence that did not start with its name")
		return
	}
	if isDismissal(request) {
		c.Quiet()
		return
	}
	isMeant := c.isExpected() || isAddressed
	turn, end := c.startTurn(ctx)
	defer end()
	answer, worked := c.Greeting, true
	if request != "" {
		answer, worked = c.Answer(turn, request)
	}
	if !worked && !isMeant {
		slog.Info("kept quiet about something said without its name")
		c.ignoreOwnVoice(nil, sound)
		return
	}
	var spokenOver [][]float32
	if answer != "" && turn.Err() == nil {
		spokenOver = c.say(turn, answer, sound)
	}
	c.ignoreOwnVoice(spokenOver, sound)
	if turn.Err() == nil {
		c.stayAwake(request == "")
	}
}

// isExpected reports once whether Jarvis was waiting for this sentence.
func (c *Conversation) isExpected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	was := c.isExpecting
	c.isExpecting, c.startedInTime = false, false
	return was
}

func (c *Conversation) startTurn(ctx context.Context) (context.Context, context.CancelFunc) {
	turn, end := context.WithCancel(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopTurn = end
	return turn, end
}

// say stops when someone talks over it, and returns the last moments of that.
func (c *Conversation) say(ctx context.Context, text string, sound <-chan []float32) (spokenOver [][]float32) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	starts, said := make(chan *interruption, 1), make(chan error, 1)
	go func() {
		said <- c.Mouth.Say(ctx, text, func(own []float32, rate int) { starts <- newInterruption(own, rate, c.HearingRate) })
	}()
	var talking *interruption
	var recent [][]float32
	for {
		select {
		case err := <-said:
			if err != nil && ctx.Err() == nil {
				slog.Error("could not speak", "error", err)
			}
			return nil
		case talking = <-starts:
			recent = nil
		case chunk, open := <-sound:
			if !open {
				sound = nil
				continue
			}
			if talking == nil || c.InCall() {
				continue
			}
			recent = append(recent, chunk)
			recent = recent[max(0, len(recent)-spokenOverChunks):]
			if talking.hears(chunk) {
				slog.Info("interrupted")
				stop()
				<-said
				return recent
			}
		}
	}
}

// ignoreOwnVoice drops what came in while Jarvis was busy or speaking, except what someone said over it.
func (c *Conversation) ignoreOwnVoice(spokenOver [][]float32, sound <-chan []float32) {
	c.Ears.Forget()
	if len(spokenOver) > 0 {
		for _, chunk := range spokenOver {
			c.Ears.Hear(chunk)
		}
		return
	}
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

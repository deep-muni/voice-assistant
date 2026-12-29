// Package voice holds a spoken conversation: it wakes on its name, listens, answers and goes quiet again.
package voice

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/consent"
)

// spokenOverChunks are kept, because an interruption is noticed a moment after it starts.
const spokenOverChunks = 4

// mostTimesHeld is how often news gives way to someone who begins to talk, so that it is told at last where people talk on.
const mostTimesHeld = 3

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

// Speakers know what this computer played up to now, Jarvis included.
type Speakers interface {
	// Words are what was said in it.
	Words(ctx context.Context, last time.Duration) string
	// Played reports whether there was any sound.
	Played(ctx context.Context, last time.Duration) bool
}

// Reply is what to say to a request, if anything.
type Reply struct {
	Text string
	// Unclear means that nothing to do was found in the request, so perhaps it was not meant for Jarvis.
	Unclear bool
	// Asks means that the text is a question that waits for a yes or a no.
	Asks bool
	// Rests means that the user wants to be left alone until they call.
	Rests bool
}

type Conversation struct {
	Name string
	// Greeting answers its name when nothing else was said.
	Greeting string
	// Farewell answers a goodbye, before it waits for its name again.
	Farewell string
	// StaysAwake is how long it keeps listening without its name after an answer.
	StaysAwake time.Duration
	Ears       Ears
	// HearingRate is how many samples a second the sound has.
	HearingRate int
	Mouth       Mouth
	Answer      func(ctx context.Context, request string) Reply
	// InCall reports whether another app uses the microphone. Nothing is listened to meanwhile.
	InCall func() bool
	// Speakers tell what this computer played, so that a video is not taken for the user. Without them, nobody can tell.
	Speakers Speakers
	// News are things to tell without being asked, once nobody is talking. Each is worded when its moment has come.
	News <-chan func(ctx context.Context) string
	// Attends is told whenever the attention changes.
	Attends func(Attention)

	last     Attention
	speaking bool
	// beganAt is when the sentence being spoken began, and saidAt when Jarvis last stopped speaking.
	beganAt, saidAt time.Time
	// cutOff is what Jarvis was saying when someone last talked over it.
	cutOff ownWords
	// held is news that waits because someone began to talk just before it was said, which happened timesHeld times.
	held      func(ctx context.Context) string
	timesHeld int

	mu         sync.Mutex
	awakeUntil time.Time
	// startedInTime means that the sentence being spoken began while Jarvis was awake.
	startedInTime bool
	// isExpecting means that Jarvis was called and now waits for the request.
	isExpecting bool
	// asksUntil is how long a yes or a no is waited for.
	asksUntil time.Time
	stopTurn  context.CancelFunc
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
			c.tellNews(ctx, sound)
		}
	}
}

// tellNews leaves the attention as it is, so that others who talk on are not taken for the user.
func (c *Conversation) tellNews(ctx context.Context, sound <-chan []float32) {
	if c.speaking || c.isAsking() || c.InCall() {
		return
	}
	tell := c.held
	if tell == nil {
		select {
		case tell = <-c.News:
		default:
			return
		}
	}
	c.held = nil
	wasAwake := c.isAwake()
	turn, end := c.startTurn(ctx)
	defer end()
	if text := tell(turn); text != "" && turn.Err() == nil {
		mayWait := c.timesHeld < mostTimesHeld
		spokenOver, gaveWay := c.sayUnless(turn, text, sound, func(chunk []float32) bool { return mayWait && c.someoneBegins(chunk) })
		if gaveWay {
			c.held = func(context.Context) string { return text }
			c.timesHeld++
			return
		}
		c.timesHeld = 0
		c.ignoreOwnVoice(spokenOver, sound)
	}
	if wasAwake && turn.Err() == nil {
		c.stayAwake(false)
	}
}

// someoneBegins goes on listening before anything is said.
func (c *Conversation) someoneBegins(chunk []float32) bool {
	c.Ears.Hear(chunk)
	c.noticeSpeaking(c.Ears.Speaking())
	return c.speaking
}

// Wake makes it wait for a request without its name.
func (c *Conversation) Wake() { c.stayAwake(true) }

func (c *Conversation) stayAwake(isExpecting bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.awakeUntil, c.isExpecting = time.Now().Add(c.StaysAwake), isExpecting
}

// Settled means that the question was answered in another way than by voice.
func (c *Conversation) Settled() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asksUntil = time.Time{}
}

func (c *Conversation) waitForAnswer() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asksUntil = time.Now().Add(consent.Patience)
	c.awakeUntil, c.isExpecting = c.asksUntil, true
}

func (c *Conversation) isAsking() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Before(c.asksUntil)
}

// Quiet stops it at once, whatever it is doing or saying, until its name is heard again.
func (c *Conversation) Quiet() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.awakeUntil, c.asksUntil, c.startedInTime, c.isExpecting = time.Time{}, time.Time{}, false, false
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
	c.beganAt = time.Now()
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
	if sentence != "" {
		own := c.cutOff
		c.cutOff = ownWords{}
		if !isAddressed && own.isEchoedBy(sentence) {
			slog.Info("ignored its own voice")
			return
		}
		if (isAddressed || c.isAwake()) && c.isFromSpeakers(ctx, sentence) {
			slog.Info("ignored what this computer played")
			return
		}
	}
	if c.isAsking() {
		isDecision := consent.IsYes(request) || consent.IsNo(request) || isDismissal(request)
		if !isAddressed && !isDecision {
			slog.Info("ignored a sentence while waiting for a yes or a no")
			return
		}
		if isDismissal(request) {
			c.Answer(ctx, "no")
		}
		c.Settled()
	} else if sentence == "" || !isAddressed && c.isAwake() && isNoRequest(sentence) {
		return
	}
	if !isAddressed && !c.isAwake() {
		slog.Info("ignored a sentence that did not start with its name")
		return
	}
	if isDismissal(request) {
		c.leave(ctx, request, sound)
		return
	}
	isMeant := c.isExpected() || isAddressed
	c.attend(Awake)
	turn, end := c.startTurn(ctx)
	defer end()
	reply := Reply{Text: c.Greeting}
	if request != "" {
		reply = c.Answer(turn, request)
	}
	if reply.Unclear && !isMeant {
		slog.Info("kept quiet about something said without its name")
		c.ignoreOwnVoice(nil, sound)
		return
	}
	var spokenOver [][]float32
	if reply.Text != "" && turn.Err() == nil {
		spokenOver = c.say(turn, reply.Text, sound)
	}
	c.ignoreOwnVoice(spokenOver, sound)
	switch {
	case turn.Err() != nil:
	case reply.Asks:
		c.waitForAnswer()
	case reply.Rests:
		c.Quiet()
	default:
		c.stayAwake(request == "")
	}
}

// leave ends the conversation until its name is heard again.
func (c *Conversation) leave(ctx context.Context, request string, sound <-chan []float32) {
	if isFarewell(request) && c.Farewell != "" {
		turn, end := c.startTurn(ctx)
		defer end()
		c.ignoreOwnVoice(c.say(turn, c.Farewell, sound), sound)
	}
	c.Quiet()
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
	spokenOver, _ = c.sayUnless(ctx, text, sound, func([]float32) bool { return false })
	return spokenOver
}

// sayUnless leaves it unsaid when isTooLate finds a reason in the sound that comes in while the voice is prepared.
func (c *Conversation) sayUnless(ctx context.Context, text string, sound <-chan []float32, isTooLate func(chunk []float32) bool) (spokenOver [][]float32, isUnsaid bool) {
	// Something else that plays would sound like someone who talks over Jarvis.
	isAlone := !c.isSomethingPlaying(ctx)
	defer func() {
		if !isUnsaid {
			c.saidAt = time.Now()
		}
	}()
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
			return nil, false
		case talking = <-starts:
			recent = nil
		case chunk, open := <-sound:
			if !open {
				sound = nil
				continue
			}
			if !isAlone || c.InCall() {
				continue
			}
			if talking == nil {
				if isTooLate(chunk) {
					slog.Info("news waits for someone who talks")
					stop()
					<-said
					return nil, true
				}
				continue
			}
			recent = append(recent, chunk)
			recent = recent[max(0, len(recent)-spokenOverChunks):]
			if talking.hears(chunk) {
				slog.Info("interrupted")
				c.cutOff = cutOffAt(text, talking.share())
				stop()
				<-said
				return recent, false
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

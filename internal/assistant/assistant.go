// Package assistant decides who handles a request: a plain command, or an AI model when wording alone is not enough.
package assistant

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/deep-muni/voice-assistant/internal/commands"
	"github.com/deep-muni/voice-assistant/internal/desktop"
	"github.com/deep-muni/voice-assistant/internal/models"
)

const (
	mostRemembered = 10
	mostSteps      = 5

	cannotDoIt    = "Sorry, I can't do that yet."
	cannotFindIt  = "Sorry, I couldn't find that on this computer."
	somethingWent = "Sorry, that didn't work. "
)

// Doer carries out commands on the screen.
type Doer interface {
	Do(ctx context.Context, command commands.Command) (string, error)
}

type Assistant struct {
	desktop      Doer
	model        models.Model
	now          func() time.Time
	callsYou     string
	conversation []models.Message
}

// New takes how to address the user, such as "sir", or nothing.
func New(desktop Doer, model models.Model, now func() time.Time, callsYou string) *Assistant {
	return &Assistant{desktop: desktop, model: model, now: now, callsYou: callsYou}
}

// Reply is what to say, and whether everything asked for was done.
type Reply struct {
	Text   string
	Worked bool
}

// Answer handles one request.
func (a *Assistant) Answer(ctx context.Context, request string) Reply {
	a.remember(models.User, request)
	reply := a.handle(ctx, request)
	a.remember(models.Assistant, reply.Text)
	return reply
}

// GetReady lets the model load and read its instructions, so the first request does not wait for that.
func (a *Assistant) GetReady(ctx context.Context) {
	greeting := []models.Message{{From: models.User, Text: "Hello"}}
	if _, err := a.model.Ask(ctx, models.Question{Instructions: a.instructions(), Examples: a.examples(), Conversation: greeting, Tools: tools()}); err != nil {
		slog.Warn("the AI model is not ready", "error", err)
	}
}

func (a *Assistant) handle(ctx context.Context, request string) Reply {
	understood, certain := commands.Understand(request)
	if !certain {
		return a.askModel(ctx, cannotDoIt)
	}
	var said []string
	for _, command := range understood {
		result, err := a.do(ctx, command)
		if errors.Is(err, desktop.ErrUnknownName) && len(said) == 0 {
			return a.askModel(ctx, cannotFindIt)
		}
		if err != nil {
			return a.reply(append(said, explain(err)), false)
		}
		said = append(said, result)
	}
	return a.reply(said, true)
}

func (a *Assistant) reply(said []string, worked bool) Reply {
	return Reply{Text: Address(strings.Join(said, " "), a.callsYou), Worked: worked}
}

// Address ends a text with how the user is addressed.
func Address(text, callsYou string) string {
	if callsYou == "" || text == "" {
		return text
	}
	words := strings.TrimRight(text, ".?!")
	return words + ", " + callsYou + text[len(words):]
}

func (a *Assistant) do(ctx context.Context, command commands.Command) (string, error) {
	switch command.Kind {
	case commands.TellTime:
		return "It's " + a.now().Format("3:04 PM") + ".", nil
	case commands.TellDate:
		return "It's " + a.now().Format("Monday, 2 January") + ".", nil
	default:
		return a.desktop.Do(ctx, command)
	}
}

// askModel lets the model take one step after another, telling it how each went, until it has no more to ask for.
// Without a model, it answers with otherwise.
func (a *Assistant) askModel(ctx context.Context, otherwise string) Reply {
	conversation := slices.Clone(a.conversation)
	var done steps
	for len(done.calls) < mostSteps {
		answer, err := a.model.Ask(ctx, models.Question{Instructions: a.instructions(), Examples: a.examples(), Conversation: conversation, Tools: tools()})
		if err != nil {
			slog.Error("no answer to a request", "steps", len(done.calls), "error", err)
			return a.reply(append(done.said, otherwise), false)
		}
		if len(answer.Calls) == 0 && len(done.calls) == 0 {
			return Reply{Text: answer.Text, Worked: true}
		}
		if len(answer.Calls) == 0 || done.include(answer.Calls[0]) {
			return a.reply(done.said, true)
		}
		conversation = append(conversation, models.Message{From: models.Assistant, Text: answer.Text, Calls: answer.Calls})
		for _, call := range answer.Calls[:min(len(answer.Calls), mostSteps-len(done.calls))] {
			result, err := a.carryOut(ctx, call)
			if err != nil {
				return a.reply(append(done.said, explain(err)), false)
			}
			done.add(call, result)
			conversation = append(conversation, models.Message{From: models.Computer, Text: result, CallID: call.ID})
		}
	}
	return a.reply(done.said, true)
}

func (a *Assistant) carryOut(ctx context.Context, call models.Call) (string, error) {
	command, err := commandFor(call)
	if err != nil {
		return "", err
	}
	return a.desktop.Do(ctx, command)
}

// steps are the calls carried out for one request. What is said about them comes from the computer, not from the model.
type steps struct {
	calls []models.Call
	said  []string
}

func (s *steps) add(call models.Call, result string) {
	s.calls = append(s.calls, call)
	s.said = append(s.said, result)
}

// include spots a small model that asks for the same step again because it did not notice it was done.
func (s *steps) include(call models.Call) bool {
	return slices.ContainsFunc(s.calls, func(earlier models.Call) bool {
		return earlier.Tool == call.Tool && string(earlier.Arguments) == string(call.Arguments)
	})
}

func explain(err error) string {
	var whichOne desktop.WhichOneError
	if errors.As(err, &whichOne) {
		return whichOne.Error()
	}
	if errors.Is(err, desktop.ErrUnknownName) {
		return cannotFindIt
	}
	slog.Error("a step failed", "error", err)
	if errors.Is(err, errMadeUp) {
		return cannotDoIt
	}
	return somethingWent + err.Error()
}

func (a *Assistant) remember(from models.Speaker, text string) {
	a.conversation = append(a.conversation, models.Message{From: from, Text: text})
	if extra := len(a.conversation) - mostRemembered; extra > 0 {
		a.conversation = a.conversation[extra:]
	}
}

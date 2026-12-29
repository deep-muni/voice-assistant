package assistant

import (
	"errors"
	"log/slog"

	"github.com/deep-muni/voice-assistant/internal/core/commands"
	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// mostFailures is how often the model may try another way for one request.
const mostFailures = 3

// whatToTry tells the model why a step failed. It is empty when another way would not work either, such as when the
// computer can't be reached.
func whatToTry(err error) string {
	if whichOne, isUnclear := errors.AsType[commands.WhichOneError](err); isUnclear {
		return "Nothing was done, because several fit that name: " + commands.Listed(whichOne.Apps) + ". Use the full name of the one the user means, or ask them which one when you can't tell."
	}
	if explained, isExplained := errors.AsType[commands.Explained](err); isExplained {
		return "That did not work: " + explained.Error()
	}
	switch {
	case errors.Is(err, commands.ErrUnknownName):
		return "Nothing was done: " + err.Error() + ". Try the usual name of the app, a web page or another tool. Don't open something else in its place without saying so."
	case errors.Is(err, tools.ErrMadeUp):
		return "Nothing was done: " + err.Error() + ". Look at what the tool needs."
	default:
		return ""
	}
}

// recover lets the model go on after a failed step, and reports whether it can.
func (s *steps) recover(call models.Call, err error) bool {
	told := whatToTry(err)
	if told == "" || s.failures >= mostFailures {
		return false
	}
	slog.Warn("a step failed, so another way is tried", "tool", call.Tool, "error", err)
	s.failures++
	s.calls = append(s.calls, call)
	s.isLooking, s.hasFailed, s.why = false, true, explain(err)
	s.report(call, told+" Then do the rest of the request.")
	// What was asked for along with it may have needed it.
	for _, skipped := range s.next[1:] {
		s.report(skipped, "Not done yet, because the step before it failed.")
	}
	s.next = nil
	return true
}

func (s *steps) report(call models.Call, told string) {
	s.conversation = append(s.conversation, models.Message{From: models.Computer, Text: told, CallID: call.ID})
}

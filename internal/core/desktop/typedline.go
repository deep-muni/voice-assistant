package desktop

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

const (
	terminalKind = "terminal"
	// shortAnswer is how many letters may already be an answer to a question of a program, without the Enter key.
	shortAnswer = 2
)

var (
	errClicksInTerminal = errors.New("clicking and drawing in terminals is not allowed; use type_text and press_keys there")
	errNotALine         = errors.New("type one line at a time in a terminal, without special characters")
	errAsksPassword     = errors.New("the terminal asks for a password, which only the user types")

	// movingKeys neither run nor end anything in a terminal.
	movingKeys = []string{"left", "right", "up", "down", "home", "end", "backspace", "tab", "pageup", "pagedown"}
	// emptyPrompt is the end of a line where a shell waits for a command and nothing is typed yet.
	emptyPrompt  = regexp.MustCompile(`[$#%>❯➜λ]$`)
	asksPassword = regexp.MustCompile(`(?i)(?:password|passphrase|passcode|\bpin\b|token|secret)[^:]*:$`)
)

// isInTerminal reports whether what is typed there goes to a terminal, also when that is a part of another app.
func (h *Hands) isInTerminal(element Element) bool {
	if isOneOf(h.window, terminals) || element.Kind == terminalKind {
		return true
	}
	return element.Number == 0 && slices.ContainsFunc(h.elements, isFocusedTerminal)
}

func isFocusedTerminal(element Element) bool {
	return element.Kind == terminalKind && strings.Contains(element.State, "focused")
}

// isInTerminalNow reads a terminal again, because the user and its programs change it between two steps.
func (h *Hands) isInTerminalNow(ctx context.Context, element Element) (bool, error) {
	if !h.isInTerminal(element) {
		return false, nil
	}
	if _, err := h.look(ctx); err != nil {
		return false, err
	}
	return h.isInTerminal(element), nil
}

// typedLine is what was typed in a terminal since the last Enter or other key.
type typedLine struct {
	text string
	// isAll means that nothing else stood in that line before.
	isAll bool
}

// promptLine is the last line in the terminal, as it was read last.
func (h *Hands) promptLine(element Element) string {
	shown := slices.IndexFunc(h.elements, func(other Element) bool {
		return element.Number != 0 && other.Number == element.Number && other.Kind == terminalKind
	})
	if shown < 0 {
		shown = slices.IndexFunc(h.elements, isFocusedTerminal)
	}
	if shown < 0 {
		shown = slices.IndexFunc(h.elements, func(other Element) bool { return other.Kind == terminalKind })
	}
	if shown < 0 {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(h.elements[shown].Value), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// beforeTypingALine asks when a line will run and does more than read. Without a line break at its end, nothing runs yet.
// Next is the line as it is after typing.
func (h *Hands) beforeTypingALine(element Element, text string) (next typedLine, caution concern, err error) {
	typed, runs := strings.CutSuffix(text, "\n")
	if strings.ContainsFunc(typed, unicode.IsControl) {
		return next, concern{}, errNotALine
	}
	prompt := h.promptLine(element)
	if asksPassword.MatchString(prompt) {
		return next, concern{}, errAsksPassword
	}
	line := typedLine{h.line.text + typed, h.line.isAll}
	if h.line.text == "" {
		line.isAll = emptyPrompt.MatchString(prompt)
	}
	if runs {
		caution, err = h.beforeRunning(line)
		return typedLine{}, caution, err
	}
	if !line.isAll && len([]rune(typed)) <= shortAnswer {
		return line, h.inTerminal("Shall I type “"+typed+"” in the terminal?", typed), nil
	}
	return line, concern{}, nil
}

// beforeRunning is about a line that is typed completely. It is only certain to be all of the line when it began at an
// empty prompt.
func (h *Hands) beforeRunning(line typedLine) (concern, error) {
	question, onlyReads, err := tools.ToRun("run “"+line.text+"” in the terminal", line.text)
	if err != nil || onlyReads && line.isAll {
		return concern{}, err
	}
	return h.inTerminal(question.Question, line.text), nil
}

func (h *Hands) beforeKeyInTerminal(keys string) (concern, error) {
	switch {
	case slices.Contains(movingKeys, keys):
		return concern{}, nil
	case keys == "enter" && h.line.text != "":
		return h.beforeRunning(h.line)
	case keys == "enter":
		prompt := h.promptLine(Element{})
		question, _, err := tools.ToRun("press Enter in the terminal", prompt)
		return h.inTerminal(question.Question, "Enter after: "+prompt), err
	default:
		return h.inTerminal("Shall I press "+strings.ReplaceAll(keys, "+", " ")+" in the terminal?", keys), nil
	}
}

// inTerminal leaves the title out, because programs in a terminal change it all the time.
func (h *Hands) inTerminal(question, exactly string) concern {
	return concern{&tools.NeedsYes{Question: question, Exactly: exactly + "\nin a terminal"}}
}

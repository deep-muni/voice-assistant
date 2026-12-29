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

	// editingKeys neither run nor end anything in a terminal.
	editingKeys = regexp.MustCompile(`^(?:(?:ctrl\+)?(?:left|right)|up|down|home|end|backspace|delete|space|tab|shift\+tab|pageup|pagedown|ctrl\+[aekluwy])$`)
	// prompt is where a shell waits for a command, whatever stands behind it.
	prompt = regexp.MustCompile(`(?:^|[\s~/\])a-zA-Z])[$#%>❯➜λ]+(?:\s|$)|\d[$#>](?:\s|$)`)
	// asksToGoOn is how a program asks whether it may do something, which can be serious.
	asksToGoOn   = regexp.MustCompile(`(?i)\?\W*$|[\[(]\s*y(?:es)?\s*/\s*n(?:o)?\b`)
	asksPassword = regexp.MustCompile(`(?i)(?:password|passphrase|passcode|\bpin\b|token|secret)[^:]*:$`)
)

// isInTerminal reports whether what is typed there goes to a terminal, also when that is a part of another app.
func (h *Hands) isInTerminal(element Element) bool {
	if h.window.Kind == Terminal || element.Kind == terminalKind {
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
	// ran is a whole command that was just entered at a prompt.
	ran string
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

// standing is what is written behind the prompt in the last line. It is not certain when something else than a shell waits.
func standing(shown string) (line string, isCertain bool) {
	found := prompt.FindStringIndex(shown)
	if found == nil || asksToGoOn.MatchString(shown) {
		return "", false
	}
	return strings.TrimSpace(shown[found[1]:]), true
}

// beforeTypingALine asks when a line will run and something serious can come of it. Without a line break at its end,
// nothing runs yet. Next is the line as it is after typing.
func (h *Hands) beforeTypingALine(element Element, text string) (next typedLine, caution concern, err error) {
	typed, runs := strings.CutSuffix(text, "\n")
	if strings.ContainsFunc(typed, unicode.IsControl) {
		return next, concern{}, errNotALine
	}
	shown := h.promptLine(element)
	if asksPassword.MatchString(shown) {
		return next, concern{}, errAsksPassword
	}
	line := typedLine{text: h.line.text + typed, isAll: h.line.isAll}
	before, isShell := standing(shown)
	if h.line.text == "" {
		line.isAll = isShell && before == ""
	}
	if runs {
		caution, err = h.beforeRunning(line, shown)
		if line.isAll {
			next.ran = line.text
		}
		return next, caution, err
	}
	if !line.isAll && !isShell && len([]rune(typed)) <= shortAnswer {
		return line, h.inTerminal("Shall I type “"+typed+"” in the terminal?", typed), nil
	}
	return line, concern{}, nil
}

// beforeRunning is about a line that is typed completely. When it did not begin at an empty prompt, what stands there is
// judged with it.
func (h *Hands) beforeRunning(line typedLine, shown string) (concern, error) {
	whole, isCertain := line.text, true
	if !line.isAll {
		var before string
		before, isCertain = standing(shown)
		whole = before + " " + line.text
	}
	purpose := "run “" + line.text + "” in the terminal"
	question, err := h.rules.ToRun(purpose, whole)
	if err != nil || question == nil && isCertain {
		return concern{}, err
	}
	if question == nil {
		return h.inTerminal("Shall I "+purpose+"?", line.text), nil
	}
	return h.inTerminal(question.Question, line.text), nil
}

func (h *Hands) beforeKeyInTerminal(keys string) (concern, error) {
	switch {
	case editingKeys.MatchString(keys):
		return concern{}, nil
	case keys == "enter" && h.line.text != "":
		return h.beforeRunning(h.line, h.promptLine(Element{}))
	case keys == "enter":
		return h.beforeEnter(h.promptLine(Element{}))
	default:
		return h.inTerminal("Shall I press "+strings.ReplaceAll(keys, "+", " ")+" in the terminal?", keys), nil
	}
}

// beforeEnter is about a line that somebody else typed.
func (h *Hands) beforeEnter(shown string) (concern, error) {
	const purpose = "press Enter in the terminal"
	line, isCertain := standing(shown)
	question, err := h.rules.ToRun(purpose, line)
	switch {
	case err != nil:
		return concern{}, err
	case question != nil:
		return h.inTerminal(question.Question, "Enter after: "+line), nil
	case !isCertain:
		return h.inTerminal("Shall I "+purpose+"?", "Enter after: "+shown), nil
	default:
		return concern{}, nil
	}
}

// inTerminal leaves the title out, because programs in a terminal change it all the time.
func (h *Hands) inTerminal(question, exactly string) concern {
	return concern{&tools.NeedsYes{Question: question, Exactly: exactly + "\nin a terminal"}}
}

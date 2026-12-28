package desktop

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

func terminal(shown string) *desk {
	return in("WindowsTerminal", "zsh", Element{Number: 1, Kind: terminalKind, Name: "zsh", Value: shown, State: "focused"})
}

// asks is the question of a step, or nothing when it was done or refused.
func asks(t *testing.T, err error) string {
	t.Helper()
	var question tools.NeedsYes
	var pointer *tools.NeedsYes
	switch {
	case errors.As(err, &question):
		return question.Question
	case errors.As(err, &pointer):
		return pointer.Question
	}
	return ""
}

func TestALineInATerminalRunsAtOnceOnlyWhenAllOfItReads(t *testing.T) {
	const prompt = "~/work\n❯"
	for name, test := range map[string]struct {
		shown, text string
		question    string
		typed       bool
	}{
		"looking up":                  {prompt, `ls -la\n`, "", true},
		"not entered yet":             {prompt, `npm install`, "", true},
		"changing":                    {prompt, `npm install\n`, "Shall I run “npm install” in the terminal?", false},
		"drastic":                     {prompt, `rm notes\n`, "Careful", false},
		"after what already stands":   {"~/work\n❯ sudo sh", ` cat\n`, "Shall I run", false},
		"answer to a program":         {"Delete everything? (y/n)", `y`, "Shall I type “y”", false},
		"entered answer":              {"Overwrite? [Y/n]", `yes\n`, "Shall I run", false},
		"terminal that tells nothing": {"", `ls\n`, "Shall I run", false},
	} {
		t.Run(name, func(t *testing.T) {
			on := terminal(test.shown)
			_, _, err := use(t, on, "type_text", `{"text":"`+test.text+`"}`)
			question := asks(t, err)
			if (question == "") != (test.question == "") || !strings.HasPrefix(question, test.question) || (len(on.typed) > 0) != test.typed {
				t.Errorf("asked %q (%v), typed %q", question, err, on.typed)
			}
		})
	}
}

func TestSomeThingsAreNeverTypedInATerminal(t *testing.T) {
	for name, test := range map[string][2]string{
		"password":      {"[sudo] password for me:", `hunter22\n`},
		"several lines": {"❯", `ls\nrm notes\n`},
		"control key":   {"❯", `ls\u0003`},
		"wiping":        {"❯", `sudo rm -rf /\n`},
	} {
		on := terminal(test[0])
		if _, said, err := use(t, on, "type_text", `{"text":"`+test[1]+`"}`); asks(t, err) != "" || len(on.typed) > 0 {
			t.Errorf("%s: typed %q, said %q, %v", name, on.typed, said, err)
		}
	}
}

func TestEnterRunsTheLineThatWasTypedBefore(t *testing.T) {
	for line, question := range map[string]string{"git status": "", "git push": "Careful, this could break something or can't be undone. Shall I run “git push” in the terminal?"} {
		synctest.Test(t, func(t *testing.T) {
			on := terminal("❯")
			hands := NewHands(on, nil, private)
			try(t, hands, "read_window", `{}`)
			try(t, hands, "type_text", `{"text":"`+line+`"}`)
			on.elements[0].Value = "❯ " + line
			if _, err := attempt(hands, "press_keys", `{"keys":"enter"}`, ""); asks(t, err) != question {
				t.Errorf("%s: %v", line, err)
			}
		})
	}
}

func TestEnterAfterALineNobodyTypedHereAsks(t *testing.T) {
	on := terminal("❯ rm notes")
	if _, _, err := use(t, on, "press_keys", `{"keys":"enter"}`); asks(t, err) == "" || len(on.pressed) > 0 {
		t.Errorf("pressed %q, %v", on.pressed, err)
	}
}

func TestOnlyKeysThatMoveArePressedInATerminalWithoutAYes(t *testing.T) {
	for keys, isFree := range map[string]bool{"up": true, "backspace": true, "ctrl+c": false, "ctrl+d": false, "f5": false, "ctrl+s": false, "space": false} {
		on := terminal("❯")
		_, _, err := use(t, on, "press_keys", `{"keys":"`+keys+`"}`)
		if (asks(t, err) == "") != isFree || slices.Contains(on.pressed, keys) != isFree {
			t.Errorf("%s: pressed %q, %v", keys, on.pressed, err)
		}
	}
}

func TestATerminalInAnotherAppHasTheSameRules(t *testing.T) {
	on := in("Code", "notes", Element{Number: 1, Kind: "field", Name: "editor", State: "focused"}, Element{Number: 2, Kind: terminalKind, Name: "Terminal 1"})
	if _, _, err := use(t, on, "type_text", `{"number":2,"text":"npm install\n"}`); asks(t, err) == "" || len(on.typed) > 0 {
		t.Errorf("typed %q, %v", on.typed, err)
	}
}

func TestTheTerminalIsReadAgainBeforeALineIsJudged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		on := terminal("❯")
		hands := NewHands(on, nil, private)
		try(t, hands, "read_window", `{}`)
		on.elements = []Element{{Number: 1, Kind: terminalKind, Value: "Really delete? (y/n)", State: "focused"}}
		if _, err := attempt(hands, "type_text", `{"text":"ls\n"}`, ""); asks(t, err) == "" {
			t.Errorf("not asked: %v", err)
		}
	})
}

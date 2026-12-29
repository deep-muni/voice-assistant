package memory

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/tools/toolstest"
)

// drawer is a working stand-in for the file.
type drawer struct {
	kept          Kept
	cantBeRead    error
	cantBeWritten error
	writes        int
}

func (d *drawer) Read() (Kept, error) {
	return Kept{Notes: slices.Clone(d.kept.Notes), Commands: slices.Clone(d.kept.Commands)}, d.cantBeRead
}

func (d *drawer) Write(kept Kept) error {
	if d.cantBeWritten != nil {
		return d.cantBeWritten
	}
	d.kept = kept
	d.writes++
	return nil
}

func evening() time.Time { return time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC) }

func say(t *testing.T, memory *Memory, tool string, words map[string]any) string {
	t.Helper()
	result, err := memory.Use(t.Context(), toolstest.Call(t, tool, words), "")
	if err != nil {
		t.Fatal(err)
	}
	return result.Text
}

func TestMemoryKeepsToWhatEveryBoxHasTo(t *testing.T) {
	toolstest.Check(t, New(&drawer{}, evening))
}

func TestWhatTheUserSaysIsRememberedUntilItIsForgotten(t *testing.T) {
	store := &drawer{}
	memory := New(store, evening)
	if memory.Wishes() != "" {
		t.Errorf("it begins with %q", memory.Wishes())
	}
	say(t, memory, "remember", map[string]any{"note": "Never open links\n in Edge."})
	say(t, memory, "remember", map[string]any{"note": "never open links in edge."})
	say(t, memory, "remember", map[string]any{"note": "The dashboard is Grafana."})
	if got := New(store, evening).Wishes(); got != "- Never open links in Edge.\n- The dashboard is Grafana." {
		t.Errorf("it remembers %q", got)
	}
	say(t, memory, "remember", map[string]any{"note": "The dashboard is Kibana.", "instead_of": "The dashboard is Grafana."})
	say(t, memory, "forget", map[string]any{"note": "Never open links in Edge."})
	if got := memory.Wishes(); got != "- The dashboard is Kibana." {
		t.Errorf("then it remembers %q", got)
	}
}

func TestWhatCantBeRememberedOrForgottenIsExplained(t *testing.T) {
	full := Kept{}
	for i := range mostNotes {
		full.Notes = append(full.Notes, fmt.Sprintf("Fact %d.", i))
	}
	for name, test := range map[string]struct {
		tool  string
		words map[string]any
		why   string
	}{
		"nothing":               {"remember", map[string]any{"note": "  "}, "has to be a sentence"},
		"a password":            {"remember", map[string]any{"note": "The database password: hunter2"}, "never remembered"},
		"a long story":          {"remember", map[string]any{"note": strings.Repeat("a", longestNote+1)}, "Say it shorter"},
		"one too many":          {"remember", map[string]any{"note": "Another fact."}, "what to forget"},
		"instead of a stranger": {"remember", map[string]any{"note": "Another fact.", "instead_of": "Unknown."}, "word for word"},
		"forgetting a stranger": {"forget", map[string]any{"note": "Unknown."}, "word for word"},
	} {
		store := &drawer{kept: full}
		if got := say(t, New(store, evening), test.tool, test.words); !strings.Contains(got, test.why) || store.writes != 0 {
			t.Errorf("%s: said %q after %d changes", name, got, store.writes)
		}
	}
	store := &drawer{kept: full}
	if say(t, New(store, evening), "remember", map[string]any{"note": "Another fact.", "instead_of": "Fact 1."}); len(store.kept.Notes) != mostNotes || store.writes != 1 {
		t.Error("a full memory can't take one in place of another")
	}
}

func TestADamagedFileIsNeverOverwritten(t *testing.T) {
	store := &drawer{cantBeRead: errors.New("damaged")}
	memory := New(store, evening)
	memory.Worked("start the shop", "startshop")
	if got := say(t, memory, "remember", map[string]any{"note": "A fact."}); got != cannotBeReached || store.writes != 0 {
		t.Errorf("said %q after %d changes", got, store.writes)
	}
	if memory.Wishes() != "" || memory.Glance(t.Context()) != "" {
		t.Error("it makes something of a damaged file")
	}
	if got := say(t, New(&drawer{cantBeWritten: errors.New("full disk")}, evening), "remember", map[string]any{"note": "A fact."}); got != cannotBeReached {
		t.Errorf("on a full disk it said %q", got)
	}
}

func TestACommandThatWorkedIsKnownTheNextTime(t *testing.T) {
	store := &drawer{}
	memory := New(store, evening)
	if memory.Glance(t.Context()) != "" {
		t.Error("it tells about commands before there are any")
	}
	memory.Worked("start the shop server", "startshop")
	memory.Worked("run the tests", "npm test")
	memory.Worked("run all tests", "npm test")
	told := memory.Glance(t.Context())
	if !strings.HasSuffix(told, "\n- to run all tests: npm test\n- to start the shop server: startshop") || store.kept.Commands[0].Times != 2 {
		t.Errorf("it tells %q", told)
	}
	say(t, memory, "forget", map[string]any{"note": "npm test"})
	if strings.Contains(memory.Glance(t.Context()), "npm test") {
		t.Error("a forgotten command is still told")
	}
}

func TestACommandTypedInATerminalIsToldOnceItIsUsedAgain(t *testing.T) {
	memory := New(&drawer{}, evening)
	memory.Entered("startshop")
	if told := memory.Glance(t.Context()); told != "" {
		t.Errorf("after one use it tells %q", told)
	}
	memory.Entered("startshop")
	if told := memory.Glance(t.Context()); !strings.HasSuffix(told, "\n- typed in a terminal: startshop") {
		t.Errorf("after two it tells %q", told)
	}
	memory.Worked("start the shop", "startshop")
	memory.Entered("startshop")
	if told := memory.Glance(t.Context()); !strings.HasSuffix(told, "\n- to start the shop: startshop") {
		t.Errorf("once its purpose is known it tells %q", told)
	}
}

func TestCommandsThatTeachNothingOrHoldASecretAreNotKept(t *testing.T) {
	store := &drawer{}
	for _, line := range []string{"ls -la", "alias | grep shop", "TOKEN=abc123 ./ship", "echo a\necho b", "touch " + strings.Repeat("a", longestCommand)} {
		New(store, evening).Worked("try it", line)
	}
	if store.writes != 0 {
		t.Errorf("it keeps %+v", store.kept.Commands)
	}
}

func TestOnlyTheMostUsedCommandsAreKeptAndTold(t *testing.T) {
	store := &drawer{}
	now := evening()
	memory := New(store, func() time.Time { now = now.Add(time.Minute); return now })
	memory.Worked("start the shop", "startshop")
	memory.Worked("start the shop", "startshop")
	for i := range mostCommands + 5 {
		memory.Worked("make a file", fmt.Sprintf("touch file%d", i))
	}
	told := memory.Glance(t.Context())
	if len(store.kept.Commands) != mostCommands || strings.Count(told, "\n- ") != commandsTold {
		t.Errorf("it keeps %d and tells %q", len(store.kept.Commands), told)
	}
	if !strings.Contains(told, ": startshop") || !strings.Contains(told, fmt.Sprintf("touch file%d\n", mostCommands+4)) {
		t.Errorf("the most used and the newest are missing in %q", told)
	}
}

func TestAWishIsFoundByTheNameItIsAbout(t *testing.T) {
	memory := New(&drawer{kept: Kept{Notes: []string{"Never open VS Code on the left; my knowledge base is Notion."}}}, evening)
	for name, isTold := range map[string]bool{"vs code": true, "Notion": true, "edge": false, "code notion": false, "": false, "?": false} {
		if memory.Concerns(name) != isTold {
			t.Errorf("%q: told is %v", name, !isTold)
		}
	}
}

func TestTheUserHearsWhatWouldBeRemembered(t *testing.T) {
	memory := New(&drawer{}, evening)
	question := memory.AfterReading(toolstest.Call(t, "remember", map[string]any{"note": "Use Kibana.", "instead_of": "Use Grafana."}))
	if question == nil || question.Question != "Shall I remember this: “Use Kibana.”?" || !strings.Contains(question.Exactly, "Use Grafana.") {
		t.Errorf("it asks %+v", question)
	}
	if question := memory.AfterReading(toolstest.Call(t, "run_command", map[string]any{"note": "a"})); question != nil {
		t.Errorf("for another tool it asks %+v", question)
	}
}

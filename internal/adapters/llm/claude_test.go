package llm

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/models"
)

// claudeSaying puts a stand-in for Claude Code first on the PATH. It keeps what it was asked in the returned folder.
func claudeSaying(t *testing.T, script string) string {
	t.Helper()
	folder := t.TempDir()
	stub := "#!/bin/sh\nasked=$(cat)\n[ -n \"$asked\" ] || exit 0\nprintf '%s\\n' \"$@\" > '" + folder + "/arguments'\nprintf '%s' \"$asked\" > '" + folder + "/conversation'\n" + script + "\n"
	if err := os.WriteFile(filepath.Join(folder, "claude"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
	return folder
}

func answering(t *testing.T, text string) string {
	t.Helper()
	result, err := json.Marshal(map[string]any{"type": "result", "is_error": false, "result": text})
	if err != nil {
		t.Fatal(err)
	}
	return "cat <<'END'\n" + string(result) + "\nEND"
}

func read(t *testing.T, folder, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(folder, name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(content), `\"`, `"`)
}

var claudeSetting = Setting{Type: "claude-code", Model: "haiku", Reasoning: "low"}

func TestClaudeCodeAnswersInWords(t *testing.T) {
	claudeSaying(t, answering(t, "Paris, sir."))
	if answer, err := ask(t, claudeSetting); err != nil || answer.Text != "Paris, sir." || len(answer.Calls) > 0 {
		t.Errorf("got %+v, %v", answer, err)
	}
}

func TestClaudeCodeCanAskForSeveralThingsToBeDone(t *testing.T) {
	claudeSaying(t, answering(t, "```json\n{\"name\": \"open_app\", \"arguments\": {\"name\": \"Paint\"}}\n{\"name\": \"change_volume\", \"arguments\": {\"change\": \"mute\"}}\n```"))
	answer, err := ask(t, claudeSetting)
	if err != nil || answer.Text != "" || len(answer.Calls) != 2 {
		t.Fatalf("got %+v, %v", answer, err)
	}
	if answer.Calls[0].Tool != "open_app" || answer.Calls[1].Tool != "change_volume" || answer.Calls[0].ID == answer.Calls[1].ID {
		t.Errorf("got %+v", answer.Calls)
	}
}

func TestClaudeCodeGetsTheConversationAndNoToolsOfItsOwn(t *testing.T) {
	folder := claudeSaying(t, answering(t, "Done."))
	model, err := Choose(map[string]Setting{"claude": claudeSetting}, []string{"claude"})
	if err != nil {
		t.Fatal(err)
	}
	question := models.Question{
		Instructions: "Be brief.",
		Tools:        []models.Tool{{Name: "open_app", Description: "Open an app."}},
		Conversation: []models.Message{
			{From: models.User, Text: "open paint"},
			{From: models.Assistant, Calls: []models.Call{{ID: "1", Tool: "open_app", Arguments: json.RawMessage(`{"name":"Paint"}`)}}},
			{From: models.Computer, Text: "Opening Paint.", CallID: "1"},
		},
	}
	if _, err := model.Ask(t.Context(), question); err != nil {
		t.Fatal(err)
	}
	arguments, conversation := read(t, folder, "arguments"), read(t, folder, "conversation")
	for _, want := range []string{"--tools\n\n", "--strict-mcp-config", "--no-session-persistence", "--model\nhaiku\n", "--effort\nlow", "Be brief.", "open_app"} {
		if !strings.Contains(arguments, want) {
			t.Errorf("started without %q", want)
		}
	}
	for _, want := range []string{`{"from":"user","text":"open paint"}`, `"calls":[{"name":"open_app","arguments":{"name":"Paint"}}]`, `{"from":"tool","text":"Opening Paint."}`} {
		if !strings.Contains(conversation, want) {
			t.Errorf("was not told %s", want)
		}
	}
}

func TestWhenClaudeCodeCannotAnswerTheNextModelIsAsked(t *testing.T) {
	for problem, script := range map[string]string{
		"at its limit": `echo '{"type":"result","is_error":true,"result":"Usage limit reached"}'; exit 1`,
		"unreadable":   "echo oops",
		"silent":       "exit 1",
	} {
		t.Run(problem, func(t *testing.T) {
			claudeSaying(t, script)
			settings := map[string]Setting{"claude": claudeSetting, "laptop": serviceSaying(t, 200, `{"choices":[{"message":{"content":"Hello."}}]}`, nil, nil)}
			model, err := Choose(settings, []string{"claude", "laptop"})
			if err != nil {
				t.Fatal(err)
			}
			if answer, err := model.Ask(t.Context(), models.Question{}); err != nil || answer.Text != "Hello." {
				t.Errorf("got %+v, %v", answer, err)
			}
		})
	}
}

func TestClaudeCodeIsNotToldTheExamples(t *testing.T) {
	folder := claudeSaying(t, answering(t, "Hello."))
	model, err := newClaudeCode(claudeSetting)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Ask(t.Context(), models.Question{Examples: []models.Message{{From: models.User, Text: "play some jazz"}}}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(t, folder, "conversation"), "jazz") {
		t.Error("an example was sent as if it had happened")
	}
}

func TestAClaudeCodeThatEndedWhileItWaitedIsReplaced(t *testing.T) {
	claudeSaying(t, answering(t, "Hello."))
	model := &claudeCode{setting: claudeSetting}
	model.prepare("")
	model.waiting.kill()
	if answer, err := model.Ask(t.Context(), models.Question{}); err != nil || answer.Text != "Hello." {
		t.Errorf("got %+v, %v", answer, err)
	}
}

func TestClaudeCodeStopsWhenTheUserDoes(t *testing.T) {
	claudeSaying(t, "exec sleep 20")
	model, err := newClaudeCode(claudeSetting)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := model.Ask(ctx, models.Question{}); !errors.Is(err, context.DeadlineExceeded) || time.Since(started) > 5*time.Second {
		t.Errorf("got %v after %s", err, time.Since(started))
	}
}

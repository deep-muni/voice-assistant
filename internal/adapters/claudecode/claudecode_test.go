package claudecode

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/tools"
	"github.com/deep-muni/voice-assistant/internal/core/tools/toolstest"
)

// claudeCode is a stand-in for the Claude Code program, whose one session is in the state that says returns.
type claudeCode struct {
	*ClaudeCode
	toolstest.Watched
	folder, home string
}

func (c claudeCode) says(t *testing.T, state string) {
	t.Helper()
	next := filepath.Join(c.home, "next")
	if err := os.WriteFile(next, []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, filepath.Join(c.home, "state")); err != nil {
		t.Fatal(err)
	}
}

func (c claudeCode) asked(t *testing.T) string {
	t.Helper()
	asked, err := os.ReadFile(filepath.Join(c.home, "asked"))
	if err != nil {
		return ""
	}
	return string(asked)
}

func installClaudeCode(t *testing.T) claudeCode {
	t.Helper()
	home, programs := t.TempDir(), t.TempDir()
	folder := filepath.Join(home, "shop")
	transcripts := filepath.Join(home, ".claude", "projects", "shop")
	for _, made := range []string{folder, transcripts} {
		if err := os.MkdirAll(made, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	trusted, err := json.Marshal(map[string]any{"projects": map[string]any{
		folder:                         map[string]any{"hasTrustDialogAccepted": true},
		filepath.Join(home, "gone"):    map[string]any{"hasTrustDialogAccepted": true},
		filepath.Join(home, ".claude"): map[string]any{"hasTrustDialogAccepted": false},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		filepath.Join(home, ".claude.json"):            string(trusted),
		filepath.Join(transcripts, "12ab34cd-1.jsonl"): `{"type":"user","message":{"content":"look"}}` + "\n" + `{"type":"assistant","message":{"content":[{"type":"text","text":"It has one bug."}]}}` + "\n" + `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"x"}]}}` + "\n",
		filepath.Join(programs, "claude"): "#!/bin/sh\nif [ \"$1\" = agents ]; then cat '" + home + "/state'; exit; fi\necho \"$PWD: $*\" >> '" + home + "/asked'\n" +
			"[ -f '" + home + "/broken' ] && { echo 'Please sign in.'; exit 1; }\necho 'backgrounded · 12ab34cd · look at it'\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", programs+string(os.PathListSeparator)+os.Getenv("PATH"))
	seen := toolstest.Watch()
	made := claudeCode{ClaudeCode: &ClaudeCode{background: seen.Background, home: home, wait: 5 * time.Millisecond}, Watched: seen, folder: folder, home: home}
	made.says(t, session("busy", "working"))
	return made
}

func session(status, state string) string {
	return `[{"id":"99999999","sessionId":"99999999-1","status":"idle","state":"done"},{"id":"12ab34cd","sessionId":"12ab34cd-1","status":"` + status + `","state":"` + state + `"}]`
}

var review = map[string]any{"task": "/review 12", "folder": "shop", "purpose": "review pull request 12"}

func (c claudeCode) begins(t *testing.T) {
	t.Helper()
	result, err := c.ClaudeCode.Use(t.Context(), toolstest.Call(t, "start_claude_code", review), "")
	if err != nil || !strings.Contains(result.Text, "as job1") {
		t.Fatalf("got %+v, %v", result, err)
	}
	toolstest.Next(t, c.Running)
}

func TestClaudeCodeAsksBeforeSeriousWorkAndWorksOnlyInTrustedProjects(t *testing.T) {
	claude := installClaudeCode(t)
	if folders := claude.folders(); len(folders) != 1 || folders["shop"] != claude.folder {
		t.Errorf("offers %v", folders)
	}
	posting := map[string]any{"task": "/review 12 and post the comments", "folder": "shop", "purpose": "review pull request 12"}
	_, err := claude.ClaudeCode.Use(t.Context(), toolstest.Call(t, "start_claude_code", posting), "")
	needs, isQuestion := errors.AsType[tools.NeedsYes](err)
	if !isQuestion || claude.asked(t) != "" || !strings.Contains(needs.Exactly, "/review 12 and post") || !strings.Contains(needs.Exactly, claude.folder) {
		t.Fatalf("got %+v, %v, and it was asked %q", needs, err, claude.asked(t))
	}
	for _, wrong := range []map[string]any{
		{"task": "look", "folder": "gone", "purpose": "x"},
		{"task": "--dangerously-skip-permissions", "folder": "shop", "purpose": "x"},
		{"task": " ", "folder": "shop", "purpose": "x"},
	} {
		result, err := claude.ClaudeCode.Use(t.Context(), toolstest.Call(t, "start_claude_code", wrong), "")
		if err != nil || !result.Failed || claude.asked(t) != "" {
			t.Errorf("%v gave %+v, %v", wrong, result, err)
		}
	}
	claude.begins(t)
	if asked := claude.asked(t); asked != claude.folder+": --background --name Jarvis: review pull request 12 -- /review 12"+staysPrivate+"\n" {
		t.Errorf("asked %q", asked)
	}
}

func TestTheUserHearsWhenClaudeCodeNeedsThemAndWhenItIsDone(t *testing.T) {
	claude := installClaudeCode(t)
	claude.begins(t)
	claude.says(t, session("waiting", "blocked"))
	if news := toolstest.Next(t, claude.News); !news.NeedsUser || news.Said != "It has one bug." {
		t.Errorf("told %+v", news)
	}
	if now := toolstest.Next(t, claude.Running); len(now) != 1 || !now[0].Waits {
		t.Errorf("shows %+v", now)
	}
	claude.says(t, session("busy", "working"))
	time.Sleep(50 * time.Millisecond)
	claude.says(t, session("idle", "done"))
	if news := toolstest.Next(t, claude.News); news.NeedsUser || !strings.Contains(news.Said, "It has one bug.") {
		t.Errorf("told %+v", news)
	}
}

func TestAClaudeCodeSessionIsOpenedAndStoppedByItsID(t *testing.T) {
	claude := installClaudeCode(t)
	claude.begins(t)
	claude.Show("job1")
	if line := toolstest.Next(t, claude.Shown); !slices.Equal(line, []string{"claude", "attach", "12ab34cd"}) {
		t.Errorf("shows %q", line)
	}
	claude.Stop("job1")
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(claude.asked(t), ": stop 12ab34cd"); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("only asked %q", claude.asked(t))
		}
	}
}

func TestTheModelLearnsWhyClaudeCodeDidNotStart(t *testing.T) {
	claude := installClaudeCode(t)
	if err := os.WriteFile(filepath.Join(claude.home, "broken"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := toolstest.Do(t, claude.ClaudeCode, toolstest.Call(t, "start_claude_code", review))
	if err != nil || !result.Failed || !strings.Contains(result.Text, "Please sign in.") {
		t.Errorf("got %+v, %v", result, err)
	}
}

func TestSessionsGoOnBeingFollowedAfterARestart(t *testing.T) {
	claude := installClaudeCode(t)
	claude.says(t, `[{"id":"11111111","name":"Jarvis: old one","state":"done"},{"id":"22222222","name":"work of the user","status":"busy","state":"working"},`+
		`{"id":"12ab34cd","name":"Jarvis: review pull request 12","startedAt":1798455285013,"sessionId":"12ab34cd-1","status":"busy","state":"working"}]`)
	claude.Resume(t.Context())
	if now := toolstest.Next(t, claude.Running); len(now) != 1 || now[0].Title != "review pull request 12" || now[0].Since.UnixMilli() != 1798455285013 {
		t.Fatalf("shows %+v", now)
	}
	claude.says(t, session("idle", "done"))
	if news := toolstest.Next(t, claude.News); !strings.Contains(news.Said, "It has one bug.") {
		t.Errorf("told %+v", news)
	}
}

func TestClaudeCodeKeepsToWhatEveryToolDoes(t *testing.T) {
	toolstest.Check(t, installClaudeCode(t).ClaudeCode)
}

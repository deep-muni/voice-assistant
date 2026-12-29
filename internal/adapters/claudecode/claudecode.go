// Package claudecode gives coding work to the Claude Code program, for those who have it.
package claudecode

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/deep-muni/voice-assistant/internal/adapters/process"
	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

const (
	claudeProgram = "claude"
	// ownSessions begin with this, so that they are found again after Jarvis was restarted.
	ownSessions    = "Jarvis: "
	claudePatience = 40 * time.Second
	claudeLookWait = 20 * time.Second
	betweenLooks   = 5 * time.Second
	// mostFailedLooks is when a session counts as lost.
	mostFailedLooks = 12
	// staysPrivate keeps a yes to some work from becoming a yes to telling others about it.
	staysPrivate = "\n\nDon't post, send, push or merge anything unless this task says so. End with a short summary of the result."
)

// startedAs finds the ID of a session in what Claude Code says about it.
var startedAs = regexp.MustCompile(`\b([0-9a-f]{8})\b`)

// beyondCode is what a task can ask for that others notice or that can't be undone. A change to code can be.
var beyondCode = regexp.MustCompile(`(?i)\b(?:push|merge|post|publish|deploy|release|send|submit|approve|reject|comment on|delete|drop|wipe|erase|destroy|purge)(?:e?s|e?d|ing)?\b`)

// ClaudeCode gives coding work to the Claude Code program, which does it in a session of its own in the background. The
// user can open that session at any time, and it asks for permission the way it always does.
type ClaudeCode struct {
	background *tools.Background
	// home is where Claude Code keeps its files.
	home string
	wait time.Duration
}

// NewClaudeCode keeps the sessions with the other jobs.
func NewClaudeCode(background *tools.Background) *ClaudeCode {
	home, err := os.UserHomeDir()
	if err != nil {
		slog.Warn("Claude Code can't be given work", "error", err)
	}
	return &ClaudeCode{background: background, home: home, wait: betweenLooks}
}

func (c *ClaudeCode) Offers() []models.Tool {
	folders := c.folders()
	if len(folders) == 0 {
		return nil
	}
	return []models.Tool{{
		Name:        "start_claude_code",
		Demanding:   true,
		Description: "Give a task to Claude Code, which works on the code of a project by itself in the background. Use it for coding and for reviews of code or pull requests, and never start Claude Code in another way. To open the session it works in, show its job. Its name may be misheard, as in \"cloud code\" or \"clause session\".",
		Parameters: tools.Object(map[string]any{
			"task":    map[string]any{"type": "string", "description": "The whole task. Keep the way of working and every name the user gave, such as \"do an Anthara review of pull request 12\", because Claude Code knows what they mean"},
			"folder":  map[string]any{"type": "string", "enum": slices.Sorted(maps.Keys(folders)), "description": "The project"},
			"purpose": map[string]any{"type": "string", "description": tools.PurposeIs},
		}, "task", "folder", "purpose"),
	}}
}

func (c *ClaudeCode) Use(ctx context.Context, call models.Call, agreed string) (tools.Result, error) {
	var asked struct {
		Task    string `json:"task"`
		Folder  string `json:"folder"`
		Purpose string `json:"purpose"`
	}
	if err := json.Unmarshal(call.Arguments, &asked); err != nil {
		return notStarted("the arguments could not be read"), nil
	}
	folder, isKnown := c.folders()[asked.Folder]
	asked.Task = strings.TrimSpace(asked.Task)
	switch {
	case !isKnown:
		return notStarted("\"folder\" has to be one of: " + strings.Join(slices.Sorted(maps.Keys(c.folders())), ", ")), nil
	case asked.Task == "" || strings.HasPrefix(asked.Task, "-"):
		return notStarted("\"task\" has to say what to do"), nil
	}
	isSerious := beyondCode.MatchString(asked.Task)
	asked.Task += staysPrivate
	question := tools.NeedsYes{Question: "Shall I " + asked.Purpose + "?", Exactly: "Claude Code in " + folder + ":\n" + asked.Task}
	if err := question.Unless(agreed); err != nil && isSerious {
		return tools.Result{}, err
	}
	id, err := begin(ctx, folder, asked.Purpose, asked.Task)
	if err != nil {
		slog.Warn("Claude Code did not start", "error", err)
		return notStarted(err.Error()), nil
	}
	session := &claudeSession{id: id, home: c.home}
	job := c.background.Keep(asked.Purpose, session, session.outcomes(c.wait))
	return tools.Result{Text: "Claude Code works on it in the background as " + job + ". The user is told by itself when it ends or needs them, and can open it from the list beside the orb.", ForModel: true}, nil
}

// Resume goes on following the sessions that Jarvis started before it was closed.
func (c *ClaudeCode) Resume(ctx context.Context) {
	all, err := claudeSessions(ctx)
	if err != nil {
		slog.Info("Claude Code has no sessions to follow", "reason", err)
		return
	}
	for _, each := range all {
		if title, isOwn := strings.CutPrefix(each.Name, ownSessions); isOwn && !each.isOver() {
			session := &claudeSession{id: each.ID, home: c.home}
			c.background.KeepSince(time.UnixMilli(each.StartedAt), title, session, session.outcomes(c.wait))
		}
	}
}

func notStarted(why string) tools.Result {
	return tools.Result{Text: "Nothing was started: " + why + ".", ForModel: true, Failed: true}
}

// folders are the projects that the user allowed Claude Code to work in, by name.
func (c *ClaudeCode) folders() map[string]string {
	content, err := os.ReadFile(filepath.Join(c.home, ".claude.json"))
	if err != nil {
		return nil
	}
	var known struct {
		Projects map[string]struct {
			IsTrusted bool `json:"hasTrustDialogAccepted"`
		} `json:"projects"`
	}
	if json.Unmarshal(content, &known) != nil {
		return nil
	}
	folders := map[string]string{}
	for path, project := range known.Projects {
		if place, err := os.Stat(path); project.IsTrusted && err == nil && place.IsDir() {
			folders[filepath.Base(path)] = path
		}
	}
	return folders
}

func begin(ctx context.Context, folder, title, task string) (id string, err error) {
	command := exec.Command(claudeProgram, "--background", "--name", ownSessions+title, "--", task)
	command.Dir = folder
	started, err := process.Start(command)
	if err != nil {
		return "", err
	}
	ended, err := started.WaitFor(ctx, claudePatience)
	if err != nil {
		return "", err
	}
	if !ended {
		started.Stop()
		return "", errors.New("it took too long")
	}
	said := started.SoFar()
	found := startedAs.FindString(said)
	if started.Failure() != nil || found == "" {
		return "", errors.New(said)
	}
	return found, nil
}

type claudeSession struct{ id, home string }

type claudeState struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	StartedAt int64  `json:"startedAt"`
	SessionID string `json:"sessionId"`
	Status    string `json:"status"`
	State     string `json:"state"`
}

func (s claudeState) isOver() bool {
	return slices.Contains([]string{"done", "stopped", "failed", ""}, s.State)
}

func (s claudeState) waits() bool { return s.Status == "waiting" || s.State == "blocked" }

func (s *claudeSession) Watching() []string { return []string{claudeProgram, "attach", s.id} }

// Leave lets it go on, because the user can still find it in Claude Code.
func (s *claudeSession) Leave() {}

func (s *claudeSession) Stop() {
	ctx, cancel := context.WithTimeout(context.Background(), claudeLookWait)
	defer cancel()
	if err := exec.CommandContext(ctx, claudeProgram, "stop", s.id).Run(); err != nil {
		slog.Error("could not stop a Claude Code session", "error", err)
	}
}

func (s *claudeSession) SoFar() string {
	state, err := s.look()
	if err != nil {
		return "It can't be seen at the moment."
	}
	return s.lastWords(state.SessionID)
}

func claudeSessions(ctx context.Context) ([]claudeState, error) {
	ctx, cancel := context.WithTimeout(ctx, claudeLookWait)
	defer cancel()
	content, err := exec.CommandContext(ctx, claudeProgram, "agents", "--json", "--all").Output()
	if err != nil {
		return nil, err
	}
	var all []claudeState
	return all, json.Unmarshal(content, &all)
}

// look returns an empty state when the session is gone.
func (s *claudeSession) look() (claudeState, error) {
	all, err := claudeSessions(context.Background())
	if err != nil {
		return claudeState{}, err
	}
	for _, each := range all {
		if each.ID == s.id {
			return each, nil
		}
	}
	return claudeState{}, nil
}

// outcomes tells each time the session begins to wait for the user, and closes after the one that ends it.
func (s *claudeSession) outcomes(wait time.Duration) <-chan tools.Outcome {
	outcomes := make(chan tools.Outcome)
	go func() {
		defer close(outcomes)
		failed, wasWaiting := 0, false
		for {
			time.Sleep(wait)
			state, err := s.look()
			if err != nil {
				if failed++; failed >= mostFailedLooks {
					outcomes <- tools.Outcome{Said: "It can't be followed any more. It may still go on in Claude Code."}
					return
				}
				continue
			}
			failed = 0
			if state.isOver() {
				outcomes <- tools.Outcome{Said: strings.TrimSpace(fmt.Sprintf("State: %s\n%s", state.State, s.lastWords(state.SessionID)))}
				return
			}
			if isWaiting := state.waits(); isWaiting != wasWaiting {
				if wasWaiting = isWaiting; isWaiting {
					outcomes <- tools.Outcome{Said: s.lastWords(state.SessionID), NeedsUser: true}
				}
			}
		}
	}()
	return outcomes
}

// lastWords is what Claude Code last wrote in its answer to the user.
func (s *claudeSession) lastWords(sessionID string) string {
	const nothing = "It has not said anything yet."
	found, err := filepath.Glob(filepath.Join(s.home, ".claude", "projects", "*", sessionID+".jsonl"))
	if err != nil || len(found) != 1 || sessionID == "" {
		return nothing
	}
	file, err := os.Open(found[0])
	if err != nil {
		return nothing
	}
	defer file.Close()
	last := nothing
	for lines := bufio.NewReader(file); ; {
		line, err := lines.ReadBytes('\n')
		if text := wordsIn(line); text != "" {
			last = text
		}
		if err != nil {
			return tools.Presentable(last)
		}
	}
}

func wordsIn(line []byte) string {
	if !bytes.Contains(line, []byte(`"type":"assistant"`)) {
		return ""
	}
	var entry struct {
		Type    string `json:"type"`
		Message struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &entry) != nil || entry.Type != "assistant" {
		return ""
	}
	var words []string
	for _, part := range entry.Message.Content {
		if part.Type == "text" {
			words = append(words, part.Text)
		}
	}
	return strings.TrimSpace(strings.Join(words, "\n"))
}

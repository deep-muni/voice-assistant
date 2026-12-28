package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/deep-muni/voice-assistant/internal/models"
)

// shellPatience is how long the user waits for a command before it goes on in the background.
const shellPatience = 15 * time.Second

// Running is a command that goes on in the background.
type Running struct {
	ID    string
	Title string
	Since time.Time
}

// Shell runs commands and scripts, always after a yes.
type Shell struct {
	patience time.Duration
	changed  func([]Running)

	mu      sync.Mutex
	running []background
	lastID  int
}

type background struct {
	Running
	program *program
}

func NewShell() *Shell {
	return &Shell{patience: shellPatience, changed: func([]Running) {}}
}

// Watch tells changed which commands go on in the background, after every change.
func (s *Shell) Watch(changed func([]Running)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.changed = changed
}

func (s *Shell) Offers() []models.Tool {
	return []models.Tool{{
		Name:        "run_command",
		Description: "Run a command or script in the user's own shell, with their aliases. One that keeps running, such as a server, goes on in the background. For Azure use azure_cli.",
		Parameters: object(map[string]any{
			"command": map[string]any{"type": "string", "description": "The command line"},
			"purpose": map[string]any{"type": "string", "description": purposeIs},
		}, "command", "purpose"),
		Demanding: true,
	}}
}

func (s *Shell) Use(ctx context.Context, call models.Call, agreed string) (Result, error) {
	var asked struct {
		Command string `json:"command"`
		Purpose string `json:"purpose"`
	}
	if err := json.Unmarshal(call.Arguments, &asked); err != nil || strings.TrimSpace(asked.Command) == "" {
		return Result{Text: `Nothing was done: "command" has to be the command line as text.`, ForModel: true}, nil
	}
	if wiping.MatchString(asked.Command) {
		return Result{Text: refused, ForModel: true}, nil
	}
	question := asking(asked.Purpose, asked.Command)
	if err := question.Unless(agreed); err != nil {
		return Result{}, err
	}
	command := usersShell(asked.Command)
	command.Dir, _ = os.UserHomeDir()
	started, err := start(command)
	if err != nil {
		return Result{}, fmt.Errorf("start the command: %w", err)
	}
	ended, err := started.waitFor(ctx, s.patience)
	if err != nil {
		return Result{}, err
	}
	if !ended {
		s.keep(started, asked.Purpose)
		return Result{Text: "It is still running, and goes on in the background. So far it said:\n" + started.soFar(), ForModel: true}, nil
	}
	return started.result(), nil
}

// usersShell is interactive, because aliases and most changes to the PATH are only read then.
func usersShell(line string) *exec.Cmd {
	if shell := os.Getenv("SHELL"); shell != "" {
		return exec.Command(shell, "-ic", line)
	}
	return exec.Command("sh", "-c", line)
}

func (s *Shell) keep(started *program, title string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastID++
	id := fmt.Sprintf("command%d", s.lastID)
	s.running = append(s.running, background{Running{ID: id, Title: title, Since: time.Now()}, started})
	s.tell()
	go func() {
		<-started.ended
		s.mu.Lock()
		defer s.mu.Unlock()
		s.running = slices.DeleteFunc(s.running, func(each background) bool { return each.ID == id })
		s.tell()
	}()
}

func (s *Shell) tell() {
	still := make([]Running, len(s.running))
	for i, each := range s.running {
		still[i] = each.Running
	}
	s.changed(still)
}

// Stop ends a command that goes on in the background.
func (s *Shell) Stop(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, each := range s.running {
		if each.ID == id {
			each.program.stop()
		}
	}
}

// Close ends everything that still runs.
func (s *Shell) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, each := range s.running {
		each.program.stop()
	}
}

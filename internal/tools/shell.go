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

const (
	checkCommand = "check_command"
	stopCommand  = "stop_command"
)

// mostEnded is how many commands that ended in the background can still be asked about.
const mostEnded = 5

// Running is a command that goes on in the background.
type Running struct {
	ID    string
	Title string
	Since time.Time
}

// Ended is a command that ended by itself in the background, and what it said.
type Ended struct {
	Title string
	Said  string
}

// Shell runs commands and scripts, after a yes unless they only read.
type Shell struct {
	patience time.Duration
	changed  func([]Running)
	ended    func(Ended)

	mu     sync.Mutex
	kept   []*background
	lastID int
}

type background struct {
	Running
	program *program
	// endedAt is zero while it still runs.
	endedAt   time.Time
	isStopped bool
}

func NewShell() *Shell {
	return &Shell{patience: shellPatience, changed: func([]Running) {}, ended: func(Ended) {}}
}

// Watch tells changed which commands go on in the background, after every change, and ended about each that ended by itself.
func (s *Shell) Watch(changed func([]Running), ended func(Ended)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.changed, s.ended = changed, ended
}

func (s *Shell) Offers() []models.Tool {
	id := object(map[string]any{"id": map[string]any{"type": "string", "description": "Such as command1"}}, "id")
	return []models.Tool{{
		Name:        "run_command",
		Description: "Run a command or script in the user's own shell, with their aliases. One that keeps running, such as a server, goes on in the background. For Azure use azure_cli.",
		Parameters: object(map[string]any{
			"command": map[string]any{"type": "string", "description": "The command line"},
			"purpose": map[string]any{"type": "string", "description": purposeIs},
		}, "command", "purpose"),
		Demanding: true,
	}, {
		Name: checkCommand, Demanding: true, Parameters: id,
		Description: "See what a command in the background has said so far, or said before it ended.",
	}, {
		Name: stopCommand, Demanding: true, Parameters: id,
		Description: "Stop a command that goes on in the background.",
	}}
}

func (s *Shell) Use(ctx context.Context, call models.Call, agreed string) (Result, error) {
	if call.Tool == checkCommand || call.Tool == stopCommand {
		return s.lookAfter(call)
	}
	return s.run(ctx, call, agreed)
}

func (s *Shell) run(ctx context.Context, call models.Call, agreed string) (Result, error) {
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
	if err := question.Unless(agreed); err != nil && !changesNothing(asked.Command) {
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
		id := s.keep(started, asked.Purpose)
		return Result{Text: "It goes on in the background as " + id + ". The user is told by itself when it ends. So far it said:\n" + started.soFar(), ForModel: true}, nil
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

func (s *Shell) keep(started *program, title string) (id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastID++
	added := &background{Running: Running{ID: fmt.Sprintf("command%d", s.lastID), Title: title, Since: time.Now()}, program: started}
	s.kept = append(s.kept, added)
	s.tell()
	go s.follow(added)
	return added.ID
}

// follow waits for the end of a command. One that was stopped is nothing new to the user.
func (s *Shell) follow(added *background) {
	<-added.program.ended
	s.mu.Lock()
	added.endedAt = time.Now()
	s.forgetOldest()
	s.tell()
	isStopped, ended := added.isStopped, s.ended
	s.mu.Unlock()
	if !isStopped {
		ended(Ended{Title: added.Title, Said: added.program.result().Text})
	}
}

func (s *Shell) forgetOldest() {
	ended := 0
	for _, each := range slices.Backward(s.kept) {
		if each.endedAt.IsZero() {
			continue
		}
		if ended++; ended > mostEnded {
			s.kept = slices.DeleteFunc(s.kept, func(other *background) bool { return other == each })
			return
		}
	}
}

func (s *Shell) tell() {
	still := []Running{}
	for _, each := range s.kept {
		if each.endedAt.IsZero() {
			still = append(still, each.Running)
		}
	}
	s.changed(still)
}

// lookAfter is for commands that were started before.
func (s *Shell) lookAfter(call models.Call) (Result, error) {
	var asked struct {
		ID string `json:"id"`
	}
	// An ID that can't be read is not found either.
	_ = json.Unmarshal(call.Arguments, &asked)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, each := range s.kept {
		switch {
		case each.ID != asked.ID:
		case !each.endedAt.IsZero():
			return Result{Text: "It ended at " + each.endedAt.Format(time.Kitchen) + ".\n" + each.program.result().Text, ForModel: true}, nil
		case call.Tool == stopCommand:
			each.stop()
			return Result{Text: "It is stopped.", ForModel: true}, nil
		default:
			return Result{Text: "It still runs. So far it said:\n" + each.program.soFar(), ForModel: true, Passing: true}, nil
		}
	}
	return Result{Text: "There is no such command in the background.", ForModel: true, Failed: true}, nil
}

func (b *background) stop() {
	b.isStopped = true
	b.program.stop()
}

// Glance tells the model what goes on in the background.
func (s *Shell) Glance(context.Context) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.kept) == 0 {
		return "Nothing runs in the background."
	}
	var seen strings.Builder
	seen.WriteString("In the background:")
	for _, each := range s.kept {
		state := "runs since " + each.Since.Format(time.Kitchen)
		if each.isStopped {
			state = "was stopped"
		} else if !each.endedAt.IsZero() {
			state = "ended at " + each.endedAt.Format(time.Kitchen)
		}
		fmt.Fprintf(&seen, " %s (%s) %s.", each.ID, each.Title, state)
	}
	return seen.String()
}

// Stop ends a command that goes on in the background.
func (s *Shell) Stop(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, each := range s.kept {
		if each.ID == id && each.endedAt.IsZero() {
			each.stop()
		}
	}
}

// Close ends everything that still runs.
func (s *Shell) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, each := range s.kept {
		if each.endedAt.IsZero() {
			each.stop()
		}
	}
}

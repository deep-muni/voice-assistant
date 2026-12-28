package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/deep-muni/voice-assistant/internal/models"
)

// shellPatience is how long the user waits for a command before it goes on in the background.
const shellPatience = 15 * time.Second

// Shell runs commands and scripts, after a yes unless they only read.
type Shell struct {
	patience   time.Duration
	background *Background
}

// NewShell keeps what takes long with the other jobs.
func NewShell(background *Background) *Shell {
	return &Shell{patience: shellPatience, background: background}
}

func (s *Shell) Offers() []models.Tool {
	return []models.Tool{{
		Name:        "run_command",
		Description: "Run a command or script in the user's own shell, with their aliases. Looking something up, such as with ls, cat, grep or git log, runs without a question when it is written plainly: whole names of files, no wildcards, brackets, variables or redirects. One that keeps running, such as a server, goes on in the background. When you don't know the command for something, look for it yourself first, such as with alias | grep, before you ask the user. They speak, so a name like startserver reaches you as separate words: look up how it is written. Prefer the tool of a single program (run_ and its name) when there is one.",
		Parameters: object(map[string]any{
			"command":     map[string]any{"type": "string", "description": "The command line"},
			"purpose":     map[string]any{"type": "string", "description": purposeIs},
			"in_terminal": map[string]any{"type": "boolean", "description": "Run it in a new terminal window that the user sees and can go on in. Set it when they want something run in a terminal and none is open. For typing in one that is open, read_window it and use type_text. For an empty terminal, open the app. You can't follow or stop it then."},
		}, "command", "purpose"),
		Demanding: true,
	}}
}

func (s *Shell) Use(ctx context.Context, call models.Call, agreed string) (Result, error) {
	var asked struct {
		Command    string `json:"command"`
		Purpose    string `json:"purpose"`
		InTerminal bool   `json:"in_terminal"`
	}
	if err := json.Unmarshal(call.Arguments, &asked); err != nil || strings.TrimSpace(asked.Command) == "" {
		return Result{Text: `Nothing was done: "command" has to be the command line as text.`, ForModel: true}, nil
	}
	question, onlyReads, err := ToRun(asked.Purpose, asked.Command)
	if err != nil {
		return Result{Text: err.Error(), ForModel: true}, nil
	}
	if err := question.Unless(agreed); err != nil && !onlyReads {
		return Result{}, err
	}
	if asked.InTerminal {
		return s.runInTerminal(asked.Command)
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
		id := s.background.keep(asked.Purpose, keepWriting(started), started.outcome())
		return Result{Text: "It goes on in the background as " + id + ". The user is told by itself when it ends, but a server never ends: use " + tellWhen + " to have them told when it is up. So far it said:\n" + started.soFar(), ForModel: true}, nil
	}
	return started.result(), nil
}

// ToRun gives the question to ask before a shell runs a line, unless the line only reads, and an error for what never runs.
func ToRun(purpose, line string) (question NeedsYes, onlyReads bool, err error) {
	if wiping.MatchString(line) {
		return NeedsYes{}, false, errRefused
	}
	return asking(purpose, line), changesNothing(line), nil
}

func (s *Shell) runInTerminal(line string) (Result, error) {
	commandLine, err := inTerminal(line)
	if err != nil {
		return Result{}, err
	}
	if err := s.background.show(commandLine); err != nil {
		return Result{}, fmt.Errorf("open a terminal: %w", err)
	}
	return Result{Text: "It was started in a new terminal window, which the user sees. How it goes is only shown there: read that window if you need to know.", ForModel: true}, nil
}

// usersShell is interactive, because aliases and most changes to the PATH are only read then.
func usersShell(line string) *exec.Cmd {
	if shell := os.Getenv("SHELL"); shell != "" {
		return exec.Command(shell, "-ic", line)
	}
	return exec.Command("sh", "-c", line)
}

// commandJob is a command that takes long. What it writes also goes to a file, so that it can be shown in a terminal.
type commandJob struct {
	*program
	written string
}

func keepWriting(started *program) *commandJob {
	job := &commandJob{program: started}
	// Only its owner may read a temporary file.
	file, err := os.CreateTemp("", "jarvis-*.log")
	if err != nil {
		slog.Warn("a command can't be shown while it runs", "error", err)
		return job
	}
	job.written = file.Name()
	started.output.copyTo(file)
	go func() {
		<-started.ended
		file.Close()
		os.Remove(job.written)
	}()
	return job
}

func (c *commandJob) SoFar() string { return c.soFar() }
func (c *commandJob) Stop()         { c.stop() }
func (c *commandJob) Leave()        { c.stop() }

func (c *commandJob) Watching() []string {
	select {
	case <-c.ended:
		return nil
	default:
	}
	if c.written == "" {
		return nil
	}
	return []string{"tail", "-n", "+1", "-f", c.written}
}

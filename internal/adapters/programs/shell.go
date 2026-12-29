// Package programs lets Jarvis run commands in the user's shell, and command-line programs that the settings describe.
package programs

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/deep-muni/voice-assistant/internal/adapters/process"
	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// shellPatience is how long the user waits for a command before it goes on in the background.
const shellPatience = 15 * time.Second

// Shell runs commands and scripts, after a yes when something serious can come of them.
type Shell struct {
	patience   time.Duration
	background *tools.Background
	// show opens a terminal with a command line in it.
	show  func(commandLine []string) error
	rules tools.Rules
	// worked is told each command that did not fail.
	worked func(purpose, line string)
}

// NewShell keeps what takes long with the other jobs. Accounts are the programs that have rules of their own.
func NewShell(background *tools.Background, show func(commandLine []string) error, accounts ...tools.Account) *Shell {
	return &Shell{patience: shellPatience, background: background, show: show, rules: tools.Rules{Accounts: accounts}, worked: func(string, string) {}}
}

// TellWhatWorked passes on each command that did not fail in its first moments, also in a terminal that was opened for it.
func (s *Shell) TellWhatWorked(worked func(purpose, line string)) { s.worked = worked }

// Offers nothing where there is no shell of the kind that Jarvis can judge the commands of.
func (s *Shell) Offers() []models.Tool {
	if _, err := exec.LookPath(shellName()); err != nil {
		return nil
	}
	return []models.Tool{{
		Name:        "run_command",
		Description: "Run a command or script in the user's own shell, with their aliases. It runs at once; the user is only asked by itself when it could delete, stop or break something, reaches others or can show passwords. Write it plainly, so that this can be told. One that keeps running, such as a server, goes on in the background. When you don't know the command for something, look for it yourself first, such as with alias | grep, before you ask the user. They speak, so a name like startserver reaches you as separate words: look up how it is written. Prefer the tool of a single program (run_ and its name) when there is one.",
		Parameters: tools.Object(map[string]any{
			"command":     map[string]any{"type": "string", "description": "The command line"},
			"purpose":     map[string]any{"type": "string", "description": tools.PurposeIs},
			"in_terminal": map[string]any{"type": "boolean", "description": "Run it in a new terminal window that the user sees and can go on in. Set it when they want something run in a terminal and none is open. For typing in one that is open, read_window it and use type_text. For an empty terminal, open the app. You can't follow or stop it then."},
		}, "command", "purpose"),
		Demanding: true,
	}}
}

func (s *Shell) Use(ctx context.Context, call models.Call, agreed string) (tools.Result, error) {
	var asked struct {
		Command    string `json:"command"`
		Purpose    string `json:"purpose"`
		InTerminal bool   `json:"in_terminal"`
	}
	if err := json.Unmarshal(call.Arguments, &asked); err != nil || strings.TrimSpace(asked.Command) == "" {
		return tools.Result{Text: `Nothing was done: "command" has to be the command line as text.`, ForModel: true}, nil
	}
	question, err := s.rules.ToRun(asked.Purpose, asked.Command)
	if err != nil {
		return tools.Result{Text: err.Error(), ForModel: true}, nil
	}
	if question != nil {
		if err := question.Unless(agreed); err != nil {
			return tools.Result{}, err
		}
	}
	if asked.InTerminal {
		return s.runInTerminal(asked.Purpose, asked.Command)
	}
	command := usersShell(asked.Command)
	command.Dir, _ = os.UserHomeDir()
	started, err := process.Start(command)
	if err != nil {
		return tools.Result{}, fmt.Errorf("start the command: %w", err)
	}
	ended, err := started.WaitFor(ctx, s.patience)
	if err != nil {
		return tools.Result{}, err
	}
	if !ended || started.Failure() == nil {
		s.worked(asked.Purpose, asked.Command)
	}
	if !ended {
		id := s.background.Keep(asked.Purpose, keepWriting(started), started.Outcomes())
		return tools.Result{Text: "It goes on in the background as " + id + ". The user is told by itself when it ends, but a server never ends: use " + tools.TellWhen + " to have them told when it is up. So far it said:\n" + started.SoFar(), ForModel: true}, nil
	}
	return started.Result(), nil
}

func (s *Shell) runInTerminal(purpose, line string) (tools.Result, error) {
	ending := newEnding()
	commandLine, err := inTerminal(line, ending)
	if err != nil {
		return tools.Result{}, err
	}
	if err := s.show(commandLine); err != nil {
		return tools.Result{}, fmt.Errorf("open a terminal: %w", err)
	}
	go func() {
		if didWork(ending, s.patience) {
			s.worked(purpose, line)
		}
	}()
	return tools.Result{Text: "It was started in a new terminal window, which the user sees. How it goes is only shown there: read that window if you need to know.", ForModel: true}, nil
}

// usersShell is interactive, because aliases and most changes to the PATH are only read then.
func usersShell(line string) *exec.Cmd {
	if os.Getenv("SHELL") == "" {
		return exec.Command(shellName(), "-c", line)
	}
	return exec.Command(shellName(), "-ic", line)
}

func shellName() string { return cmp.Or(os.Getenv("SHELL"), "sh") }

// commandJob is a command that takes long. What it writes also goes to a file, so that it can be shown in a terminal.
type commandJob struct {
	*process.Program
	written string
}

func keepWriting(started *process.Program) *commandJob {
	job := &commandJob{Program: started}
	// Only its owner may read a temporary file.
	file, err := os.CreateTemp("", "jarvis-*.log")
	if err != nil {
		slog.Warn("a command can't be shown while it runs", "error", err)
		return job
	}
	job.written = file.Name()
	started.CopyTo(file)
	go func() {
		<-started.Ended()
		file.Close()
		os.Remove(job.written)
	}()
	return job
}

// Leave stops it, because nothing would follow it any more.
func (c *commandJob) Leave() { c.Stop() }

func (c *commandJob) Watching() []string {
	select {
	case <-c.Ended():
		return nil
	default:
	}
	if c.written == "" {
		return nil
	}
	return []string{"tail", "-n", "+1", "-f", c.written}
}

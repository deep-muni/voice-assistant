// Package process runs programs whose output can be read while they run.
package process

import (
	"context"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

const mostKept = 4 * tools.LongestResult

// Program is a started command whose output can be read while it runs.
type Program struct {
	command *exec.Cmd
	output  latest
	ended   chan struct{}
	err     error
}

func Start(command *exec.Cmd) (*Program, error) {
	started := &Program{command: command, ended: make(chan struct{})}
	command.Stdout, command.Stderr = &started.output, &started.output
	command.WaitDelay = time.Second
	ownGroup(command)
	if err := command.Start(); err != nil {
		return nil, err
	}
	go func() {
		started.err = command.Wait()
		close(started.ended)
	}()
	return started, nil
}

// WaitFor reports whether the program ended in time. It is stopped when ctx is cancelled.
func (p *Program) WaitFor(ctx context.Context, patience time.Duration) (ended bool, err error) {
	select {
	case <-p.ended:
		return true, nil
	case <-time.After(patience):
		return false, nil
	case <-ctx.Done():
		p.Stop()
		return false, ctx.Err()
	}
}

// Stop ends the program and everything it started.
func (p *Program) Stop() { killGroup(p.command) }

// SoFar is what a program that still runs has said.
func (p *Program) SoFar() string { return tools.Newest(strings.TrimSpace(p.output.String())) }

// Result is only for a program that ended.
func (p *Program) Result() tools.Result {
	text := strings.TrimSpace(p.output.String())
	if p.err != nil {
		return tools.Result{Text: "It failed: " + p.err.Error() + "\n" + tools.Newest(text), ForModel: true}
	}
	if text == "" {
		text = "It worked and said nothing."
	}
	return tools.Result{Text: tools.Presentable(text), ForModel: true}
}

// Ended closes when the program ends.
func (p *Program) Ended() <-chan struct{} { return p.ended }

// Failure is why a program that ended did not work, or nil.
func (p *Program) Failure() error { return p.err }

// CopyTo also writes what the program says to a file, beginning with what was kept.
func (p *Program) CopyTo(file io.Writer) { p.output.copyTo(file) }

// Outcomes gives one, which arrives when the program ends.
func (p *Program) Outcomes() <-chan tools.Outcome {
	outcomes := make(chan tools.Outcome)
	go func() {
		defer close(outcomes)
		<-p.ended
		outcomes <- tools.Outcome{Said: p.Result().Text}
	}()
	return outcomes
}

// latest keeps the last part of what is written to it.
type latest struct {
	mu   sync.Mutex
	kept []byte
	copy io.Writer
}

// copyTo also writes everything to a file, beginning with what was kept.
func (l *latest) copyTo(file io.Writer) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.copy = file
	l.writeCopy(l.kept)
}

func (l *latest) writeCopy(more []byte) {
	if l.copy == nil {
		return
	}
	if _, err := l.copy.Write(more); err != nil {
		slog.Warn("what a command says is no longer shown", "error", err)
		l.copy = nil
	}
}

func (l *latest) Write(more []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.writeCopy(more)
	l.kept = append(l.kept, more...)
	if extra := len(l.kept) - mostKept; extra > 0 {
		l.kept = append([]byte(nil), l.kept[extra:]...)
	}
	return len(more), nil
}

func (l *latest) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return string(l.kept)
}

package tools

import (
	"context"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const mostKept = 4 * longestResult

// program is a started command whose output can be read while it runs.
type program struct {
	command *exec.Cmd
	output  latest
	ended   chan struct{}
	err     error
}

func start(command *exec.Cmd) (*program, error) {
	started := &program{command: command, ended: make(chan struct{})}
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

// waitFor reports whether the program ended in time. It is stopped when ctx is cancelled.
func (p *program) waitFor(ctx context.Context, patience time.Duration) (ended bool, err error) {
	select {
	case <-p.ended:
		return true, nil
	case <-time.After(patience):
		return false, nil
	case <-ctx.Done():
		p.stop()
		return false, ctx.Err()
	}
}

// stop ends the program and everything it started.
func (p *program) stop() { killGroup(p.command) }

// soFar is what a program that still runs has said.
func (p *program) soFar() string { return newest(strings.TrimSpace(p.output.String())) }

// result is only for a program that ended.
func (p *program) result() Result {
	text := strings.TrimSpace(p.output.String())
	if p.err != nil {
		return Result{Text: "It failed: " + p.err.Error() + "\n" + newest(text), ForModel: true}
	}
	if text == "" {
		text = "It worked and said nothing."
	}
	return Result{Text: Presentable(text), ForModel: true}
}

// outcome arrives when the program ends.
func (p *program) outcome() <-chan Outcome {
	outcomes := make(chan Outcome)
	go func() {
		defer close(outcomes)
		<-p.ended
		outcomes <- Outcome{Said: p.result().Text}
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

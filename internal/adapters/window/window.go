// Package window shows the state of Jarvis in a window, and passes on what the user pressed there.
package window

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"sync"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/screen"
)

const (
	openWait       = 20 * time.Second
	longestRequest = 1000
)

// Press is something the user did in the window.
type Press struct {
	Did  string `json:"did"`
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Window is a separate small program: it gets each state as a line of JSON and answers with what the user pressed.
type Window struct {
	command *exec.Cmd
	presses chan Press

	mu    sync.Mutex
	input io.WriteCloser
}

// OpenWindow starts the window and returns once it can be seen.
func OpenWindow(command ...string) (*Window, error) {
	return openWindow(openWait, command...)
}

func openWindow(wait time.Duration, command ...string) (*Window, error) {
	started := exec.Command(command[0], command[1:]...)
	input, err := started.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := started.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := started.Start(); err != nil {
		return nil, fmt.Errorf("start the window: %w", err)
	}
	window := &Window{command: started, input: input, presses: make(chan Press)}
	ready := make(chan error, 1)
	go window.read(output, ready)
	select {
	case err = <-ready:
	case <-time.After(wait):
		err = errors.New("the window did not open in time")
	}
	if err != nil {
		window.Close()
		return nil, err
	}
	return window, nil
}

// Presses closes when the window does.
func (w *Window) Presses() <-chan Press { return w.presses }

func (w *Window) Show(state screen.State) { w.send(state) }

// Hear makes the orb move with a sound, from 0 for silence to 1.
func (w *Window) Hear(level float64) {
	w.send(struct {
		Level float64 `json:"level"`
	}{level})
}

func (w *Window) send(message any) {
	line, err := json.Marshal(message)
	if err != nil {
		slog.Error("could not describe the screen", "error", err)
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, err := w.input.Write(append(line, '\n')); err != nil {
		slog.Warn("the window is gone", "error", err)
	}
}

// Close asks the window to close, which it does when its input ends.
func (w *Window) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.input.Close()
	// It may have ended already, which is what we want.
	_ = w.command.Process.Kill()
}

// read reports on ready first: nil when the window opened, or what went wrong.
func (w *Window) read(output io.Reader, ready chan<- error) {
	defer close(w.presses)
	lines := bufio.NewScanner(output)
	if !lines.Scan() {
		// How it ended says less than the fact that it did.
		_ = w.command.Wait()
		ready <- errors.New("the window closed before it opened")
		return
	}
	first, err := understand(lines.Bytes())
	if err == nil && first.Did != "ready" {
		err = errors.New(first.Text)
	}
	ready <- err
	for err == nil && lines.Scan() {
		press, problem := understand(lines.Bytes())
		if problem != nil {
			slog.Warn("the window sent something unexpected", "error", problem)
			continue
		}
		w.presses <- press
	}
	_ = w.command.Wait()
}

func understand(line []byte) (Press, error) {
	var press Press
	if err := json.Unmarshal(line, &press); err != nil {
		return Press{}, err
	}
	if len(press.Text) > longestRequest {
		return Press{}, errors.New("the request is too long")
	}
	return press, nil
}

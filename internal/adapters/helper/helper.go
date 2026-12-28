// Package helper talks to the desktop helper: a small program, written for one operating system, that does the actual work on
// its screen. Both speak JSON, one line for each request and one for its answer, so any system can have its own.
package helper

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/commands"
	"github.com/deep-muni/voice-assistant/internal/core/desktop"
)

const answerWait = 15 * time.Second

// Helper is the small program, written for one operating system, that does the actual work.
// It gets one line of JSON for each request and answers with one line.
type Helper struct {
	command []string

	mu      sync.Mutex
	running *process
	lastID  int
}

type process struct {
	command *exec.Cmd
	input   io.WriteCloser
	answers chan reply
}

type request struct {
	ID     int    `json:"id"`
	Action string `json:"action"`
	App    string `json:"app,omitempty"`
	Window int64  `json:"window,omitempty"`
	Value  string `json:"value,omitempty"`
	// Element is the number of something in the window, and Expected the name it had.
	Element  int    `json:"element,omitempty"`
	Expected string `json:"expected,omitempty"`
	Points   []int  `json:"points,omitempty"`
	// Terminal means that it is meant for a terminal.
	Terminal bool `json:"terminal,omitempty"`
}

type reply struct {
	ID              int               `json:"id"`
	Error           string            `json:"error"`
	Apps            []desktop.App     `json:"apps"`
	Windows         []desktop.Window  `json:"windows"`
	Elements        []desktop.Element `json:"elements"`
	Volume          int               `json:"volume"`
	Appeared        bool              `json:"appeared"`
	Picture         desktop.Picture   `json:"picture"`
	MicrophoneUsers []string          `json:"microphoneUsers"`
	Played          []byte            `json:"played"`
}

// NewHelper takes the command that starts the helper.
func NewHelper(command ...string) *Helper {
	return &Helper{command: command}
}

func (h *Helper) Apps(ctx context.Context, fresh bool) ([]desktop.App, error) {
	value := ""
	if fresh {
		value = "fresh"
	}
	answer, err := h.ask(ctx, request{Action: "apps", Value: value})
	return answer.Apps, err
}

func (h *Helper) Open(ctx context.Context, app desktop.App) error {
	_, err := h.ask(ctx, request{Action: "open", App: app.ID})
	return err
}

func (h *Helper) Browse(ctx context.Context, address string) error {
	_, err := h.ask(ctx, request{Action: "browse", Value: address})
	return err
}

func (h *Helper) Windows(ctx context.Context) ([]desktop.Window, error) {
	answer, err := h.ask(ctx, request{Action: "windows"})
	return answer.Windows, err
}

func (h *Helper) BringToFront(ctx context.Context, window desktop.Window) error {
	_, err := h.ask(ctx, request{Action: "front", Window: window.ID})
	return err
}

func (h *Helper) Arrange(ctx context.Context, window desktop.Window, place string) error {
	_, err := h.ask(ctx, request{Action: "arrange", Window: window.ID, Value: place})
	return err
}

func (h *Helper) Close(ctx context.Context, window desktop.Window) error {
	_, err := h.ask(ctx, request{Action: "close", Window: window.ID})
	return err
}

func (h *Helper) Read(ctx context.Context, window desktop.Window) ([]desktop.Element, error) {
	answer, err := h.ask(ctx, request{Action: "read", Window: window.ID})
	return answer.Elements, err
}

func (h *Helper) Click(ctx context.Context, window desktop.Window, element desktop.Element, how string, place []int) error {
	_, err := h.ask(ctx, request{Action: "click", Window: window.ID, Element: element.Number, Expected: element.Name, Value: how, Points: place})
	return err
}

func (h *Helper) Type(ctx context.Context, window desktop.Window, element desktop.Element, text string, isTerminal bool) error {
	_, err := h.ask(ctx, request{Action: "type", Window: window.ID, Element: element.Number, Expected: element.Name, Value: text, Terminal: isTerminal})
	return err
}

func (h *Helper) Press(ctx context.Context, window desktop.Window, keys string, isTerminal bool) error {
	_, err := h.ask(ctx, request{Action: "press", Window: window.ID, Value: keys, Terminal: isTerminal})
	return err
}

// Draw reports whether something new can be seen where the line should be.
func (h *Helper) Draw(ctx context.Context, window desktop.Window, element desktop.Element, points []int) (appeared bool, err error) {
	answer, err := h.ask(ctx, request{Action: "drag", Window: window.ID, Element: element.Number, Expected: element.Name, Points: points})
	return answer.Appeared, err
}

func (h *Helper) Scroll(ctx context.Context, window desktop.Window, element desktop.Element, direction string) error {
	_, err := h.ask(ctx, request{Action: "scroll", Window: window.ID, Element: element.Number, Value: direction})
	return err
}

func (h *Helper) ChangeWallpaper(ctx context.Context) error {
	_, err := h.ask(ctx, request{Action: "wallpaper"})
	return err
}

func (h *Helper) SwitchDesktop(ctx context.Context, direction string) error {
	_, err := h.ask(ctx, request{Action: "desktop", Value: direction})
	return err
}

func (h *Helper) ChangeVolume(ctx context.Context, change string) (int, error) {
	answer, err := h.ask(ctx, request{Action: "volume", Value: change})
	return answer.Volume, err
}

// MicrophoneUsers names the apps that are recording right now.
func (h *Helper) MicrophoneUsers(ctx context.Context) ([]string, error) {
	answer, err := h.ask(ctx, request{Action: "microphone"})
	return answer.MicrophoneUsers, err
}

// Played is the sound of the speakers up to now, 16000 samples a second, or nothing when they were silent.
// The helper remembers it from the first time it is asked.
func (h *Helper) Played(ctx context.Context, last time.Duration) ([]float32, error) {
	answer, err := h.ask(ctx, request{Action: "played", Value: strconv.FormatInt(last.Milliseconds(), 10)})
	samples := make([]float32, len(answer.Played)/2)
	for i := range samples {
		samples[i] = float32(int16(binary.LittleEndian.Uint16(answer.Played[2*i:]))) / -math.MinInt16
	}
	return samples, err
}

// Start gets the helper ready, so the first request does not wait for it.
func (h *Helper) Start() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.start()
}

// Stop ends the helper.
func (h *Helper) Stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stop()
}

// ask never repeats a request: doing something twice is worse than saying it failed.
func (h *Helper) ask(ctx context.Context, question request) (reply, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.start(); err != nil {
		return reply{}, err
	}
	h.lastID++
	question.ID = h.lastID
	line, err := json.Marshal(question)
	if err != nil {
		return reply{}, err
	}
	if _, err := h.running.input.Write(append(line, '\n')); err != nil {
		h.stop()
		return reply{}, fmt.Errorf("desktop helper, %s: %w", question.Action, err)
	}
	return h.answer(ctx, question)
}

func (h *Helper) answer(ctx context.Context, question request) (reply, error) {
	ctx, cancel := context.WithTimeout(ctx, answerWait)
	defer cancel()
	select {
	case answer, open := <-h.running.answers:
		if !open || answer.ID != question.ID {
			h.stop()
			return reply{}, fmt.Errorf("desktop helper, %s: it stopped unexpectedly", question.Action)
		}
		if answer.Error != "" {
			return reply{}, failureOf(question.Action, answer.Error)
		}
		return answer, nil
	case <-ctx.Done():
		h.stop()
		return reply{}, fmt.Errorf("desktop helper, %s: %w", question.Action, ctx.Err())
	}
}

func (h *Helper) start() error {
	if h.running != nil {
		return nil
	}
	command := exec.Command(h.command[0], h.command[1:]...)
	input, err := command.StdinPipe()
	if err != nil {
		return err
	}
	output, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return fmt.Errorf("start the desktop helper: %w", err)
	}
	h.running = &process{command: command, input: input, answers: make(chan reply, 1)}
	go read(output, h.running)
	return nil
}

func (h *Helper) stop() {
	if h.running == nil {
		return
	}
	h.running.input.Close()
	// It may have ended already, which is what we want.
	_ = h.running.command.Process.Kill()
	h.running = nil
}

func read(output io.Reader, from *process) {
	defer close(from.answers)
	decoder := json.NewDecoder(bufio.NewReader(output))
	for {
		var answer reply
		if decoder.Decode(&answer) != nil {
			// Waiting frees the process; how it ended is already reported by the closed channel.
			_ = from.command.Wait()
			return
		}
		from.answers <- answer
	}
}

// Picture is taken of one window only, never of what covers it.
func (h *Helper) Picture(ctx context.Context, window desktop.Window) (desktop.Picture, error) {
	answer, err := h.ask(ctx, request{Action: "picture", Window: window.ID})
	return answer.Picture, err
}

// technical failures begin with the name of what went wrong in the desktop helper, such as "IOException: ".
var technical = regexp.MustCompile(`^\w+: `)

func failureOf(action, told string) error {
	if technical.MatchString(told) {
		return fmt.Errorf("desktop helper, %s: %s", action, told)
	}
	return commands.Explained(told)
}

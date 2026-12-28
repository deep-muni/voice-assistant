package speech

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/voice"
)

const (
	// The program gives up on the service sooner than this by itself.
	onlinePatience = 15 * time.Second
	loudest        = 32767
)

// OnlineVoice reads text aloud with a service on the internet, through a small program that keeps running.
// The program gets one line of JSON for each text and answers with one line.
type OnlineVoice struct {
	folder  string
	command []string

	mu      sync.Mutex
	running *reader
}

type reader struct {
	command *exec.Cmd
	input   io.WriteCloser
	answers *json.Decoder
}

type readAloud struct {
	Rate  int    `json:"rate"`
	Sound string `json:"sound"`
	Error string `json:"error"`
}

// NewOnlineVoice takes the program that reads aloud and what it is started with. Relative paths begin at the folder.
func NewOnlineVoice(folder string, command ...string) *OnlineVoice {
	return &OnlineVoice{folder: folder, command: command}
}

func (v *OnlineVoice) Speak(ctx context.Context, text string) (voice.Speech, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.start(); err != nil {
		return voice.Speech{}, fmt.Errorf("start the online voice: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, onlinePatience)
	defer cancel()
	// Ending the program is what ends the waiting below.
	program := v.running.command.Process
	stopWaiting := context.AfterFunc(ctx, func() { _ = program.Kill() })
	answer, err := v.running.ask(text)
	if !stopWaiting() {
		err = ctx.Err()
	}
	if err != nil {
		v.stop()
		return voice.Speech{}, fmt.Errorf("online voice: %w", err)
	}
	return answer.speech()
}

func (v *OnlineVoice) Close() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.stop()
}

func (v *OnlineVoice) start() error {
	if v.running != nil {
		return nil
	}
	command := exec.Command(v.command[0], v.command[1:]...)
	command.Dir = v.folder
	input, err := command.StdinPipe()
	if err != nil {
		return err
	}
	output, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return err
	}
	v.running = &reader{command: command, input: input, answers: json.NewDecoder(output)}
	return nil
}

func (v *OnlineVoice) stop() {
	if v.running == nil {
		return
	}
	// It may have ended already, which is what we want.
	_ = v.running.command.Process.Kill()
	_ = v.running.command.Wait()
	v.running = nil
}

func (r *reader) ask(text string) (readAloud, error) {
	var answer readAloud
	if err := json.NewEncoder(r.input).Encode(map[string]string{"text": text}); err != nil {
		return answer, err
	}
	return answer, r.answers.Decode(&answer)
}

func (a readAloud) speech() (voice.Speech, error) {
	if a.Error != "" {
		return voice.Speech{}, fmt.Errorf("online voice: %s", a.Error)
	}
	raw, err := base64.StdEncoding.DecodeString(a.Sound)
	if err != nil {
		return voice.Speech{}, fmt.Errorf("online voice: %w", err)
	}
	if a.Rate <= 0 || len(raw) < 2 {
		return voice.Speech{}, errors.New("online voice: it sent no sound")
	}
	sound := make([]float32, len(raw)/2)
	for i := range sound {
		sound[i] = float32(int16(binary.LittleEndian.Uint16(raw[2*i:]))) / loudest
	}
	return voice.Speech{Sound: sound, Rate: a.Rate}, nil
}

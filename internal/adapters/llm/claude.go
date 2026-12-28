package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"sync"

	"github.com/deep-muni/voice-assistant/internal/core/models"
)

const (
	claudeProgram = "claude"

	howToCall = `

You can use these tools, given as JSON:
%s
To call a tool, reply with only this JSON and nothing around it: {"name": "<tool>", "arguments": {...}}
For several calls, write one such line for each.`

	howToRead = "This is the conversation so far, one message a line, as JSON. \"tool\" tells how a call went. Reply to the last message.\n"
)

// claudeCode asks the Claude Code program, which signs in by itself. It gets none of its own tools, so it can only answer.
// Starting it takes about as long as answering, so the one for the next question is started ahead.
type claudeCode struct {
	setting Setting
	lock    sync.Mutex
	waiting *claudeProcess
}

func newClaudeCode(setting Setting) (models.Model, error) {
	return &claudeCode{setting: setting}, nil
}

func (c *claudeCode) Ask(ctx context.Context, question models.Question) (models.Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, c.setting.wait())
	defer cancel()
	instructions, conversation, err := claudeWords(question)
	if err != nil {
		return models.Answer{}, err
	}
	process := c.takeWaiting(instructions)
	go c.prepare(instructions)
	if process != nil {
		if text, err := process.ask(ctx, conversation); err == nil {
			return answerIn(text)
		}
		// It may have ended while it waited, so a fresh one gets the question once more.
	}
	if ctx.Err() != nil {
		return models.Answer{}, ctx.Err()
	}
	process, err = c.start(instructions)
	if err != nil {
		return models.Answer{}, err
	}
	text, err := process.ask(ctx, conversation)
	if err != nil {
		return models.Answer{}, err
	}
	return answerIn(text)
}

func (c *claudeCode) takeWaiting(instructions string) *claudeProcess {
	c.lock.Lock()
	defer c.lock.Unlock()
	process := c.waiting
	c.waiting = nil
	if process != nil && process.instructions != instructions {
		process.stop()
		return nil
	}
	return process
}

func (c *claudeCode) prepare(instructions string) {
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.waiting != nil {
		return
	}
	process, err := c.start(instructions)
	if err != nil {
		slog.Warn("could not start Claude Code ahead", "error", err)
		return
	}
	c.waiting = process
}

func (c *claudeCode) start(instructions string) (*claudeProcess, error) {
	command := exec.Command(claudeProgram, c.arguments(instructions)...)
	// Away from any project, whose files Claude Code would read.
	command.Dir = os.TempDir()
	input, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("start Claude Code: %w", err)
	}
	return &claudeProcess{instructions: instructions, command: command, input: input, output: output}, nil
}

// claudeProcess is one started Claude Code. It answers one question; when Jarvis ends, its input closes and it ends too.
type claudeProcess struct {
	instructions string
	command      *exec.Cmd
	input        io.WriteCloser
	output       io.Reader
}

type claudeEvent struct {
	Type   string `json:"type"`
	Failed bool   `json:"is_error"`
	Text   string `json:"result"`
}

func (p *claudeProcess) ask(ctx context.Context, conversation []claudePart) (string, error) {
	defer p.stop()
	defer context.AfterFunc(ctx, p.kill)()
	question := map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": conversation}}
	if err := errors.Join(json.NewEncoder(p.input).Encode(question), p.input.Close()); err != nil {
		return "", fmt.Errorf("ask Claude Code: %w", err)
	}
	events := json.NewDecoder(p.output)
	for {
		var event claudeEvent
		if err := events.Decode(&event); err != nil {
			return "", errors.Join(ctx.Err(), fmt.Errorf("claude Code ended without an answer; is it signed in? %w", err))
		}
		if event.Type != "result" {
			continue
		}
		if event.Failed {
			return "", errors.New("claude Code could not answer; it may be signed out or at its limit")
		}
		return event.Text, nil
	}
}

func (p *claudeProcess) kill() { _ = p.command.Process.Kill() }

func (p *claudeProcess) stop() {
	p.kill()
	go func() { _ = p.command.Wait() }()
}

func (c *claudeCode) arguments(instructions string) []string {
	arguments := []string{
		"--print", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--model", c.setting.Model, "--system-prompt", instructions,
		"--tools", "", "--setting-sources", "", "--strict-mcp-config", "--disable-slash-commands", "--no-session-persistence",
	}
	if c.setting.Reasoning != "" {
		arguments = append(arguments, "--effort", c.setting.Reasoning)
	}
	return arguments
}

func claudeWords(question models.Question) (instructions string, conversation []claudePart, err error) {
	instructions = question.Instructions
	if len(question.Tools) > 0 {
		functions := make([]chatFunction, len(question.Tools))
		for i, tool := range question.Tools {
			functions[i] = described(tool)
		}
		tools, err := json.Marshal(functions)
		if err != nil {
			return "", nil, err
		}
		instructions += fmt.Sprintf(howToCall, tools)
	}
	var lines bytes.Buffer
	lines.WriteString(howToRead)
	writer := json.NewEncoder(&lines)
	for _, message := range question.Conversation {
		if err := writer.Encode(claudeLine{From: message.From, Text: message.Text, Calls: callsAsWritten(message.Calls)}); err != nil {
			return "", nil, err
		}
	}
	if question.Situation != "" {
		if err := writer.Encode(claudeLine{From: models.Computer, Text: question.Situation}); err != nil {
			return "", nil, err
		}
	}
	conversation = []claudePart{{Type: "text", Text: lines.String()}}
	for _, message := range question.Conversation {
		if message.Picture != nil {
			conversation = append(conversation, claudePart{Type: "image", Source: &claudePicture{Type: "base64", MediaType: "image/png", Data: message.Picture}})
		}
	}
	return instructions, conversation, nil
}

// claudePart is a text or a picture.
type claudePart struct {
	Type   string         `json:"type"`
	Text   string         `json:"text,omitempty"`
	Source *claudePicture `json:"source,omitempty"`
}

type claudePicture struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      []byte `json:"data"`
}

type claudeLine struct {
	From  models.Speaker `json:"from"`
	Text  string         `json:"text,omitempty"`
	Calls []writtenCall  `json:"calls,omitempty"`
}

func callsAsWritten(calls []models.Call) []writtenCall {
	asWritten := make([]writtenCall, len(calls))
	for i, call := range calls {
		asWritten[i] = writtenCall{Name: call.Tool, Arguments: call.Arguments}
	}
	return asWritten
}

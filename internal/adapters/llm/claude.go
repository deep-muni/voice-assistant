package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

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
	howItGoes = "The conversation goes on, in the same way.\n"

	// staysOpen is how long one that answered waits for the conversation to go on.
	staysOpen = time.Minute
)

// claudeCode asks the Claude Code program, which signs in by itself. It gets none of its own tools, so it can only answer.
// Starting it takes about as long as answering, so the one for the next question is started ahead, and one that answered
// is asked again when the next question only adds to the conversation it knows.
type claudeCode struct {
	setting Setting
	lock    sync.Mutex
	waiting *claudeProcess
	open    *claudeProcess
	closing *time.Timer
}

func newClaudeCode(setting Setting) (models.Model, error) {
	return &claudeCode{setting: setting}, nil
}

func (c *claudeCode) Ask(ctx context.Context, question models.Question) (models.Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, c.setting.wait())
	defer cancel()
	asked, err := inClaudeWords(question)
	if err != nil {
		return models.Answer{}, err
	}
	if process, news := c.takeOpen(asked); process != nil {
		if answer, err := c.askOn(ctx, process, asked, howItGoes, news); err == nil {
			return answer, nil
		}
		// It may have ended meanwhile, so another one gets the whole question.
	}
	process := c.takeWaiting(asked.instructions)
	go c.prepare(asked.instructions)
	if process != nil && ctx.Err() == nil {
		if answer, err := c.askOn(ctx, process, asked, howToRead, asked.all()); err == nil {
			return answer, nil
		}
	}
	if ctx.Err() != nil {
		return models.Answer{}, ctx.Err()
	}
	process, err = c.start(asked.instructions)
	if err != nil {
		return models.Answer{}, err
	}
	return c.askOn(ctx, process, asked, howToRead, asked.all())
}

// askOn sends what a process does not know yet. One that answered stays open, and any other is stopped.
func (c *claudeCode) askOn(ctx context.Context, process *claudeProcess, asked claudeQuestion, heading string, news []claudeMessage) (models.Answer, error) {
	text, err := process.ask(ctx, asParts(heading, news))
	if err != nil {
		process.stop()
		return models.Answer{}, err
	}
	answer, err := answerIn(text)
	if err == nil {
		process.said, err = inClaudeLine(models.Message{From: models.Assistant, Text: answer.Text, Calls: answer.Calls})
	}
	if err != nil {
		process.stop()
		return models.Answer{}, err
	}
	process.knows = asked
	c.keepOpen(process)
	return answer, nil
}

func (c *claudeCode) keepOpen(process *claudeProcess) {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.closeOpen()
	c.open = process
	c.closing = time.AfterFunc(staysOpen, func() {
		c.lock.Lock()
		defer c.lock.Unlock()
		if c.open == process {
			c.closeOpen()
		}
	})
}

func (c *claudeCode) closeOpen() {
	if c.open == nil {
		return
	}
	c.closing.Stop()
	c.open.stop()
	c.open = nil
}

// takeOpen gives the process that knows the beginning of the conversation, with what is new to it.
func (c *claudeCode) takeOpen(asked claudeQuestion) (process *claudeProcess, news []claudeMessage) {
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.open == nil {
		return nil, nil
	}
	news, goesOn := asked.after(c.open.knows, c.open.said)
	if !goesOn {
		c.closeOpen()
		return nil, nil
	}
	c.closing.Stop()
	process, c.open = c.open, nil
	return process, news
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
	return &claudeProcess{instructions: instructions, command: command, input: input, events: json.NewDecoder(output)}, nil
}

// claudeProcess is one started Claude Code. When Jarvis ends, its input closes and it ends too.
type claudeProcess struct {
	instructions string
	command      *exec.Cmd
	input        io.WriteCloser
	events       *json.Decoder
	// knows is the last question it answered, and said is what it answered.
	knows claudeQuestion
	said  claudeMessage
}

type claudeEvent struct {
	Type   string `json:"type"`
	Failed bool   `json:"is_error"`
	Text   string `json:"result"`
}

func (p *claudeProcess) ask(ctx context.Context, conversation []claudePart) (string, error) {
	defer context.AfterFunc(ctx, p.kill)()
	question := map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": conversation}}
	if err := json.NewEncoder(p.input).Encode(question); err != nil {
		return "", errors.Join(ctx.Err(), fmt.Errorf("ask Claude Code: %w", err))
	}
	for {
		var event claudeEvent
		if err := p.events.Decode(&event); err != nil {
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

// claudeQuestion is a question in the way that Claude Code gets it.
type claudeQuestion struct {
	instructions string
	conversation []claudeMessage
	situation    []claudeMessage
}

// claudeMessage is one line, with the picture that belongs to it.
type claudeMessage struct {
	line    string
	picture []byte
}

func (m claudeMessage) isSame(other claudeMessage) bool {
	return m.line == other.line && (m.picture == nil) == (other.picture == nil)
}

func inClaudeWords(question models.Question) (claudeQuestion, error) {
	asked := claudeQuestion{instructions: question.Instructions}
	if len(question.Tools) > 0 {
		functions := make([]chatFunction, len(question.Tools))
		for i, tool := range question.Tools {
			functions[i] = described(tool)
		}
		tools, err := json.Marshal(functions)
		if err != nil {
			return claudeQuestion{}, err
		}
		asked.instructions += fmt.Sprintf(howToCall, tools)
	}
	for _, message := range question.Conversation {
		line, err := inClaudeLine(message)
		if err != nil {
			return claudeQuestion{}, err
		}
		asked.conversation = append(asked.conversation, line)
	}
	if question.Situation != "" {
		line, err := inClaudeLine(models.Message{From: models.Computer, Text: question.Situation})
		if err != nil {
			return claudeQuestion{}, err
		}
		asked.situation = []claudeMessage{line}
	}
	return asked, nil
}

func inClaudeLine(message models.Message) (claudeMessage, error) {
	line, err := json.Marshal(claudeLine{From: message.From, Text: message.Text, Calls: callsAsWritten(message.Calls)})
	return claudeMessage{line: string(line), picture: message.Picture}, err
}

func (q claudeQuestion) all() []claudeMessage { return slices.Concat(q.conversation, q.situation) }

// after gives what is new since an earlier question and its answer. The conversation does not go on when something in it
// was changed or left out, such as how a window looked before.
func (q claudeQuestion) after(before claudeQuestion, said claudeMessage) (news []claudeMessage, goesOn bool) {
	known := len(before.conversation)
	if q.instructions != before.instructions || len(q.conversation) < known || !slices.EqualFunc(q.conversation[:known], before.conversation, claudeMessage.isSame) {
		return nil, false
	}
	news = q.conversation[known:]
	if len(news) > 0 && news[0].isSame(said) {
		news = news[1:]
	}
	if !slices.EqualFunc(q.situation, before.situation, claudeMessage.isSame) {
		news = slices.Concat(news, q.situation)
	}
	return news, len(news) > 0
}

func asParts(heading string, messages []claudeMessage) []claudePart {
	var lines strings.Builder
	lines.WriteString(heading)
	var pictures []claudePart
	for _, message := range messages {
		lines.WriteString(message.line + "\n")
		if message.picture != nil {
			pictures = append(pictures, claudePart{Type: "image", Source: &claudePicture{Type: "base64", MediaType: "image/png", Data: message.picture}})
		}
	}
	return append([]claudePart{{Type: "text", Text: lines.String()}}, pictures...)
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

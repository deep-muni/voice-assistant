package models

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const largestAnswer = 1 << 20

// openAIStyle talks to any service that copies OpenAI's chat format: Ollama, llama.cpp, Groq and many more.
type openAIStyle struct {
	setting Setting
	web     *http.Client
}

func newOpenAIStyle(setting Setting) *openAIStyle {
	return &openAIStyle{setting: setting, web: &http.Client{Timeout: setting.wait()}}
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Tools       []chatTool    `json:"tools,omitempty"`
	MaxTokens   int           `json:"max_tokens"`
	Reasoning   string        `json:"reasoning_effort,omitempty"`
	Temperature *float64      `json:"temperature,omitempty"`
}

type chatMessage struct {
	Role      string     `json:"role"`
	Content   string     `json:"content"`
	ToolCalls []chatCall `json:"tool_calls,omitempty"`
	CallID    string     `json:"tool_call_id,omitempty"`
}

type chatTool struct {
	Type     string       `json:"type"`
	Function chatFunction `json:"function"`
}

type chatFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type chatCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Function chatCallFunction `json:"function"`
}

type chatCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}

func (o *openAIStyle) Ask(ctx context.Context, question Question) (Answer, error) {
	body, err := json.Marshal(o.request(question))
	if err != nil {
		return Answer{}, err
	}
	address := strings.TrimSuffix(o.setting.Address, "/") + "/chat/completions"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return Answer{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	if key := o.setting.key(); key != "" {
		request.Header.Set("Authorization", "Bearer "+key)
	}
	response, err := o.web.Do(request)
	if err != nil {
		return Answer{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Answer{}, fmt.Errorf("the model's service answered %s", response.Status)
	}
	return readAnswer(io.LimitReader(response.Body, largestAnswer))
}

func (o *openAIStyle) request(question Question) chatRequest {
	messages := []chatMessage{{Role: "system", Content: question.Instructions}}
	for _, message := range question.Conversation {
		messages = append(messages, chatMessage{Role: string(message.From), Content: message.Text, ToolCalls: written(message.Calls), CallID: message.CallID})
	}
	tools := make([]chatTool, len(question.Tools))
	for i, tool := range question.Tools {
		tools[i] = chatTool{Type: "function", Function: chatFunction(tool)}
	}
	return chatRequest{Model: o.setting.Model, Messages: messages, Tools: tools, MaxTokens: o.setting.answerTokens(), Reasoning: o.setting.Reasoning, Temperature: o.setting.Temperature}
}

func written(calls []Call) []chatCall {
	chatCalls := make([]chatCall, len(calls))
	for i, call := range calls {
		chatCalls[i] = chatCall{ID: call.ID, Type: "function", Function: chatCallFunction{Name: call.Tool, Arguments: string(call.Arguments)}}
	}
	return chatCalls
}

func readAnswer(body io.Reader) (Answer, error) {
	var response chatResponse
	if err := json.NewDecoder(body).Decode(&response); err != nil {
		return Answer{}, fmt.Errorf("read the model's answer: %w", err)
	}
	if len(response.Choices) == 0 {
		return Answer{}, errors.New("the model's answer was empty")
	}
	message := response.Choices[0].Message
	answer := Answer{Text: strings.TrimSpace(message.Content)}
	for _, call := range message.ToolCalls {
		answer.Calls = append(answer.Calls, Call{ID: call.ID, Tool: call.Function.Name, Arguments: json.RawMessage(call.Function.Arguments)})
	}
	if call, isCall := writtenOut(answer.Text); isCall && len(answer.Calls) == 0 {
		return Answer{Calls: []Call{call}}, nil
	}
	if answer.Text == "" && len(answer.Calls) == 0 {
		return Answer{}, errors.New("the model's answer was empty")
	}
	return answer, nil
}

// writtenOut reads a call that a small model wrote as its answer, instead of making it.
func writtenOut(text string) (Call, bool) {
	var call struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if json.Unmarshal([]byte(text), &call) != nil || call.Name == "" || len(call.Arguments) == 0 {
		return Call{}, false
	}
	return Call{ID: "written", Tool: call.Name, Arguments: call.Arguments}, true
}

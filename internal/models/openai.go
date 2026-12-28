package models

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
)

const largestAnswer = 1 << 20

// openAIStyle talks to any service that copies OpenAI's chat format: Ollama, llama.cpp, Groq and many more.
type openAIStyle struct {
	setting Setting
	web     *http.Client
}

func newOpenAIStyle(setting Setting) (Model, error) {
	if setting.Address == "" {
		return nil, errors.New("needs an address")
	}
	return &openAIStyle{setting: setting, web: &http.Client{Timeout: setting.wait()}}, nil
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
	for _, message := range slices.Concat(question.Examples, question.Conversation) {
		messages = append(messages, chatMessage{Role: string(message.From), Content: message.Text, ToolCalls: written(message.Calls), CallID: message.CallID})
	}
	// A small model without the demanding tools would only be confused by it.
	if question.Situation != "" && !o.setting.OnlySimpleTools {
		messages = append(messages, chatMessage{Role: "system", Content: question.Situation})
	}
	var tools []chatTool
	for _, tool := range question.Tools {
		if !tool.Demanding || !o.setting.OnlySimpleTools {
			tools = append(tools, chatTool{Type: "function", Function: described(tool)})
		}
	}
	return chatRequest{Model: o.setting.Model, Messages: messages, Tools: tools, MaxTokens: o.setting.answerTokens(), Reasoning: o.setting.Reasoning, Temperature: o.setting.Temperature}
}

func described(tool Tool) chatFunction {
	return chatFunction{Name: tool.Name, Description: tool.Description, Parameters: tool.Parameters}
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
	if len(message.ToolCalls) == 0 {
		return answerIn(message.Content)
	}
	answer := Answer{Text: strings.TrimSpace(message.Content)}
	for _, call := range message.ToolCalls {
		answer.Calls = append(answer.Calls, Call{ID: call.ID, Tool: call.Function.Name, Arguments: json.RawMessage(call.Function.Arguments)})
	}
	return answer, nil
}

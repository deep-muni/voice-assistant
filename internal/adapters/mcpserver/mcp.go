// Package mcpserver offers the tools of MCP servers.
package mcpserver

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

const (
	connectPatience    = 2 * time.Minute
	callPatience       = 90 * time.Second
	longestDescription = 300
)

// ServerSetting describes one MCP server: a program that offers tools in a standard way.
type ServerSetting struct {
	Command []string `toml:"command"`
	// Tools are the ones to use. A model gets slow and confused when there are many.
	Tools []string `toml:"tools"`
	// LeaveOut are details of tools that the model need not know about.
	LeaveOut []string `toml:"leave_out"`
}

// Server is a connection to one MCP server. Its tools are offered once it is connected.
type Server struct {
	name    string
	setting ServerSetting

	mu      sync.Mutex
	session *mcp.ClientSession
	tools   map[string]*mcp.Tool
}

func NewServer(name string, setting ServerSetting) (*Server, error) {
	if len(setting.Command) == 0 || len(setting.Tools) == 0 {
		return nil, fmt.Errorf("[mcp.%s] needs a command and tools", name)
	}
	return &Server{name: name, setting: setting}, nil
}

// Connect starts the server. Jarvis works without it meanwhile, and also when this fails.
func (s *Server) Connect(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, connectPatience)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "jarvis", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: exec.Command(s.setting.Command[0], s.setting.Command[1:]...)}, nil)
	if err != nil {
		return fmt.Errorf("connect to the MCP server %q: %w", s.name, err)
	}
	return s.use(ctx, session)
}

func (s *Server) use(ctx context.Context, session *mcp.ClientSession) error {
	found := map[string]*mcp.Tool{}
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return errors.Join(fmt.Errorf("list the tools of the MCP server %q: %w", s.name, err), session.Close())
		}
		if slices.Contains(s.setting.Tools, tool.Name) {
			found[s.name+"_"+tool.Name] = tool
		}
	}
	slog.Info("connected to an MCP server", "name", s.name, "tools", len(found), "wanted", len(s.setting.Tools))
	s.mu.Lock()
	defer s.mu.Unlock()
	s.session, s.tools = session, found
	return nil
}

func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != nil {
		// It ends together with Jarvis either way.
		_ = s.session.Close()
	}
}

func (s *Server) Offers() []models.Tool {
	s.mu.Lock()
	defer s.mu.Unlock()
	offered := make([]models.Tool, 0, len(s.tools))
	for name, tool := range s.tools {
		offered = append(offered, models.Tool{Name: name, Description: shortened(cmp.Or(tool.Description, tool.Name)), Parameters: s.parameters(tool), Demanding: true})
	}
	slices.SortFunc(offered, func(a, b models.Tool) int { return strings.Compare(a.Name, b.Name) })
	return offered
}

func (s *Server) parameters(tool *mcp.Tool) map[string]any {
	schema, isObject := tool.InputSchema.(map[string]any)
	if !isObject {
		return tools.Object(map[string]any{})
	}
	kept := map[string]any{}
	properties, _ := schema["properties"].(map[string]any)
	for name, property := range properties {
		if !slices.Contains(s.setting.LeaveOut, name) {
			kept[name] = property
		}
	}
	parameters := map[string]any{"type": "object", "properties": kept}
	if required, isSet := schema["required"]; isSet {
		parameters["required"] = required
	}
	return parameters
}

func (s *Server) Use(ctx context.Context, call models.Call, agreed string) (tools.Result, error) {
	s.mu.Lock()
	session, tool := s.session, s.tools[call.Tool]
	s.mu.Unlock()
	if tool == nil {
		return tools.Result{}, fmt.Errorf("%w: a tool called %q", tools.ErrMadeUp, call.Tool)
	}
	var arguments map[string]any
	if err := json.Unmarshal(call.Arguments, &arguments); err != nil {
		return tools.Result{}, fmt.Errorf("%w: unreadable words for %s", tools.ErrMadeUp, call.Tool)
	}
	if needsYes(tool.Annotations, call) {
		question := tools.Asking("use "+strings.ReplaceAll(call.Tool, "_", " "), call.Tool+" "+string(call.Arguments))
		if err := question.Unless(agreed); err != nil {
			return tools.Result{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, callPatience)
	defer cancel()
	answer, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool.Name, Arguments: arguments})
	if err != nil {
		return tools.Result{}, fmt.Errorf("the MCP server %q did not answer: %w", s.name, err)
	}
	var text strings.Builder
	if answer.IsError {
		text.WriteString("It failed: ")
	}
	for _, part := range answer.Content {
		if words, isText := part.(*mcp.TextContent); isText {
			text.WriteString(words.Text)
		}
	}
	return tools.Result{Text: tools.Presentable(text.String()), ForModel: true}, nil
}

// needsYes takes a tool for destructive unless its server says otherwise, which is also how the standard has it.
func needsYes(hints *mcp.ToolAnnotations, call models.Call) bool {
	switch {
	case hints == nil:
		return true
	case hints.ReadOnlyHint:
		return false
	default:
		return hints.DestructiveHint == nil || *hints.DestructiveHint || tools.IsRisky(call.Tool+" "+string(call.Arguments))
	}
}

func shortened(text string) string {
	if len(text) <= longestDescription {
		return text
	}
	return text[:longestDescription]
}

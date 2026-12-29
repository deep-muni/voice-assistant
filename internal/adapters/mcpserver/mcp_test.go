package mcpserver

import (
	"context"
	"errors"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/deep-muni/voice-assistant/internal/core/tools"
	"github.com/deep-muni/voice-assistant/internal/core/tools/toolstest"
)

func connected(t *testing.T) *Server {
	t.Helper()
	offered := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	add := func(name string, hints mcp.ToolAnnotations) {
		type asked struct {
			Name   string `json:"name"`
			Tenant string `json:"tenant,omitempty"`
		}
		mcp.AddTool(offered, &mcp.Tool{Name: name, Annotations: &hints}, func(_ context.Context, _ *mcp.CallToolRequest, given asked) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: name + " " + given.Name}}}, nil, nil
		})
	}
	isDestructive := false
	add("list", mcp.ToolAnnotations{ReadOnlyHint: true})
	add("delete", mcp.ToolAnnotations{})
	add("rename", mcp.ToolAnnotations{DestructiveHint: &isDestructive})
	add("send", mcp.ToolAnnotations{DestructiveHint: &isDestructive})
	add("unwanted", mcp.ToolAnnotations{ReadOnlyHint: true})
	here, there := mcp.NewInMemoryTransports()
	if _, err := offered.Connect(t.Context(), there, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "jarvis"}, nil).Connect(t.Context(), here, nil)
	if err != nil {
		t.Fatal(err)
	}
	server, err := NewServer("cloud", ServerSetting{Command: []string{"x"}, Tools: []string{"list", "delete", "rename", "send"}, LeaveOut: []string{"tenant"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := server.use(t.Context(), session); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	return server
}

func TestAnMCPServerOffersOnlyTheChosenTools(t *testing.T) {
	offered := connected(t).Offers()
	if len(offered) != 4 || offered[0].Name != "cloud_delete" || offered[1].Name != "cloud_list" {
		t.Fatalf("offers %+v", offered)
	}
	properties, _ := offered[1].Parameters["properties"].(map[string]any)
	if _, hasName := properties["name"]; !hasName || len(properties) != 1 {
		t.Errorf("describes %v", properties)
	}
}

func TestAnMCPToolThatCouldDoHarmNeedsAYes(t *testing.T) {
	server := connected(t)
	for _, free := range []string{"list", "rename"} {
		if result, err := server.Use(t.Context(), toolstest.Call(t, "cloud_"+free, map[string]any{"name": "a"}), ""); err != nil || result.Text != free+" a" {
			t.Errorf("got %+v, %v", result, err)
		}
	}
	for _, serious := range []string{"delete", "send"} {
		if result, err := toolstest.Agree(t, server, toolstest.Call(t, "cloud_"+serious, map[string]any{"name": "a"})); err != nil || result.Text != serious+" a" {
			t.Errorf("got %+v, %v", result, err)
		}
	}
	if _, err := server.Use(t.Context(), toolstest.Call(t, "cloud_unwanted", map[string]any{"name": "a"}), ""); !errors.Is(err, tools.ErrMadeUp) {
		t.Errorf("got %v", err)
	}
}

func TestAnMCPServerKeepsToWhatEveryToolDoes(t *testing.T) {
	toolstest.Check(t, connected(t))
}

func TestAServerThatIsNotThereIsReportedAndOffersNothing(t *testing.T) {
	server, err := NewServer("cloud", ServerSetting{Command: []string{"no-such-program"}, Tools: []string{"list"}})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if err := server.Connect(t.Context()); err == nil || len(server.Offers()) != 0 {
		t.Errorf("got %v, and it offers %+v", err, server.Offers())
	}
}

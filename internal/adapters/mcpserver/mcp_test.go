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
	add := func(name string, reads bool) {
		type asked struct {
			Name   string `json:"name"`
			Tenant string `json:"tenant,omitempty"`
		}
		mcp.AddTool(offered, &mcp.Tool{Name: name, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: reads}}, func(_ context.Context, _ *mcp.CallToolRequest, given asked) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: name + " " + given.Name}}}, nil, nil
		})
	}
	add("list", true)
	add("delete", false)
	add("unwanted", true)
	here, there := mcp.NewInMemoryTransports()
	if _, err := offered.Connect(t.Context(), there, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "jarvis"}, nil).Connect(t.Context(), here, nil)
	if err != nil {
		t.Fatal(err)
	}
	server, err := NewServer("cloud", ServerSetting{Command: []string{"x"}, Tools: []string{"list", "delete"}, LeaveOut: []string{"tenant"}})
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
	if len(offered) != 2 || offered[0].Name != "cloud_delete" || offered[1].Name != "cloud_list" {
		t.Fatalf("offers %+v", offered)
	}
	properties, _ := offered[1].Parameters["properties"].(map[string]any)
	if _, hasName := properties["name"]; !hasName || len(properties) != 1 {
		t.Errorf("describes %v", properties)
	}
}

func TestAnMCPToolThatChangesSomethingNeedsAYes(t *testing.T) {
	server := connected(t)
	if result, err := server.Use(t.Context(), toolstest.Call(t, "cloud_list", map[string]any{"name": "a"}), ""); err != nil || result.Text != "list a" {
		t.Errorf("got %+v, %v", result, err)
	}
	if result, err := toolstest.Agree(t, server, toolstest.Call(t, "cloud_delete", map[string]any{"name": "a"})); err != nil || result.Text != "delete a" {
		t.Errorf("got %+v, %v", result, err)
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

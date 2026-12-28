package app

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"

	"github.com/deep-muni/voice-assistant/internal/adapters/claudecode"
	"github.com/deep-muni/voice-assistant/internal/adapters/mcpserver"
	"github.com/deep-muni/voice-assistant/internal/adapters/platform"
	"github.com/deep-muni/voice-assistant/internal/adapters/programs"
	"github.com/deep-muni/voice-assistant/internal/core/desktop"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// toolkit is what Jarvis can use besides the screen.
type toolkit struct {
	background *tools.Background
	programs   []*programs.CLI
	servers    []*mcpserver.Server
	hands      *desktop.Hands
	claudeCode *claudecode.ClaudeCode
	allowed    toolSettings
	// showInTerminal opens a terminal with a command line in it.
	showInTerminal func(commandLine []string) error
}

func openToolkit(settings settings, screen desktop.Screen) (*toolkit, error) {
	kit := &toolkit{background: tools.NewBackground(platform.ShowInTerminal), hands: desktop.NewHands(screen, settings.Nicknames, settings.Tools.NeverLookInto), allowed: settings.Tools, showInTerminal: platform.ShowInTerminal}
	for _, name := range slices.Sorted(maps.Keys(settings.Programs)) {
		program, err := programs.NewCLI(name, settings.Programs[name])
		if err != nil {
			return nil, err
		}
		kit.programs = append(kit.programs, program)
	}
	for _, name := range slices.Sorted(maps.Keys(settings.MCP)) {
		server, err := mcpserver.NewServer(name, settings.MCP[name])
		if err != nil {
			return nil, err
		}
		kit.servers = append(kit.servers, server)
	}
	kit.claudeCode = claudecode.NewClaudeCode(kit.background)
	return kit, nil
}

func (k *toolkit) boxes() []tools.Box {
	var boxes []tools.Box
	if k.allowed.Hands {
		boxes = append(boxes, k.hands)
	}
	for _, program := range k.programs {
		boxes = append(boxes, program)
	}
	if k.allowed.Commands {
		boxes = append(boxes, programs.NewShell(k.background, k.showInTerminal))
	}
	if k.allowed.ClaudeCode {
		boxes = append(boxes, k.claudeCode)
	}
	if k.allowed.Commands || k.allowed.ClaudeCode {
		boxes = append(boxes, k.background)
	}
	for _, server := range k.servers {
		boxes = append(boxes, server)
	}
	return boxes
}

// connect starts the MCP servers without waiting for them, because Jarvis is useful before they are ready.
func (k *toolkit) connect(ctx context.Context) *sync.WaitGroup {
	var all sync.WaitGroup
	if k.allowed.ClaudeCode {
		all.Go(func() { k.claudeCode.Resume(ctx) })
	}
	for _, server := range k.servers {
		all.Go(func() {
			if err := server.Connect(ctx); err != nil {
				slog.Warn("goes on without an MCP server", "error", err)
			}
		})
	}
	return &all
}

func (k *toolkit) close() {
	k.background.Close()
	for _, server := range k.servers {
		server.Close()
	}
}

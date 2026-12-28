package app

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"

	"github.com/deep-muni/voice-assistant/internal/desktop"
	"github.com/deep-muni/voice-assistant/internal/tools"
)

// toolkit is what Jarvis can use besides the screen.
type toolkit struct {
	shell   *tools.Shell
	servers []*tools.Server
	hands   *desktop.Hands
	allowed toolSettings
}

func openToolkit(settings settings, screen desktop.Screen) (*toolkit, error) {
	kit := &toolkit{shell: tools.NewShell(), hands: desktop.NewHands(screen, settings.Nicknames, settings.Tools.NeverLookInto), allowed: settings.Tools}
	for _, name := range slices.Sorted(maps.Keys(settings.MCP)) {
		server, err := tools.NewServer(name, settings.MCP[name])
		if err != nil {
			return nil, err
		}
		kit.servers = append(kit.servers, server)
	}
	return kit, nil
}

func (k *toolkit) boxes() []tools.Box {
	var boxes []tools.Box
	if k.allowed.Hands {
		boxes = append(boxes, k.hands)
	}
	if k.allowed.Azure {
		boxes = append(boxes, tools.Azure{})
	}
	if k.allowed.Commands {
		boxes = append(boxes, k.shell)
	}
	for _, server := range k.servers {
		boxes = append(boxes, server)
	}
	return boxes
}

// connect starts the MCP servers without waiting for them, because Jarvis is useful before they are ready.
func (k *toolkit) connect(ctx context.Context) *sync.WaitGroup {
	var all sync.WaitGroup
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
	k.shell.Close()
	for _, server := range k.servers {
		server.Close()
	}
}

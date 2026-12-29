package app

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/deep-muni/voice-assistant/internal/adapters/claudecode"
	"github.com/deep-muni/voice-assistant/internal/adapters/mcpserver"
	"github.com/deep-muni/voice-assistant/internal/adapters/memoryfile"
	"github.com/deep-muni/voice-assistant/internal/adapters/programs"
	"github.com/deep-muni/voice-assistant/internal/core/desktop"
	"github.com/deep-muni/voice-assistant/internal/core/memory"
	"github.com/deep-muni/voice-assistant/internal/core/reminders"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// toolkit is what Jarvis can use besides the screen.
type toolkit struct {
	background *tools.Background
	programs   []*programs.CLI
	servers    []*mcpserver.Server
	hands      *desktop.Hands
	claudeCode *claudecode.ClaudeCode
	// memory is nil when Jarvis may not remember.
	memory *memory.Memory
	// reminders is nil when Jarvis may not set any.
	reminders *reminders.Reminders
	allowed   toolSettings
	// showInTerminal opens a terminal with a command line in it.
	showInTerminal func(commandLine []string) error
}

// openToolkit takes what gives it hands, which is nothing where the screen can't be used.
func openToolkit(settings settings, handsWith func(accounts []tools.Account) *desktop.Hands, showInTerminal func(commandLine []string) error) (*toolkit, error) {
	kit := &toolkit{background: tools.NewBackground(showInTerminal), allowed: settings.Tools, showInTerminal: showInTerminal}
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
	kit.hands = handsWith(kit.accounts())
	kit.claudeCode = claudecode.NewClaudeCode(kit.background)
	return kit, kit.openFiles()
}

// openFiles gives it what lasts longer than one run of Jarvis.
func (k *toolkit) openFiles() error {
	if !k.allowed.Memory && !k.allowed.Reminders {
		return nil
	}
	folder, err := os.UserConfigDir()
	if err != nil {
		return fmt.Errorf("find a place to remember things: %w", err)
	}
	folder = filepath.Join(folder, "jarvis")
	if k.allowed.Memory {
		k.memory = memory.New(memoryfile.New(filepath.Join(folder, "memory.toml")), time.Now)
		if k.hands != nil {
			k.hands.TellWhatWasEntered(k.memory.Entered)
		}
	}
	if k.allowed.Reminders {
		k.reminders = reminders.New(memoryfile.NewReminders(filepath.Join(folder, "reminders.toml")), k.background, time.Now)
	}
	return nil
}

func (k *toolkit) accounts() []tools.Account {
	all := make([]tools.Account, len(k.programs))
	for i, program := range k.programs {
		all[i] = program.Account()
	}
	return all
}

func (k *toolkit) boxes() []tools.Box {
	var boxes []tools.Box
	if k.hands != nil {
		boxes = append(boxes, k.hands)
	}
	for _, program := range k.programs {
		boxes = append(boxes, program)
	}
	if k.memory != nil {
		boxes = append(boxes, k.memory)
	}
	if k.allowed.Commands {
		boxes = append(boxes, k.shell())
	}
	if k.allowed.ClaudeCode {
		boxes = append(boxes, k.claudeCode)
	}
	if k.reminders != nil {
		boxes = append(boxes, k.reminders)
	}
	if k.allowed.Commands || k.allowed.ClaudeCode || k.reminders != nil {
		boxes = append(boxes, k.background)
	}
	for _, server := range k.servers {
		boxes = append(boxes, server)
	}
	return boxes
}

func (k *toolkit) shell() *programs.Shell {
	shell := programs.NewShell(k.background, k.showInTerminal, k.accounts()...)
	if k.memory != nil {
		shell.TellWhatWorked(k.memory.Worked)
	}
	return shell
}

// connect starts the MCP servers without waiting for them, because Jarvis is useful before they are ready.
func (k *toolkit) connect(ctx context.Context) *sync.WaitGroup {
	var all sync.WaitGroup
	if k.reminders != nil {
		k.reminders.Resume()
	}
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

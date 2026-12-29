// Package app puts Jarvis together from its core, its adapters and its settings.
package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/deep-muni/voice-assistant/internal/adapters/helper"
	"github.com/deep-muni/voice-assistant/internal/adapters/llm"
	"github.com/deep-muni/voice-assistant/internal/adapters/platform"
	"github.com/deep-muni/voice-assistant/internal/core/assistant"
	"github.com/deep-muni/voice-assistant/internal/core/desktop"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

var errNoWindow = errors.New("speaking with Jarvis needs its window, which this system does not have yet; without -voice you can type")

type options struct {
	settings   string
	voice      bool
	testModels bool
	request    string
}

// Run starts Jarvis with the arguments of the command line.
func Run(arguments []string) error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	folder := filepath.Dir(program)
	closeLog, err := logTo(filepath.Join(folder, "jarvis.log"))
	if err != nil {
		return err
	}
	defer closeLog()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = run(ctx, arguments, folder, platform.Here(), os.Stdin, os.Stdout)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		slog.Error("Jarvis ended", "error", err)
	}
	return err
}

func run(ctx context.Context, arguments []string, folder string, system platform.System, in io.Reader, out io.Writer) error {
	chosen, err := parse(arguments, folder)
	if err != nil {
		return err
	}
	settings, err := readSettings(chosen.settings)
	if err != nil {
		return err
	}
	if chosen.testModels {
		return timeModels(ctx, settings, out)
	}
	model, err := llm.Choose(settings.Models, settings.Jobs.Conversation)
	if err != nil {
		return err
	}
	screen, err := reachScreen(ctx, system, settings, folder)
	if err != nil {
		return err
	}
	defer screen.close()
	if chosen.request != "" {
		// Jarvis ends after the answer, so it would tell nobody.
		settings.Tools.Reminders = false
	}
	handsWith := func(accounts []tools.Account) *desktop.Hands { return screen.hands(settings, accounts) }
	kit, err := openToolkit(settings, handsWith, system.ShowInTerminal)
	if err != nil {
		return err
	}
	defer kit.close()
	world := assistant.World{CallsYou: settings.CallsYou, Computer: system.Name, Sites: settings.sites(), Notes: settings.Notes, Addresses: settings.addresses()}
	jarvis := assistant.New(screen.control(settings), model, time.Now, world, kit.boxes()...)
	connected := kit.connect(ctx)
	switch {
	case chosen.voice:
		return speak(ctx, settings, folder, screen, jarvis, kit.background)
	case chosen.request != "":
		connected.Wait()
		fmt.Fprintln(out, jarvis.Answer(ctx, chosen.request).Text)
		return nil
	default:
		return converseTyping(ctx, jarvis, kit.background, in, out)
	}
}

func parse(arguments []string, folder string) (options, error) {
	var chosen options
	flags := flag.NewFlagSet("jarvis", flag.ContinueOnError)
	flags.StringVar(&chosen.settings, "settings", filepath.Join(folder, "jarvis.toml"), "the settings `file`")
	flags.BoolVar(&chosen.voice, "voice", false, "show the window and listen for your voice")
	flags.BoolVar(&chosen.testModels, "test-models", false, "ask every model in the settings a question and time it")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: jarvis [options] [request]\nWithout a request, Jarvis waits for you to type one.")
		flags.PrintDefaults()
	}
	err := flags.Parse(arguments)
	chosen.request = strings.Join(flags.Args(), " ")
	return chosen, err
}

// reached is what Jarvis can do on the screen. On a system without a helper it is empty, and all the rest still works.
type reached struct {
	helper  *helper.Helper
	command []string
}

func reachScreen(ctx context.Context, system platform.System, settings settings, folder string) (reached, error) {
	command, err := system.HelperCommand(ctx, platform.Setting{Dotnet: settings.Windows.Dotnet}, folder)
	if errors.Is(err, platform.ErrNoHelper) {
		slog.Info("goes on without the screen", "system", system.Name, "reason", err)
		return reached{}, nil
	}
	if err != nil {
		return reached{}, err
	}
	started := helper.New(command...)
	return reached{helper: started, command: command}, started.Start()
}

func (r reached) close() {
	if r.helper != nil {
		r.helper.Stop()
	}
}

// control may be nil, which the assistant takes for a screen that can't be controlled.
func (r reached) control(settings settings) assistant.Doer {
	if r.helper == nil {
		return nil
	}
	return desktop.NewControl(r.helper, settings.Nicknames, settings.websites())
}

func (r reached) hands(settings settings, accounts []tools.Account) *desktop.Hands {
	if r.helper == nil || !settings.Tools.Hands {
		return nil
	}
	return desktop.NewHands(r.helper, settings.Nicknames, settings.Tools.NeverLookInto, accounts...)
}

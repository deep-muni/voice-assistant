// Package app puts Jarvis together from its parts and its settings.
package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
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
)

const windowsPart = "desktop/jarvis-desktop.dll"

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
	chosen, err := parse(arguments, folder)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	settings, err := readSettings(chosen.settings)
	if err != nil {
		return err
	}
	closeLog, err := logTo(filepath.Join(folder, "jarvis.log"))
	if err != nil {
		return err
	}
	defer closeLog()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if chosen.testModels {
		return timeModels(ctx, settings)
	}
	if err := serve(ctx, settings, folder, chosen); err != nil {
		slog.Error("Jarvis ended", "error", err)
		return err
	}
	return nil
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

func serve(ctx context.Context, settings settings, folder string, chosen options) error {
	model, err := llm.Choose(settings.Models, settings.Jobs.Conversation)
	if err != nil {
		return err
	}
	command, err := platform.WindowsCommand(ctx, settings.Windows.Dotnet, filepath.Join(folder, windowsPart))
	if err != nil {
		return err
	}
	helper := helper.NewHelper(command...)
	if err := helper.Start(); err != nil {
		return err
	}
	defer helper.Stop()
	jarvis := assistant.New(desktop.NewControl(helper, settings.Nicknames, settings.Websites), model, time.Now, settings.CallsYou)
	kit, err := openToolkit(settings, helper)
	if err != nil {
		return err
	}
	defer kit.close()
	jarvis.Learn(settings.Notes, kit.boxes()...)
	connected := kit.connect(ctx)
	switch {
	case chosen.voice:
		return converseAloud(ctx, settings.Voice, settings.CallsYou, folder, helper, jarvis, kit.background, append(command, "window"))
	case chosen.request != "":
		connected.Wait()
		fmt.Println(jarvis.Answer(ctx, chosen.request).Text)
		return nil
	default:
		return converseTyping(ctx, jarvis)
	}
}

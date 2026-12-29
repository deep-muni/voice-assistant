// Package desktop decides how to carry out requests on the screen, and what needs a yes first. What a system has to offer
// for that are the ports System and Screen.
package desktop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/commands"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

type App struct {
	ID   string
	Name string
}

// WindowKind tells windows apart for which other rules count. Each system knows the programs it has.
type WindowKind string

const (
	Ordinary WindowKind = ""
	// Terminal windows run other programs, which end with them.
	Terminal WindowKind = "terminal"
	// Browser windows can send what is typed there to others.
	Browser WindowKind = "browser"
	// Drawing windows hold a picture that dragging the mouse draws on.
	Drawing WindowKind = "drawing"
)

type Window struct {
	ID    int64
	Title string
	// App is the name of the program, which can differ from what people call it.
	App       string
	Kind      WindowKind
	Front     bool
	Minimised bool
}

// System is what each operating system has to offer. Windows come with the most recently used first.
type System interface {
	Apps(ctx context.Context, fresh bool) ([]App, error)
	Open(ctx context.Context, app App) error
	Browse(ctx context.Context, address string) error
	Windows(ctx context.Context) ([]Window, error)
	BringToFront(ctx context.Context, window Window) error
	Arrange(ctx context.Context, window Window, place string) error
	Close(ctx context.Context, window Window) error
	ChangeWallpaper(ctx context.Context) error
	SwitchDesktop(ctx context.Context, direction string) error
	ChangeVolume(ctx context.Context, change string) (percent int, err error)
	// ControlMedia takes pause, play, next or previous, for whatever app plays music or a video.
	ControlMedia(ctx context.Context, change string) error
}

const (
	// A window shows up a moment after its app is opened.
	windowWait  = 5 * time.Second
	windowCheck = 200 * time.Millisecond
	// An app that was already running often shows the window it has instead of a new one.
	ownWindowWait = 1500 * time.Millisecond
)

type Control struct {
	system    System
	nicknames map[string]string
	websites  map[string]Website
	opened    time.Time
}

// NewControl takes the names a person uses for apps, such as "vs code" for "visual studio code",
// and the websites that can be opened by name.
func NewControl(system System, nicknames map[string]string, websites map[string]Website) *Control {
	return &Control{system: system, nicknames: nicknames, websites: websites}
}

// Do carries out the command and returns what to say about it.
func (c *Control) Do(ctx context.Context, command commands.Command) (string, error) {
	switch command.Kind {
	case commands.OpenApp:
		return c.open(ctx, command.Target)
	case commands.SearchWeb:
		return c.searchWeb(ctx, command.Target, command.Value)
	case commands.OpenPage:
		return c.openPage(ctx, command.Target)
	case commands.Close:
		return c.close(ctx, command.Target, command.Agreed)
	case commands.SwitchTo:
		return c.switchTo(ctx, command.Target)
	case commands.Arrange:
		return c.arrange(ctx, command.Target, command.Value)
	case commands.ChangeWallpaper:
		return "There is a new wallpaper.", c.system.ChangeWallpaper(ctx)
	case commands.SwitchDesktop:
		return "Done.", c.system.SwitchDesktop(ctx, command.Value)
	case commands.ChangeVolume:
		return c.changeVolume(ctx, command.Value)
	case commands.ControlMedia:
		return "Done.", c.system.ControlMedia(ctx, command.Value)
	case commands.ListWindows:
		return c.listWindows(ctx)
	default:
		return "", fmt.Errorf("the desktop cannot %q", command.Kind)
	}
}

func (c *Control) open(ctx context.Context, name string) (string, error) {
	if said, isWebsite, err := c.openWebsite(ctx, name); isWebsite || err != nil {
		return said, err
	}
	app, err := c.findApp(ctx, name)
	if err != nil {
		return "", err
	}
	before, err := c.system.Windows(ctx)
	if err != nil {
		return "", err
	}
	if err := c.system.Open(ctx, app); err != nil {
		return "", err
	}
	c.opened = time.Now()
	inFront, err := c.show(ctx, app.Name, before)
	if err != nil {
		return "", err
	}
	if !inFront {
		return app.Name + " is open, but it stayed behind the other windows.", nil
	}
	return "Opening " + app.Name + ".", nil
}

// show brings forward the window of what was just opened, because systems keep a new window behind the others unless the
// person clicked to open it.
func (c *Control) show(ctx context.Context, name string, before []Window) (inFront bool, err error) {
	window, appeared, err := c.windowOf(ctx, name, before)
	if err != nil || !appeared {
		return true, err
	}
	if err := c.system.BringToFront(ctx, window); err != nil {
		slog.Warn("what was opened stayed behind the other windows", "name", name, "error", err)
		return false, nil
	}
	return true, nil
}

// windowOf waits for the window of an app or website that was just opened.
func (c *Control) windowOf(ctx context.Context, name string, before []Window) (window Window, appeared bool, err error) {
	for time.Since(c.opened) <= windowWait {
		windows, err := c.system.Windows(ctx)
		if err != nil {
			return Window{}, false, err
		}
		isNew := func(window Window) bool {
			return !slices.ContainsFunc(before, func(old Window) bool { return old.ID == window.ID })
		}
		isNamed := func(window Window) bool { return contains(window.Title+" "+window.App, strings.ToLower(name)) }
		choices := []func(Window) bool{func(window Window) bool { return isNew(window) && isNamed(window) }}
		if time.Since(c.opened) >= ownWindowWait {
			choices = append(choices, isNew, isNamed)
		}
		for _, fits := range choices {
			if i := slices.IndexFunc(windows, fits); i >= 0 {
				return windows[i], true, nil
			}
		}
		select {
		case <-ctx.Done():
			return Window{}, false, ctx.Err()
		case <-time.After(windowCheck):
		}
	}
	return Window{}, false, nil
}

// findApp reads the list again before giving up, because the app may have just been installed.
func (c *Control) findApp(ctx context.Context, name string) (App, error) {
	for _, fresh := range []bool{false, true} {
		apps, err := c.system.Apps(ctx, fresh)
		if err != nil {
			return App{}, err
		}
		matches := appsNamed(apps, c.fullName(name))
		if len(matches) == 1 {
			return matches[0], nil
		}
		if len(matches) > 1 {
			return App{}, commands.WhichOneError{Apps: appNames(matches)}
		}
	}
	return App{}, fmt.Errorf("app %q: %w", name, commands.ErrUnknownName)
}

func (c *Control) switchTo(ctx context.Context, name string) (string, error) {
	window, err := c.findWindow(ctx, name)
	if err != nil {
		return "", err
	}
	return "Here it is.", c.system.BringToFront(ctx, window)
}

func (c *Control) arrange(ctx context.Context, name, place string) (string, error) {
	window, err := c.findWindow(ctx, name)
	if err != nil {
		return "", err
	}
	return "Done.", c.system.Arrange(ctx, window, place)
}

// close asks first when closing would also end what runs inside.
func (c *Control) close(ctx context.Context, name, agreed string) (string, error) {
	window, err := c.findWindow(ctx, name)
	if err != nil {
		return "", err
	}
	if window.Kind == Terminal {
		question := tools.NeedsYes{Question: "Shall I close the terminal? What runs in it will end.", Exactly: window.Title}
		if err := question.Unless(agreed); err != nil {
			return "", err
		}
	}
	return "Closed.", c.system.Close(ctx, window)
}

func (c *Control) findWindow(ctx context.Context, name string) (Window, error) {
	for {
		window, err := c.findWindowNow(ctx, name)
		if !errors.Is(err, commands.ErrUnknownName) || time.Since(c.opened) > windowWait {
			return window, err
		}
		select {
		case <-ctx.Done():
			return Window{}, ctx.Err()
		case <-time.After(windowCheck):
		}
	}
}

func (c *Control) findWindowNow(ctx context.Context, name string) (Window, error) {
	windows, err := c.system.Windows(ctx)
	if err != nil {
		return Window{}, err
	}
	for _, window := range windows {
		if name == commands.ThisWindow && window.Front {
			return window, nil
		}
		if name != commands.ThisWindow && contains(window.Title+" "+window.App, c.fullName(name)) {
			return window, nil
		}
	}
	return Window{}, fmt.Errorf("window %q: %w", name, commands.ErrUnknownName)
}

// changeVolume takes up, down, mute, unmute or a level from 0 to 100.
func (c *Control) changeVolume(ctx context.Context, change string) (string, error) {
	if level, err := strconv.Atoi(change); err == nil {
		change = strconv.Itoa(min(max(level, 0), 100))
	}
	percent, err := c.system.ChangeVolume(ctx, change)
	if err != nil {
		return "", err
	}
	switch change {
	case "mute":
		return "Muted.", nil
	case "unmute":
		return fmt.Sprintf("Sound is back on, at %d percent.", percent), nil
	default:
		return fmt.Sprintf("Volume is at %d percent.", percent), nil
	}
}

func (c *Control) listWindows(ctx context.Context) (string, error) {
	windows, err := c.system.Windows(ctx)
	if err != nil {
		return "", err
	}
	if len(windows) == 0 {
		return "Nothing is open.", nil
	}
	titles := make([]string, len(windows))
	for i, window := range windows {
		titles[i] = window.Title
	}
	return "You have " + commands.Listed(titles) + ".", nil
}

func (c *Control) fullName(name string) string {
	for _, written := range []string{name, inWords(name)} {
		if full, known := c.nicknames[strings.ToLower(written)]; known {
			return strings.ToLower(full)
		}
	}
	return strings.ToLower(name)
}

// appsNamed prefers an app with exactly this name over those that only contain it.
func appsNamed(apps []App, name string) []App {
	var partial []App
	for _, app := range apps {
		if strings.EqualFold(app.Name, name) {
			return []App{app}
		}
		if contains(app.Name, name) {
			partial = append(partial, app)
		}
	}
	return withoutVariants(partial)
}

// withoutVariants drops "Google Chrome (Ubuntu)" when there is also a "Google Chrome".
func withoutVariants(apps []App) []App {
	return slices.DeleteFunc(slices.Clone(apps), func(app App) bool {
		plain, _, isVariant := strings.Cut(app.Name, " (")
		return isVariant && slices.ContainsFunc(apps, func(other App) bool { return other.Name == plain })
	})
}

// inWords takes names of programs such as WindowsTerminal apart.
func inWords(name string) string { return joined.ReplaceAllString(name, "$1 $2") }

var joined = regexp.MustCompile(`(\p{Ll})(\p{Lu})`)

// contains reports whether every word of name starts a word of text, so "power" finds "PowerPoint".
func contains(text, name string) bool {
	words := strings.FieldsFunc(strings.ToLower(text+" "+inWords(text)), isSeparator)
	wanted := strings.FieldsFunc(name, isSeparator)
	for _, part := range wanted {
		if !anyStartsWith(words, part) {
			return false
		}
	}
	return len(wanted) > 0
}

func isSeparator(letter rune) bool {
	return strings.ContainsRune(" -_.,()|:/\\", letter)
}

func anyStartsWith(words []string, start string) bool {
	for _, word := range words {
		if strings.HasPrefix(word, start) {
			return true
		}
	}
	return false
}

func appNames(apps []App) []string {
	names := make([]string, len(apps))
	for i, app := range apps {
		names[i] = app.Name
	}
	return names
}

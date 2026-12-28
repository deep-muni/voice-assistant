package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/deep-muni/voice-assistant/internal/core/commands"
	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// ability is a command the model may ask for. An empty field name means the command has no such part.
type ability struct {
	kind        commands.Kind
	description string
	targetField string
	targetIs    string
	valueField  string
	valueIs     string
	values      []string
}

const (
	theName  = "The app's or website's name only"
	openPage = "open_page"
)

// desktopBox offers what can be done on the screen.
type desktopBox struct{ desktop Doer }

func (b desktopBox) Use(ctx context.Context, call models.Call, agreed string) (tools.Result, error) {
	command, err := commandFor(call)
	if err != nil {
		return tools.Result{}, err
	}
	command.Agreed = agreed
	said, err := b.desktop.Do(ctx, command)
	return tools.Result{Text: said}, err
}

var abilities = map[string]ability{
	"open_app":         {commands.OpenApp, "Open an app on this computer, or a website.", "name", theName, "", "", nil},
	openPage:           {commands.OpenPage, "Open one exact web page.", "address", "The full address, starting with https://", "", "", nil},
	"close_window":     {commands.Close, "Close an open window or app. It asks by itself when something is not saved.", "name", theName, "", "", nil},
	"switch_to":        {commands.SwitchTo, "Bring a window that is already open to the front.", "name", theName, "", "", nil},
	"arrange_window":   {commands.Arrange, "Move or resize one open window.", "name", theName, "place", "", []string{"left", "right", "maximise", "minimise"}},
	"search_web":       {commands.SearchWeb, "Show search results in the browser. Use it for anything current, such as weather, news or prices.", "query", "What to search for", "site", "youtube for videos and music, maps only for places, google for everything else", []string{"google", "youtube", "maps", "wikipedia"}},
	"change_wallpaper": {commands.ChangeWallpaper, "Put another picture behind the windows.", "", "", "", "", nil},
	"switch_desktop":   {commands.SwitchDesktop, "Go to the virtual desktop beside this one.", "", "", "direction", "", []string{"next", "previous"}},
	"go_to_desktop":    {commands.SwitchDesktop, "Go to a virtual desktop, also called a workspace, by its number.", "", "", "number", "", []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}},
	"set_volume":       {commands.ChangeVolume, "Set the speaker volume to an exact level. Half is 50 and the highest is 100.", "", "", "percent", "A whole number from 0 to 100", nil},
	"change_volume":    {commands.ChangeVolume, "Make the sound a step louder or quieter, or mute it.", "", "", "change", "", []string{"up", "down", "mute", "unmute"}},
}

func (desktopBox) Offers() []models.Tool {
	names := make([]string, 0, len(abilities))
	for name := range abilities {
		names = append(names, name)
	}
	slices.Sort(names)
	offered := make([]models.Tool, len(names))
	for i, name := range names {
		offered[i] = models.Tool{Name: name, Description: abilities[name].description, Parameters: abilities[name].schema()}
	}
	return offered
}

func (a ability) schema() map[string]any {
	properties, required := map[string]any{}, []string{}
	if a.targetField != "" {
		properties[a.targetField] = map[string]any{"type": "string", "description": a.targetIs}
		required = append(required, a.targetField)
	}
	if a.valueField != "" {
		values := map[string]any{"type": "string"}
		if a.values != nil {
			values["enum"] = a.values
		}
		if a.valueIs != "" {
			values["description"] = a.valueIs
		}
		properties[a.valueField] = values
		required = append(required, a.valueField)
	}
	return map[string]any{"type": "object", "properties": properties, "required": required}
}

// commandFor checks what the model asked for, because a model can make things up.
func commandFor(call models.Call) (commands.Command, error) {
	ability, known := abilities[call.Tool]
	if !known {
		return commands.Command{}, fmt.Errorf("%w: a tool called %q", tools.ErrMadeUp, call.Tool)
	}
	arguments, err := spelledOut(call.Arguments)
	if err != nil {
		return commands.Command{}, fmt.Errorf("%w: unreadable words for %s: %w", tools.ErrMadeUp, call.Tool, err)
	}
	command := commands.Command{Kind: ability.kind, Target: arguments[ability.targetField], Value: arguments[ability.valueField]}
	if ability.targetField != "" && command.Target == "" {
		return commands.Command{}, fmt.Errorf("%w: %s without a name", tools.ErrMadeUp, call.Tool)
	}
	if ability.values != nil && !slices.Contains(ability.values, command.Value) {
		return commands.Command{}, fmt.Errorf("%w: %s with %q", tools.ErrMadeUp, call.Tool, command.Value)
	}
	return command, nil
}

// spelledOut takes a number for the text it is written as, because models use both.
func spelledOut(line json.RawMessage) (map[string]string, error) {
	var arguments map[string]any
	if err := json.Unmarshal(line, &arguments); err != nil {
		return nil, err
	}
	all := make(map[string]string, len(arguments))
	for name, value := range arguments {
		switch value := value.(type) {
		case string:
			all[name] = value
		case float64:
			all[name] = strconv.FormatFloat(value, 'f', -1, 64)
		default:
			return nil, fmt.Errorf("%s is neither text nor a number", name)
		}
	}
	return all, nil
}

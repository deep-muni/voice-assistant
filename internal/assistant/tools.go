package assistant

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/deep-muni/voice-assistant/internal/commands"
	"github.com/deep-muni/voice-assistant/internal/models"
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

const theName = "The app's or website's name only"

var abilities = map[string]ability{
	"open_app":       {commands.OpenApp, "Open an app on this computer, or a website.", "name", theName, "", "", nil},
	"switch_to":      {commands.SwitchTo, "Bring a window that is already open to the front.", "name", theName, "", "", nil},
	"arrange_window": {commands.Arrange, "Move or resize one open window.", "name", theName, "place", "", []string{"left", "right", "maximise", "minimise"}},
	"search_web":     {commands.SearchWeb, "Show search results in the browser. Use it for anything current, such as weather, news or prices.", "query", "What to search for", "site", "youtube for videos and music, maps only for places, google for everything else", []string{"google", "youtube", "maps", "wikipedia"}},
	"switch_desktop": {commands.SwitchDesktop, "Go to the virtual desktop beside this one.", "", "", "direction", "", []string{"next", "previous"}},
	"change_volume":  {commands.ChangeVolume, "Change the speaker volume.", "", "", "change", "", []string{"up", "down", "mute", "unmute"}},
}

func tools() []models.Tool {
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
		values := map[string]any{"type": "string", "enum": a.values}
		if a.valueIs != "" {
			values["description"] = a.valueIs
		}
		properties[a.valueField] = values
		required = append(required, a.valueField)
	}
	return map[string]any{"type": "object", "properties": properties, "required": required}
}

// errMadeUp means the model asked for something that makes no sense.
var errMadeUp = errors.New("the model made something up")

// commandFor checks what the model asked for, because a model can make things up.
func commandFor(call models.Call) (commands.Command, error) {
	ability, known := abilities[call.Tool]
	if !known {
		return commands.Command{}, fmt.Errorf("%w: a tool called %q", errMadeUp, call.Tool)
	}
	var arguments map[string]string
	if err := json.Unmarshal(call.Arguments, &arguments); err != nil {
		return commands.Command{}, fmt.Errorf("%w: unreadable words for %s: %w", errMadeUp, call.Tool, err)
	}
	command := commands.Command{Kind: ability.kind, Target: arguments[ability.targetField], Value: arguments[ability.valueField]}
	if ability.targetField != "" && command.Target == "" {
		return commands.Command{}, fmt.Errorf("%w: %s without a name", errMadeUp, call.Tool)
	}
	if ability.valueField != "" && !slices.Contains(ability.values, command.Value) {
		return commands.Command{}, fmt.Errorf("%w: %s with %q", errMadeUp, call.Tool, command.Value)
	}
	return command, nil
}

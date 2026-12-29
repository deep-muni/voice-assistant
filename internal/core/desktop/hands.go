package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

const (
	// settles is how long an app gets to react before its window is read again.
	settles = 600 * time.Millisecond
	// typedAtOnce keeps each request to the helper short, so "stop" is obeyed at once.
	typedAtOnce  = 80
	mostText     = 4000
	mostStrokes  = 60
	mostPresses  = 40
	mostPoints   = 80
	hundredths   = 100
	longestTitle = 80
)

// Element is something in a window. It keeps its number as long as it exists.
type Element struct {
	Number int
	Kind   string
	Name   string
	Value  string
	State  string
}

// Screen can look into windows and work with what is there.
type Screen interface {
	Windows(ctx context.Context) ([]Window, error)
	BringToFront(ctx context.Context, window Window) error
	Read(ctx context.Context, window Window) ([]Element, error)
	Picture(ctx context.Context, window Window) (Picture, error)
	// Click takes a place inside the element as x and y in hundredths of a percent, or nothing for its middle.
	Click(ctx context.Context, window Window, element Element, how string, place []int) error
	// Type and Press refuse to work in a terminal unless that is known, because other rules count there.
	Type(ctx context.Context, window Window, element Element, text string, isTerminal bool) error
	Press(ctx context.Context, window Window, keys string, isTerminal bool) error
	Draw(ctx context.Context, window Window, element Element, points []int) (appeared bool, err error)
	Scroll(ctx context.Context, window Window, element Element, direction string) error
}

// Hands work in any app the way a person does: look at its window, click, type, press keys and draw.
type Hands struct {
	screen    Screen
	nicknames map[string]string
	private   []string
	window    Window
	elements  []Element
	typedIn   Element
	typed     string
	line      typedLine
	rules     tools.Rules
	agreed    agreement
	// entered is told each whole command that was typed in a terminal.
	entered func(line string)
}

// NewHands takes the names of apps and websites that Jarvis never looks into, and the programs that have rules of their
// own when they are used in a terminal.
func NewHands(screen Screen, nicknames map[string]string, private []string, accounts ...tools.Account) *Hands {
	return &Hands{screen: screen, nicknames: nicknames, private: private, rules: tools.Rules{Accounts: accounts}, entered: func(string) {}}
}

// TellWhatWasEntered passes on each whole command that was typed in a terminal. How it went is not known.
func (h *Hands) TellWhatWasEntered(entered func(line string)) { h.entered = entered }

func (h *Hands) Offers() []models.Tool {
	number := map[string]any{"type": "integer", "description": "Its number from read_window"}
	return []models.Tool{
		{Name: "read_window", Demanding: true, Description: "See what is in an open window: its texts, buttons and fields, each with a number for the other tools.",
			Parameters: asked(map[string]any{"name": text("The app or window; leave it out for the one in front")})},
		{Name: "see_window", Demanding: true, Description: "Look at a picture of the window that was read last. Use it when its texts don't tell enough: to check how something turned out, or for pictures, charts, layouts and apps with little text.",
			Parameters: asked(map[string]any{})},
		{Name: "click", Demanding: true, Description: "Click something in the window that was read last. It returns the window as it is afterwards.",
			Parameters: asked(map[string]any{"number": number, "how": map[string]any{"type": "string", "enum": []string{"double", "right"}, "description": "Leave it out for a normal click"},
				"at": map[string]any{"type": "array", "items": map[string]any{"type": "number"}, "description": "Only to hit one place inside something big, such as a spot in a picture to fill with colour: [x, y] in percent of it, from its top left, as for drawing. Look at the picture first."}}, "number")},
		{Name: "type_text", Demanding: true, Description: "Type text in the window that was read last. In a terminal, end the text with a line break when the user wants the line run, and look up how a command is written before you type it. It also works without a field: in a calculator, type a whole sum such as 12*3= instead of clicking its keys.",
			Parameters: asked(map[string]any{"text": text("The text"), "number": map[string]any{"type": "integer", "description": "The field; leave it out to type where the cursor is"}}, "text")},
		{Name: "press_keys", Demanding: true, Description: "Press a key or keys together in the window that was read last. It returns the window as it is afterwards.",
			Parameters: asked(map[string]any{"keys": text(`Such as "enter", "ctrl+s" or "alt+left"; the same key several times as "right right right"`)}, "keys")},
		{Name: "draw", Demanding: true, Description: "Draw lines with the mouse, on the area of a drawing app. Choose a pencil or brush there first if none is selected. Give the whole picture at once, with every stroke, and keep inside the paper.",
			Parameters: asked(map[string]any{"number": number, "strokes": map[string]any{
				"type": "array", "description": "Each stroke is a list of points [x, y] in percent of the area, from its top left. Curves need many points.",
				"items": map[string]any{"type": "array", "items": map[string]any{"type": "array", "items": map[string]any{"type": "number"}}},
			}}, "number", "strokes")},
		{Name: "scroll", Demanding: true, Description: "Scroll the window that was read last, and return what can be seen then.",
			Parameters: asked(map[string]any{"direction": map[string]any{"type": "string", "enum": []string{"up", "down"}}, "number": map[string]any{"type": "integer", "description": "The part to scroll; leave it out for the whole window"}}, "direction")},
	}
}

type handCall struct {
	Name      string         `json:"name"`
	Number    json.Number    `json:"number"`
	How       string         `json:"how"`
	Text      string         `json:"text"`
	Keys      string         `json:"keys"`
	Direction string         `json:"direction"`
	Strokes   [][][2]float64 `json:"strokes"`
	At        []float64      `json:"at"`
}

// Use tells the model about mistakes and refusals, so it can try another way. Only stopping and questions end the work.
func (h *Hands) Use(ctx context.Context, call models.Call, agreed string) (tools.Result, error) {
	var asked handCall
	if err := json.Unmarshal(call.Arguments, &asked); err != nil {
		return toModel("Nothing was done: the arguments could not be read."), nil
	}
	said, err := h.act(ctx, call.Tool, asked, agreed)
	if ctx.Err() != nil {
		return tools.Result{}, ctx.Err()
	}
	if needs, isQuestion := err.(tools.NeedsYes); isQuestion {
		return tools.Result{}, needs
	}
	if err != nil {
		slog.Warn("could not work in a window", "tool", call.Tool, "app", h.window.App, "error", err)
		failed := toModel("That did not work: " + err.Error())
		failed.Failed = true
		return failed, nil
	}
	result := toModel(said)
	isShown := call.Tool == "draw" || call.Tool == "see_window" || call.Tool == "click" && len(asked.At) > 0
	result.Passing = call.Tool != "type_text" && !isShown
	if isShown {
		h.showPicture(ctx, &result)
	}
	return result, nil
}

// showPicture adds how the window looks now, because texts can't tell how a drawing turned out.
func (h *Hands) showPicture(ctx context.Context, result *tools.Result) {
	seen, err := h.see(ctx)
	if err != nil {
		slog.Warn("could not take a picture of a window", "app", h.window.App, "error", err)
		result.Text += " No picture of it can be seen: " + err.Error()
		return
	}
	result.Picture = seen
	result.Text += " The picture shows the window as it is now. Compare it with what the user asked for. When it isn't right, correct it before you answer."
}

func toModel(text string) tools.Result {
	return tools.Result{Text: tools.Presentable(text), ForModel: true}
}

func (h *Hands) act(ctx context.Context, tool string, asked handCall, agreed string) (string, error) {
	if tool == "read_window" {
		return h.read(ctx, asked.Name)
	}
	if h.window.ID == 0 {
		return "", errNothingRead
	}
	if err := h.refresh(ctx); err != nil {
		return "", err
	}
	if err := h.mayTouch(h.window, tool); err != nil {
		return "", err
	}
	element, err := h.element(asked.Number)
	if err != nil {
		return "", err
	}
	switch tool {
	case "click":
		place, err := placeInside(asked.At)
		if err != nil {
			return "", err
		}
		caution := h.beforeClick(element)
		if place != nil {
			caution = h.beforeClickInside(element, place)
		}
		if err := h.allows(caution, element.Name, agreed); err != nil {
			return "", err
		}
		return h.thenLook(ctx, fmt.Sprintf("Clicked %s %q", element.Kind, element.Name), h.screen.Click(ctx, h.window, element, asked.How, place))
	case "type_text":
		if isTerminal, err := h.isInTerminalNow(ctx, element); err != nil {
			return "", err
		} else if isTerminal {
			return h.typeLine(ctx, element, asked.Text, agreed)
		}
		if err := h.allows(h.beforeTyping(element, asked.Text), "", agreed); err != nil {
			return "", err
		}
		return h.typeText(ctx, element, asked.Text)
	case "press_keys":
		return h.press(ctx, asked.Keys, agreed)
	case "see_window":
		return "Looked.", nil
	case "draw":
		if err := h.allows(h.beforeDrawing(element), "", agreed); err != nil {
			return "", err
		}
		return h.draw(ctx, element, asked.Strokes)
	case "scroll":
		return h.thenLook(ctx, "Scrolled "+asked.Direction, h.screen.Scroll(ctx, h.window, element, asked.Direction))
	default:
		return "", fmt.Errorf("there is no tool called %q", tool)
	}
}

// press takes one key or combination, or several harmless ones after each other, such as "right right right".
func (h *Hands) press(ctx context.Context, asked, agreed string) (string, error) {
	all := inTurn(asked)
	if len(all) == 0 || len(all) > mostPresses {
		return "", fmt.Errorf("press between 1 and %d keys", mostPresses)
	}
	isTerminal, err := h.isInTerminalNow(ctx, Element{})
	if err != nil {
		return "", err
	}
	for _, keys := range all {
		if !knownKeys.MatchString(keys) {
			return "", fmt.Errorf("there is no key called %q", keys)
		}
		// What enter or space presses depends on the key before it, so that has to be looked at first.
		if len(all) > 1 && (!harmlessKeys.MatchString(keys) || pressing.MatchString(keys)) {
			return "", fmt.Errorf("press %q by itself", keys)
		}
		caution, err := h.beforeKeys(keys), error(nil)
		if isTerminal {
			caution, err = h.beforeKeyInTerminal(keys)
		}
		if err != nil {
			return "", err
		}
		if err := h.allows(caution, h.focused().Name, agreed); err != nil {
			return "", err
		}
	}
	for _, keys := range all {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if err := h.screen.Press(context.WithoutCancel(ctx), h.window, keys, isTerminal); err != nil {
			return "", err
		}
	}
	if isTerminal {
		h.line = typedLine{}
	}
	return h.thenLook(ctx, "Pressed "+asked, nil)
}

// inTurn splits "ctrl + a right right" into "ctrl+a", "right" and "right".
func inTurn(keys string) []string {
	return strings.FieldsFunc(aroundPlus.ReplaceAllString(strings.ToLower(keys), "+"), func(letter rune) bool { return letter == ' ' || letter == ',' })
}

func (h *Hands) read(ctx context.Context, name string) (string, error) {
	windows, err := h.screen.Windows(ctx)
	if err != nil {
		return "", err
	}
	window, err := h.pick(windows, name)
	if err != nil {
		return "", err
	}
	if h.isPrivate(window) {
		return "", errPrivate
	}
	if window.Minimised {
		if err := h.screen.BringToFront(ctx, window); err != nil {
			return "", err
		}
	}
	h.window, h.typedIn, h.typed, h.line = window, Element{}, "", typedLine{}
	return h.look(ctx)
}

func (h *Hands) pick(windows []Window, name string) (Window, error) {
	if name == "" {
		for _, window := range windows {
			if window.Front {
				return window, nil
			}
		}
		return Window{}, fmt.Errorf("no window is in front; say which one")
	}
	name = strings.ToLower(name)
	if full, known := h.nicknames[name]; known {
		name = strings.ToLower(full)
	}
	for _, window := range windows {
		if strings.Contains(strings.ToLower(window.Title), name) || strings.Contains(strings.ToLower(window.App), name) {
			return window, nil
		}
	}
	return Window{}, fmt.Errorf("no open window is called %q", name)
}

// refresh notices when the window is gone, or now shows something else, such as another tab.
func (h *Hands) refresh(ctx context.Context) error {
	windows, err := h.screen.Windows(ctx)
	if err != nil {
		return err
	}
	for _, window := range windows {
		if window.ID == h.window.ID {
			h.window = window
			return nil
		}
	}
	h.window = Window{}
	return errClosed
}

// look reads the window again, because working in it changes it.
func (h *Hands) look(ctx context.Context) (string, error) {
	if err := h.refresh(ctx); err != nil {
		return "", err
	}
	if h.isPrivate(h.window) {
		return "", errPrivate
	}
	elements, err := h.screen.Read(ctx, h.window)
	if err != nil {
		return "", err
	}
	h.elements = elements
	var seen strings.Builder
	fmt.Fprintf(&seen, "In %q:\n", h.window.Title)
	for _, element := range elements {
		fmt.Fprintf(&seen, "%d %s", element.Number, element.Kind)
		if element.Name != "" {
			fmt.Fprintf(&seen, " %q", element.Name)
		}
		if element.Value != "" {
			fmt.Fprintf(&seen, " = %q", element.Value)
		}
		if element.State != "" {
			fmt.Fprintf(&seen, " (%s)", element.State)
		}
		seen.WriteByte('\n')
	}
	if len(elements) == 0 {
		seen.WriteString("Nothing in it can be read.")
	}
	return seen.String(), nil
}

// thenLook tells what became of a step, so that the model neither repeats what worked nor believes in what had no effect.
func (h *Hands) thenLook(ctx context.Context, did string, err error) (string, error) {
	if err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(settles):
	}
	title, before := h.window.Title, h.elements
	seen, err := h.look(ctx)
	if err != nil {
		return did + ", but the window can't be read now: " + err.Error(), nil
	}
	if h.window.Title == title && slices.Equal(h.elements, before) {
		return did + ", but nothing in the window changed: either it was so already, or it had no effect. " + seen, nil
	}
	return did + ". This is the window after that step, so whatever has gone from it went because of the step. " + seen, nil
}

func (h *Hands) element(number json.Number) (Element, error) {
	if number == "" || number == "0" {
		return Element{}, nil
	}
	for _, element := range h.elements {
		if json.Number(fmt.Sprint(element.Number)) == number {
			return element, nil
		}
	}
	return Element{}, fmt.Errorf("the window has no number %s; read it again", number)
}

// typeLine types where the cursor of a terminal is. A line break at the end runs the line.
func (h *Hands) typeLine(ctx context.Context, element Element, text, agreed string) (string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	next, caution, err := h.beforeTypingALine(element, text)
	if err != nil {
		return "", err
	}
	if err := h.allows(caution, "", agreed); err != nil {
		return "", err
	}
	// The name of a terminal's own window changes with every program, so it can't be found again by its name.
	if h.window.Kind == Terminal {
		element = Element{}
	}
	h.line = next
	if _, err := h.typeText(ctx, element, text); err != nil {
		return "", err
	}
	if !strings.HasSuffix(text, "\n") {
		return "Typed, but nothing runs before enter is pressed. Press it only when the user wants that.", nil
	}
	h.line = typedLine{}
	if next.ran != "" {
		h.entered(next.ran)
	}
	return h.thenLook(ctx, "Typed and entered", nil)
}

func (h *Hands) typeText(ctx context.Context, element Element, text string) (string, error) {
	letters := []rune(text)
	if len(letters) == 0 || len(letters) > mostText {
		return "", fmt.Errorf("the text has to be between 1 and %d letters long", mostText)
	}
	isTerminal := h.isInTerminal(element)
	for part := range slices.Chunk(letters, typedAtOnce) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		// A request is always finished, so no key or button stays pressed when the user stops Jarvis.
		if err := h.screen.Type(context.WithoutCancel(ctx), h.window, element, string(part), isTerminal); err != nil {
			return "", err
		}
		if element.Number != 0 {
			h.typedIn, h.typed = element, ""
		}
		h.typed += string(part)
		// The cursor is in the field now, and going there again could select what was typed.
		element = Element{}
	}
	return "Typed.", nil
}

// placeInside is nil when no place was given.
func placeInside(at []float64) ([]int, error) {
	if len(at) == 0 {
		return nil, nil
	}
	if len(at) != 2 || slices.ContainsFunc(at, func(percent float64) bool { return percent < 0 || percent > 100 }) {
		return nil, errors.New("the place needs x and y from 0 to 100")
	}
	return []int{int(at[0] * hundredths), int(at[1] * hundredths)}, nil
}

func (h *Hands) draw(ctx context.Context, element Element, strokes [][][2]float64) (string, error) {
	if len(strokes) == 0 || len(strokes) > mostStrokes {
		return "", fmt.Errorf("draw between 1 and %d strokes at once", mostStrokes)
	}
	seen := 0
	for i, stroke := range strokes {
		if len(stroke) < 2 || len(stroke) > mostPoints {
			return "", fmt.Errorf("stroke %d needs between 2 and %d points", i+1, mostPoints)
		}
		points := make([]int, 0, 2*len(stroke))
		for _, point := range stroke {
			for _, percent := range point {
				if percent < 0 || percent > 100 {
					return "", fmt.Errorf("stroke %d leaves the area; use 0 to 100", i+1)
				}
				points = append(points, int(percent*hundredths))
			}
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		appeared, err := h.screen.Draw(context.WithoutCancel(ctx), h.window, element, points)
		if err != nil {
			return "", fmt.Errorf("after %d of %d strokes: %w", i, len(strokes), err)
		}
		if appeared {
			seen++
		}
	}
	if seen == 0 {
		return "", errNothingNew
	}
	return fmt.Sprintf("Drew all %d strokes.", len(strokes)), nil
}

// Glance names the open windows, so the model knows what the user is looking at.
func (h *Hands) Glance(ctx context.Context) string {
	windows, err := h.screen.Windows(ctx)
	if err != nil {
		slog.Warn("could not see which windows are open", "error", err)
		return ""
	}
	names := make([]string, len(windows))
	for i, window := range windows {
		names[i] = window.App
		if !h.isPrivate(window) {
			title := []rune(tools.Presentable(window.Title))
			names[i] += fmt.Sprintf(" %q", string(title[:min(len(title), longestTitle)]))
		}
		if window.Front {
			names[i] += " (in front)"
		}
	}
	return "Only for you to know, unless the user asks about the screen. Open windows: " + strings.Join(names, ", ")
}

func text(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func asked(properties map[string]any, required ...string) map[string]any {
	return map[string]any{"type": "object", "properties": properties, "required": append([]string{}, required...)}
}

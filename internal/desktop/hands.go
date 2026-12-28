package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/deep-muni/voice-assistant/internal/models"
	"github.com/deep-muni/voice-assistant/internal/tools"
)

const (
	// settles is how long an app gets to react before its window is read again.
	settles = 600 * time.Millisecond
	// typedAtOnce keeps each request to the helper short, so "stop" is obeyed at once.
	typedAtOnce  = 80
	mostText     = 4000
	mostStrokes  = 60
	mostPoints   = 80
	hundredths   = 100
	longestTitle = 80
)

// Element is something in a window. It keeps its number as long as it exists.
type Element struct {
	Number int    `json:"number"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Value  string `json:"value"`
	State  string `json:"state"`
}

// Screen can look into windows and work with what is there.
type Screen interface {
	Windows(ctx context.Context) ([]Window, error)
	BringToFront(ctx context.Context, window Window) error
	Read(ctx context.Context, window Window) ([]Element, error)
	Click(ctx context.Context, window Window, element Element, how string) error
	Type(ctx context.Context, window Window, element Element, text string) error
	Press(ctx context.Context, window Window, keys string) error
	Drag(ctx context.Context, window Window, element Element, points []int) error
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
}

// NewHands takes the names of apps and websites that Jarvis never looks into.
func NewHands(screen Screen, nicknames map[string]string, private []string) *Hands {
	return &Hands{screen: screen, nicknames: nicknames, private: private}
}

func (h *Hands) Offers() []models.Tool {
	number := map[string]any{"type": "integer", "description": "Its number from read_window"}
	return []models.Tool{
		{Name: "read_window", Demanding: true, Description: "See what is in an open window: its texts, buttons and fields, each with a number for the other tools.",
			Parameters: asked(map[string]any{"name": text("The app or window; leave it out for the one in front")})},
		{Name: "click", Demanding: true, Description: "Click something in the window that was read last. It returns the window as it is afterwards.",
			Parameters: asked(map[string]any{"number": number, "how": map[string]any{"type": "string", "enum": []string{"double", "right"}, "description": "Leave it out for a normal click"}}, "number")},
		{Name: "type_text", Demanding: true, Description: "Type text in the window that was read last. It also works without a field: in a calculator, type a whole sum such as 12*3= instead of clicking its keys.",
			Parameters: asked(map[string]any{"text": text("The text"), "number": map[string]any{"type": "integer", "description": "The field; leave it out to type where the cursor is"}}, "text")},
		{Name: "press_keys", Demanding: true, Description: "Press a key or keys together in the window that was read last. It returns the window as it is afterwards.",
			Parameters: asked(map[string]any{"keys": text(`Such as "enter", "ctrl+s" or "alt+left"`)}, "keys")},
		{Name: "draw", Demanding: true, Description: "Draw lines with the mouse, on the area of a drawing app. Choose a pencil or brush there first if none is selected.",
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
		return toModel("That did not work: " + err.Error()), nil
	}
	result := toModel(said)
	result.Passing = call.Tool != "type_text" && call.Tool != "draw"
	return result, nil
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
	if err := h.mayTouch(h.window); err != nil {
		return "", err
	}
	element, err := h.element(asked.Number)
	if err != nil {
		return "", err
	}
	switch tool {
	case "click":
		if err := h.beforeClick(element).unless(agreed); err != nil {
			return "", err
		}
		return h.thenLook(ctx, h.screen.Click(ctx, h.window, element, asked.How))
	case "type_text":
		if err := h.beforeTyping(element, asked.Text).unless(agreed); err != nil {
			return "", err
		}
		return h.typeText(ctx, element, asked.Text)
	case "press_keys":
		keys := strings.ToLower(strings.ReplaceAll(asked.Keys, " ", ""))
		if err := h.beforeKeys(keys).unless(agreed); err != nil {
			return "", err
		}
		return h.thenLook(ctx, h.screen.Press(ctx, h.window, keys))
	case "draw":
		if err := h.beforeDrawing(element).unless(agreed); err != nil {
			return "", err
		}
		return h.draw(ctx, element, asked.Strokes)
	case "scroll":
		return h.thenLook(ctx, h.screen.Scroll(ctx, h.window, element, asked.Direction))
	default:
		return "", fmt.Errorf("there is no tool called %q", tool)
	}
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
	h.window, h.typedIn, h.typed = window, Element{}, ""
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

func (h *Hands) thenLook(ctx context.Context, err error) (string, error) {
	if err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(settles):
	}
	seen, err := h.look(ctx)
	if err != nil {
		return "It was done, but the window can't be read now: " + err.Error(), nil
	}
	return "Done. " + seen, nil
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

func (h *Hands) typeText(ctx context.Context, element Element, text string) (string, error) {
	letters := []rune(text)
	if len(letters) == 0 || len(letters) > mostText {
		return "", fmt.Errorf("the text has to be between 1 and %d letters long", mostText)
	}
	for part := range slices.Chunk(letters, typedAtOnce) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		// A request is always finished, so no key or button stays pressed when the user stops Jarvis.
		if err := h.screen.Type(context.WithoutCancel(ctx), h.window, element, string(part)); err != nil {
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

func (h *Hands) draw(ctx context.Context, element Element, strokes [][][2]float64) (string, error) {
	if len(strokes) == 0 || len(strokes) > mostStrokes {
		return "", fmt.Errorf("draw between 1 and %d strokes at once", mostStrokes)
	}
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
		if err := h.screen.Drag(context.WithoutCancel(ctx), h.window, element, points); err != nil {
			return "", fmt.Errorf("after %d of %d strokes: %w", i, len(strokes), err)
		}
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

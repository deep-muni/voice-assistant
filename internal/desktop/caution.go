package desktop

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/deep-muni/voice-assistant/internal/tools"
)

var (
	errPrivate     = errors.New("that app holds private messages or passwords, so nobody may look into it")
	errTerminal    = errors.New("typing and clicking in terminals is not allowed; use run_command, with in_terminal when the user wants to see it in a terminal")
	errNothingRead = errors.New("read a window first")
	errNothingNew  = errors.New("all of it was drawn, but nothing new can be seen. Read the window: if a pencil or brush is selected, it was there already, so don't draw it again; otherwise select one first")
	errClosed      = errors.New("that window is closed")

	// Whatever sends, deletes, pays or decides something needs a yes, whichever app it is in.
	weighty = regexp.MustCompile(`(?i)\b(?:send|post|publish|submit|reply|forward|share|invite|delete|remove|discard|don'?t save|erase|clear|empty|reset|restore|replace|overwrite|pay|buy|purchase|order|check ?out|subscribe|unsubscribe|donate|transfer|merge|approve|reject|complete|abandon|close pull request|confirm|accept|agree|allow|grant|sign ?(?:in|out|up)|log ?(?:in|out|on|off)|install|uninstall|update|upgrade|restart|shut ?down|turn off|disable|stop|kill|end task|run|execute|deploy|apply|release|commit|push|sync|rebase|revert|call|join|leave|block|report|yes|ok|continue|proceed)\b`)
	// On a website, saving can change what others see. In an app it keeps the user's own work, and replacing a file is a question of its own.
	saving = regexp.MustCompile(`(?i)\bsave\b`)
	// pressable are the kinds that do something when they are clicked.
	pressable = []string{"button", "link", "menu item"}

	// harmlessKeys move around, edit what can be undone, or only change the view. All others need a yes.
	harmlessKeys   = regexp.MustCompile(`^(?:space|plus|minus|tab|shift\+tab|escape|backspace|home|end|pageup|pagedown|(?:ctrl\+|shift\+|ctrl\+shift\+)?(?:left|right|up|down|home|end)|alt\+(?:left|right)|ctrl\+(?:a|c|v|x|z|y|f|g|l|n|t|b|i|u|p|tab|shift\+tab|plus|minus|0)|f3|f11)$`)
	knownKeys      = regexp.MustCompile(`^(?:(?:ctrl|shift|alt|win)\+)*(?:[a-z0-9]|f(?:[1-9]|1[0-2])|enter|tab|escape|space|backspace|delete|insert|home|end|pageup|pagedown|left|right|up|down|plus|minus|win)$`)
	aroundPlus     = regexp.MustCompile(`\s*\+\s*`)
	pressing       = regexp.MustCompile(`^(?:enter|space)$`)
	leadsSomewhere = regexp.MustCompile(`[/\\?]`)
	entering       = regexp.MustCompile(`(?:^|\+)enter$`)
	lookingUp      = regexp.MustCompile(`(?i)search|address|find|filter|look up|go to|url`)

	browsers    = []string{"chrome", "msedge", "firefox", "brave", "opera", "vivaldi", "arc"}
	drawingApps = []string{"mspaint", "paintdotnet", "pinta", "krita", "excalidraw", "draw.io"}
)

// concern is a question to ask first, or nil when nothing can go wrong.
type concern struct{ question *tools.NeedsYes }

func (c concern) unless(agreed string) error {
	if c.question == nil {
		return nil
	}
	return c.question.Unless(agreed)
}

func (h *Hands) ask(question, exactly string) concern {
	return concern{&tools.NeedsYes{Question: question, Exactly: fmt.Sprintf("%s\nin %q", exactly, h.window.Title)}}
}

func (h *Hands) isPrivate(window Window) bool {
	return slices.ContainsFunc(h.private, func(name string) bool {
		name = strings.ToLower(name)
		return strings.EqualFold(window.App, name) || strings.Contains(strings.ToLower(window.Title), name)
	})
}

func (h *Hands) mayTouch(window Window) error {
	if h.isPrivate(window) {
		return errPrivate
	}
	if isOneOf(window, terminals) {
		return errTerminal
	}
	return nil
}

func (h *Hands) beforeClick(element Element) concern {
	switch {
	case element.Number == 0:
		return h.ask("Shall I click there?", "click without a number")
	case element.Name == "" && slices.Contains(pressable, element.Kind):
		return h.ask("Shall I press a button that has no name?", fmt.Sprintf("%s number %d", element.Kind, element.Number))
	case h.isWeighty(element.Name) && element.Kind != "text" && element.Kind != "field":
		return h.ask(fmt.Sprintf("Shall I click “%s”?", element.Name), fmt.Sprintf("%s “%s”", element.Kind, element.Name))
	default:
		return concern{}
	}
}

func (h *Hands) isWeighty(name string) bool {
	return weighty.MatchString(name) || saving.MatchString(name) && isOneOf(h.window, browsers)
}

// beforeClickInside asks everywhere but in a picture, because nobody can tell what is at that place.
func (h *Hands) beforeClickInside(element Element, place []int) concern {
	if h.isPaper(element) {
		return concern{}
	}
	return h.ask("Shall I click there?", fmt.Sprintf("%s “%s” at %v", element.Kind, element.Name, place))
}

// beforeTyping treats a new line like the Enter key, because that sends messages and forms.
func (h *Hands) beforeTyping(element Element, text string) concern {
	switch {
	case strings.ContainsAny(text, "\r\n") && isOneOf(h.window, browsers):
		return h.ask("Shall I type that? A new line may send it.", text)
	// In a dialog, one letter can press a button.
	case len(text) == 1 && element.Number == 0 && !isWritable(h.focused()):
		return h.ask("Shall I press "+text+"?", text)
	default:
		return concern{}
	}
}

func (h *Hands) beforeKeys(keys string) concern {
	// These keys press the button that has the focus.
	if focused := h.focused(); pressing.MatchString(keys) && slices.Contains(pressable, focused.Kind) {
		return h.beforeClick(focused)
	}
	switch {
	case keys == "f5" && isOneOf(h.window, browsers):
		return concern{}
	// Here it removes a part of a picture or of a text, which can be undone.
	case keys == "delete" && (isOneOf(h.window, drawingApps) || isWritable(h.focused())):
		return concern{}
	case keys == "ctrl+s" && !isOneOf(h.window, browsers):
		return concern{}
	case harmlessKeys.MatchString(keys):
		return concern{}
	case keys == "enter" && (!isOneOf(h.window, browsers) || h.isLookingUp()):
		return concern{}
	case entering.MatchString(keys):
		return h.ask("Shall I press Enter? It may send something.", keys)
	default:
		return h.ask("Shall I press "+strings.ReplaceAll(keys, "+", " ")+"?", keys)
	}
}

// isLookingUp is false for a full address, because opening one can send something to its owner.
func (h *Hands) isLookingUp() bool {
	return lookingUp.MatchString(h.typedIn.Name) && !leadsSomewhere.MatchString(h.typed)
}

func (h *Hands) focused() Element {
	for _, element := range h.elements {
		if strings.Contains(element.State, "focused") && (isWritable(element) || slices.Contains(pressable, element.Kind)) {
			return element
		}
	}
	return Element{}
}

func isWritable(element Element) bool { return element.Kind == "field" || element.Kind == "document" }

// beforeDrawing asks where dragging could move files or change something else than a picture.
func (h *Hands) beforeDrawing(element Element) concern {
	if h.isPaper(element) {
		return concern{}
	}
	return h.ask("Shall I drag the mouse there?", fmt.Sprintf("%s “%s”", element.Kind, element.Name))
}

func (h *Hands) isPaper(element Element) bool {
	return isOneOf(h.window, drawingApps) && (element.Kind == "area" || element.Kind == "image" || element.Kind == "document")
}

func isOneOf(window Window, apps []string) bool {
	return slices.ContainsFunc(apps, func(app string) bool { return strings.EqualFold(window.App, app) })
}

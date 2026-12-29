package desktop

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/commands"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

var (
	errPrivate     = errors.New("that app holds private messages or passwords, so nobody may look into it")
	errNothingRead = errors.New("read a window first")
	errNothingNew  = errors.New("all of it was drawn, but nothing new can be seen. Read the window: if a pencil or brush is selected, it was there already, so don't draw it again; otherwise select one first")
	errClosed      = errors.New("that window is closed")

	// Whatever can't be undone, stops something, costs money or reaches others needs a yes, whichever app it is in.
	weighty = regexp.MustCompile(`(?i)\b(?:send|post|publish|submit|reply|invite|delete|remove|discard|don'?t save|erase|empty|reset|replace|overwrite|clear (?:all|history|data|everything|browsing|cache|list)|pay|buy|purchase|order now|(?:place|complete|confirm) (?:your |the )?order|check ?out|subscribe|unsubscribe|donate|transfer|merge|approve|reject|complete|abandon|close pull request|allow|authori[sz]e|grant|sign ?out|log ?(?:out|off)|install|uninstall|restart|shut ?down|turn off|disable|stop|kill|end task|deploy|release|commit|push|rebase|revert|call|block)\b`)
	// agreeing buttons do whatever the rest of the window tells.
	agreeing = regexp.MustCompile(`(?i)^\W*(?:yes|ok|okay|continue|proceed|confirm|accept|agree|i agree)\b`)
	// pressable are the kinds that do something when they are clicked.
	pressable = []string{"button", "link", "menu item"}

	// harmlessKeys move around, edit what can be undone, or only change the view. All others need a yes.
	harmlessKeys   = regexp.MustCompile(`^(?:space|plus|minus|insert|tab|shift\+tab|escape|backspace|home|end|pageup|pagedown|(?:ctrl\+|shift\+|ctrl\+shift\+)?(?:left|right|up|down|home|end)|alt\+(?:left|right|up|down|tab|enter|f4)|ctrl\+(?:[a-c]|[e-p]|[r-z]|[0-9]|f4|tab|shift\+(?:tab|n|t|s|z)|plus|minus)|shift\+f10|f(?:[1-9]|1[0-2])|win|win\+(?:left|right|up|down|tab|[deisv]|shift\+s))$`)
	knownKeys      = regexp.MustCompile(`^(?:(?:ctrl|shift|alt|win)\+)*(?:[a-z0-9]|f(?:[1-9]|1[0-2])|enter|tab|escape|space|backspace|delete|insert|home|end|pageup|pagedown|left|right|up|down|plus|minus|win)$`)
	aroundPlus     = regexp.MustCompile(`\s*\+\s*`)
	pressing       = regexp.MustCompile(`^(?:enter|space)$`)
	leadsSomewhere = regexp.MustCompile(`[/\\?]`)
	// Together with alt, a letter presses a button too.
	oneLetter = regexp.MustCompile(`^(?:alt\+)?[a-z0-9]$`)
	deleting  = regexp.MustCompile(`^(?:shift\+)?delete$`)
	entering  = regexp.MustCompile(`(?:^|\+)enter$`)
	lookingUp = regexp.MustCompile(`(?i)search|address|find|filter|look up|go to|url`)
)

const (
	// longestLabel is how many words still name what something does. More are the title of what it leads to.
	longestLabel = 5
	// asksOnceMore is how long an app has to ask by itself about what the user just agreed to.
	asksOnceMore = 30 * time.Second
)

// concern is a question to ask first, or nil when nothing serious can come of it.
type concern struct{ question *tools.NeedsYes }

// agreement is the latest step, if the user said yes to it.
type agreement struct {
	app  string
	name string
	at   time.Time
}

func (c concern) unless(agreed string) error {
	if c.question == nil {
		return nil
	}
	return c.question.Unless(agreed)
}

// allows remembers what the user agreed to for the very next step only.
func (h *Hands) allows(caution concern, name, agreed string) error {
	if err := caution.unless(agreed); err != nil {
		return err
	}
	h.agreed = agreement{}
	if caution.question != nil {
		h.agreed = agreement{app: h.window.App, name: strings.ToLower(name), at: time.Now()}
	}
	return nil
}

// isAgreed is for the question that an app asks itself, such as "Delete this file?" after the user agreed to delete it.
func (h *Hands) isAgreed(name string) bool {
	isNext := h.agreed.app != "" && h.agreed.app == h.window.App && time.Since(h.agreed.at) < asksOnceMore
	return isNext && (agreeing.MatchString(name) || strings.ToLower(name) == h.agreed.name)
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

func (h *Hands) mayTouch(window Window, tool string) error {
	if h.isPrivate(window) {
		return errPrivate
	}
	if window.Kind == Terminal && (tool == "click" || tool == "draw") {
		return errClicksInTerminal
	}
	return nil
}

func (h *Hands) beforeClick(element Element) concern {
	switch {
	case element.Number == 0:
		return h.ask("Shall I click there?", "click without a number")
	case element.Name == "" && slices.Contains(pressable, element.Kind):
		return h.ask("Shall I press a button that has no name?", fmt.Sprintf("%s number %d", element.Kind, element.Number))
	case h.isAgreed(element.Name):
		return concern{}
	case isWeighty(element) || agreeing.MatchString(element.Name) && slices.Contains(pressable, element.Kind) && h.asksSomethingWeighty():
		return h.ask(fmt.Sprintf("Shall I click “%s”?", element.Name), fmt.Sprintf("%s “%s”", element.Kind, element.Name))
	default:
		return concern{}
	}
}

// isWeighty goes by the label of what is clicked. The title of a video or a file says nothing about what a click does.
func isWeighty(element Element) bool {
	switch element.Kind {
	case "text", "field", "document", "tab":
		return false
	case "button":
		return weighty.MatchString(element.Name)
	default:
		return len(strings.Fields(element.Name)) <= longestLabel && weighty.MatchString(element.Name)
	}
}

// asksSomethingWeighty is also true when nothing tells what the window asks.
func (h *Hands) asksSomethingWeighty() bool {
	isTold := false
	for _, element := range h.elements {
		if element.Kind != "text" {
			continue
		}
		isTold = true
		if weighty.MatchString(element.Name + " " + element.Value) {
			return true
		}
	}
	return !isTold || weighty.MatchString(h.window.Title)
}

// beforeAnswer is for a single letter, which presses a button in a dialog.
func (h *Hands) beforeAnswer(letter string) concern {
	if isWritable(h.focused()) || !h.asksSomethingWeighty() {
		return concern{}
	}
	return h.ask("Shall I press "+letter+"?", letter)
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
	case strings.ContainsAny(text, "\r\n") && h.window.Kind == Browser:
		return h.ask("Shall I type that? A new line may send it.", text)
	// In a dialog, one letter can press a button.
	case len(text) == 1 && element.Number == 0:
		return h.beforeAnswer(text)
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
	case oneLetter.MatchString(keys):
		return h.beforeAnswer(keys)
	// In a picture or a text it removes a part, which can be undone.
	case deleting.MatchString(keys) && (h.window.Kind == Drawing || isWritable(h.focused())):
		return concern{}
	case deleting.MatchString(keys):
		return h.ask("Shall I delete "+h.selected()+"?", keys)
	case harmlessKeys.MatchString(keys):
		return concern{}
	case keys == "enter" && (h.window.Kind != Browser || h.isLookingUp()):
		return concern{}
	case entering.MatchString(keys):
		return h.ask("Shall I press Enter? It may send something.", keys)
	default:
		return h.ask("Shall I press "+strings.ReplaceAll(keys, "+", " ")+"?", keys)
	}
}

// isLookingUp is false for an address, because opening one can send something to its owner.
func (h *Hands) isLookingUp() bool {
	return lookingUp.MatchString(h.typedIn.Name) && !leadsSomewhere.MatchString(h.typed) && !commands.IsAddress(strings.TrimSpace(h.typed))
}

func (h *Hands) focused() Element {
	for _, element := range h.elements {
		if strings.Contains(element.State, "focused") && (isWritable(element) || slices.Contains(pressable, element.Kind)) {
			return element
		}
	}
	return Element{}
}

// selected names what the delete key would remove.
func (h *Hands) selected() string {
	var names []string
	for _, element := range h.elements {
		if element.Name != "" && element.Kind != "tab" && strings.Contains(element.State, "selected") {
			names = append(names, "“"+element.Name+"”")
		}
	}
	if len(names) == 0 {
		return "what is selected"
	}
	return commands.Listed(names)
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
	return h.window.Kind == Drawing && (element.Kind == "area" || element.Kind == "image" || element.Kind == "document")
}

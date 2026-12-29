package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// desk is a working stand-in for the windows on a screen.
type desk struct {
	windows  []Window
	elements []Element
	clicked  []string
	places   [][]int
	typed    []string
	pressed  []string
	strokes  int
	onClick  func()
	onDrag   func()
	// isUnseen means that drawing changes nothing on the screen.
	isUnseen bool
	picture  Picture
}

func (d *desk) Windows(context.Context) ([]Window, error)             { return d.windows, nil }
func (d *desk) BringToFront(context.Context, Window) error            { return nil }
func (d *desk) Read(context.Context, Window) ([]Element, error)       { return d.elements, nil }
func (d *desk) Scroll(context.Context, Window, Element, string) error { return nil }
func (d *desk) Click(_ context.Context, _ Window, element Element, _ string, place []int) error {
	d.places = append(d.places, place)
	d.clicked = append(d.clicked, element.Name)
	if d.onClick != nil {
		d.onClick()
	}
	return nil
}
func (d *desk) Type(_ context.Context, _ Window, _ Element, text string, _ bool) error {
	d.typed = append(d.typed, text)
	return nil
}
func (d *desk) Press(_ context.Context, _ Window, keys string, _ bool) error {
	d.pressed = append(d.pressed, keys)
	return nil
}
func (d *desk) Picture(context.Context, Window) (Picture, error) { return d.picture, nil }
func (d *desk) Draw(context.Context, Window, Element, []int) (bool, error) {
	d.strokes++
	if d.onDrag != nil {
		d.onDrag()
	}
	return !d.isUnseen, nil
}

func (d *desk) touched() int { return len(d.clicked) + len(d.typed) + len(d.pressed) + d.strokes }

var private = []string{"ms-teams", "gmail"}

func in(app, title string, elements ...Element) *desk {
	kinds := map[string]WindowKind{"chrome": Browser, "mspaint": Drawing, "WindowsTerminal": Terminal}
	return &desk{windows: []Window{{ID: 1, App: app, Kind: kinds[app], Title: title, Front: true}}, elements: elements}
}

// use reads the window in front and then makes one call.
func use(t *testing.T, on *desk, tool, arguments string) (hands *Hands, said string, err error) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		hands = NewHands(on, nil, private)
		try(t, hands, "read_window", `{}`)
		said, err = attempt(hands, tool, arguments, "")
	})
	return hands, said, err
}

func attempt(hands *Hands, tool, arguments, agreed string) (string, error) {
	result, err := hands.Use(context.Background(), models.Call{Tool: tool, Arguments: json.RawMessage(arguments)}, agreed)
	return result.Text, err
}

func try(t *testing.T, hands *Hands, tool, arguments string) string {
	t.Helper()
	said, err := attempt(hands, tool, arguments, "")
	if err != nil {
		t.Fatal(err)
	}
	return said
}

func TestAWindowIsReadWithNumbersToWorkWith(t *testing.T) {
	notepad := in("Notepad", "list.txt - Notepad", Element{Number: 4, Kind: "document", Name: "Text editor", Value: "milk, eggs", State: "focused"})
	said := try(t, NewHands(notepad, nil, private), "read_window", `{"name":"notepad"}`)
	if !strings.Contains(said, `4 document "Text editor" = "milk, eggs" (focused)`) {
		t.Errorf("read %q", said)
	}
}

func TestSecretsOnTheScreenAreHidden(t *testing.T) {
	page := in("chrome", "Settings", Element{Number: 1, Kind: "text", Name: "password=hunter2hunter2"}, Element{Number: 2, Kind: "text", Name: "4111 1111 1111 1111"})
	said := try(t, NewHands(page, nil, private), "read_window", `{}`)
	if strings.Contains(said, "hunter2") || strings.Contains(said, "4111") {
		t.Errorf("read %q", said)
	}
}

func TestPrivateAppsAreNeverLookedInto(t *testing.T) {
	for _, window := range []*desk{in("ms-teams", "Chat"), in("chrome", "Inbox - Gmail - Google Chrome")} {
		window.elements = []Element{{Number: 1, Kind: "text", Name: "a private message"}}
		hands := NewHands(window, nil, private)
		if said := try(t, hands, "read_window", `{}`); strings.Contains(said, "a private message") {
			t.Errorf("%s was read: %q", window.windows[0].Title, said)
		}
		if seen := hands.Glance(context.Background()); strings.Contains(seen, "Chat") || strings.Contains(seen, "Inbox") {
			t.Errorf("a private title was told: %q", seen)
		}
	}
}

func TestATabThatTurnsPrivateIsNotReadEither(t *testing.T) {
	browser := in("chrome", "News", Element{Number: 1, Kind: "tab", Name: "Mail"})
	browser.onClick = func() {
		browser.windows = []Window{{ID: 1, App: "chrome", Title: "Inbox - Gmail"}}
		browser.elements = []Element{{Number: 2, Kind: "text", Name: "a private message"}}
	}
	if _, said, err := use(t, browser, "click", `{"number":1}`); err != nil || strings.Contains(said, "a private message") {
		t.Errorf("said %q, %v", said, err)
	}
}

func TestOrdinaryStepsNeedNoYes(t *testing.T) {
	search := Element{Number: 1, Kind: "field", Name: "Search the web"}
	for _, step := range []struct {
		on              *desk
		tool, arguments string
	}{
		{in("CalculatorApp", "Calculator", Element{Number: 1, Kind: "button", Name: "Seven"}), "click", `{"number":1}`},
		{in("CalculatorApp", "Calculator"), "type_text", `{"text":"10+2"}`},
		{in("CalculatorApp", "Calculator"), "press_keys", `{"keys":"Enter"}`},
		{in("Notepad", "Notepad", Element{Number: 1, Kind: "document"}), "type_text", `{"number":1,"text":"one\ntwo"}`},
		{in("chrome", "News", search), "type_text", `{"number":1,"text":"weather"}`},
		{in("chrome", "News"), "press_keys", `{"keys":"ctrl + t"}`},
		{in("mspaint", "Paint"), "press_keys", `{"keys":"delete"}`},
		{in("mspaint", "Paint"), "press_keys", `{"keys":"ctrl+s"}`},
		{in("explorer", "Files"), "press_keys", `{"keys":"f2"}`},
		{in("explorer", "Files"), "press_keys", `{"keys":"alt+f4"}`},
		{in("chrome", "Work item"), "press_keys", `{"keys":"ctrl+s"}`},
		{in("chrome", "Work item", Element{Number: 1, Kind: "button", Name: "Save"}), "click", `{"number":1}`},
		{in("chrome", "Videos", Element{Number: 1, Kind: "link", Name: "80. Avengers Assemble (The Avengers Complete Score) 1 minute, 31 seconds"}), "click", `{"number":1}`},
		{in("mspaint", "Paint", Element{Number: 1, Kind: "button", Name: "OK"}, Element{Number: 2, Kind: "text", Name: "Width in pixels"}), "click", `{"number":1}`},
		{in("CalculatorApp", "Calculator", Element{Number: 1, Kind: "text", Name: "Display is 0"}), "press_keys", `{"keys":"7"}`},
		{in("mspaint", "Save as", Element{Number: 1, Kind: "button", Name: "Save"}), "click", `{"number":1}`},
		{in("mspaint", "Paint", Element{Number: 1, Kind: "area"}), "click", `{"number":1,"at":[50,20]}`},
		{in("Notepad", "Notepad", Element{Number: 1, Kind: "document", State: "focused"}), "press_keys", `{"keys":"delete"}`},
		{in("mspaint", "Paint", Element{Number: 1, Kind: "area"}), "draw", `{"number":1,"strokes":[[[10,10],[90,90]]]}`},
	} {
		if _, said, err := use(t, step.on, step.tool, step.arguments); err != nil || step.on.touched() != 1 {
			t.Errorf("%s %s: said %q, %v, done %d times", step.tool, step.arguments, said, err, step.on.touched())
		}
	}
}

func TestWhatCannotBeUndoneNeedsAYes(t *testing.T) {
	button := func(name string) Element { return Element{Number: 1, Kind: "button", Name: name} }
	focused := Element{Number: 1, Kind: "button", Name: "Delete all", State: "focused"}
	for _, step := range []struct {
		on              *desk
		tool, arguments string
	}{
		{in("chrome", "Shop", button("Place order")), "click", `{"number":1}`},
		{in("chrome", "Form", button("Send message")), "click", `{"number":1}`},
		{in("chrome", "PR", button("Complete merge")), "click", `{"number":1}`},
		{in("Notepad", "Notepad", button("Don't save")), "click", `{"number":1}`},
		{in("chrome", "Page", button("")), "click", `{"number":1}`},
		{in("chrome", "PR", Element{Number: 1, Kind: "menu item", Name: "Approve with suggestions"}), "click", `{"number":1}`},
		{in("explorer", "Delete File", button("Yes"), Element{Number: 2, Kind: "text", Name: "Do you want this?"}), "click", `{"number":1}`},
		{in("notepad", "Notepad", button("OK"), Element{Number: 2, Kind: "text", Name: "This will overwrite the file."}), "click", `{"number":1}`},
		{in("notepad", "Notepad", button("Yes")), "click", `{"number":1}`},
		{in("explorer", "Files", Element{Number: 2, Kind: "text", Name: "Delete this file?"}), "press_keys", `{"keys":"alt+y"}`},
		{in("chrome", "Map", Element{Number: 1, Kind: "area"}), "click", `{"number":1,"at":[50,20]}`},
		{in("chrome", "Page"), "press_keys", `{"keys":"enter"}`},
		{in("chrome", "Page"), "press_keys", `{"keys":"ctrl+enter"}`},
		{in("chrome", "Page"), "type_text", `{"text":"hello\n"}`},
		{in("explorer", "Files"), "press_keys", `{"keys":"delete"}`},
		{in("explorer", "Files"), "press_keys", `{"keys":"ctrl+d"}`},
		{in("explorer", "Files"), "press_keys", `{"keys":"shift+delete"}`},
		{in("explorer", "Files"), "press_keys", `{"keys":"win+r"}`},
		{in("explorer", "Files", focused), "press_keys", `{"keys":"enter"}`},
		{in("explorer", "Files", focused), "press_keys", `{"keys":"space"}`},
		{in("explorer", "Files"), "type_text", `{"text":"y"}`},
		{in("explorer", "Files", Element{Number: 1, Kind: "area"}), "draw", `{"number":1,"strokes":[[[10,10],[90,90]]]}`},
	} {
		hands, _, err := use(t, step.on, step.tool, step.arguments)
		var needs tools.NeedsYes
		if !errors.As(err, &needs) || step.on.touched() != 0 {
			t.Errorf("%s %s: got %v, done %d times", step.tool, step.arguments, err, step.on.touched())
			continue
		}
		synctest.Test(t, func(t *testing.T) {
			if _, err := attempt(hands, step.tool, step.arguments, needs.Agreement()); err != nil || step.on.touched() != 1 {
				t.Errorf("%s %s after a yes: %v, done %d times", step.tool, step.arguments, err, step.on.touched())
			}
		})
	}
}

func TestAnAppThatAsksAgainAboutWhatTheUserAgreedToIsNotAskedTwice(t *testing.T) {
	const click = `{"number":1}`
	synctest.Test(t, func(t *testing.T) {
		explorer := in("explorer", "Recycle Bin", Element{Number: 1, Kind: "button", Name: "Empty Recycle Bin"})
		dialog := []Element{{Number: 1, Kind: "button", Name: "Yes"}, {Number: 2, Kind: "text", Name: "Permanently delete these 5 items?"}}
		explorer.onClick = func() { explorer.elements = dialog }
		hands := NewHands(explorer, nil, private)
		try(t, hands, "read_window", `{}`)
		_, err := attempt(hands, "click", click, "")
		needs, isQuestion := errors.AsType[tools.NeedsYes](err)
		if !isQuestion {
			t.Fatalf("not asked: %v", err)
		}
		if _, err := attempt(hands, "click", click, needs.Agreement()); err != nil {
			t.Fatal(err)
		}
		try(t, hands, "read_window", `{}`)
		try(t, hands, "click", click)
		if !slices.Equal(explorer.clicked, []string{"Empty Recycle Bin", "Yes"}) {
			t.Errorf("clicked %q", explorer.clicked)
		}
		if _, err := attempt(hands, "click", click, ""); asks(t, err) == "" {
			t.Error("one yes counted for a second dialog")
		}
	})
}

func TestAYesIsNotKeptForALaterDialog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		explorer := in("explorer", "Files", Element{Number: 1, Kind: "item", Name: "house.png", State: "selected"})
		hands := NewHands(explorer, nil, private)
		try(t, hands, "read_window", `{}`)
		_, err := attempt(hands, "press_keys", `{"keys":"delete"}`, "")
		needs, _ := errors.AsType[tools.NeedsYes](err)
		if needs.Question != "Shall I delete “house.png”?" {
			t.Fatalf("asked %q", needs.Question)
		}
		if _, err := attempt(hands, "press_keys", `{"keys":"delete"}`, needs.Agreement()); err != nil {
			t.Fatal(err)
		}
		time.Sleep(asksOnceMore)
		explorer.elements = []Element{{Number: 1, Kind: "button", Name: "Yes"}, {Number: 2, Kind: "text", Name: "Delete everything?"}}
		try(t, hands, "read_window", `{}`)
		if _, err := attempt(hands, "click", `{"number":1}`, ""); asks(t, err) == "" {
			t.Error("an old yes still counted")
		}
	})
}

func TestEnterSearchesButDoesNotOpenAFullAddress(t *testing.T) {
	for text, isFree := range map[string]bool{"weather in Pune": true, "https://example.com/?seen=secret": false, "private-words.example.com": false, "What is node.js": true} {
		browser := in("chrome", "New tab", Element{Number: 1, Kind: "field", Name: "Address and search bar"})
		synctest.Test(t, func(t *testing.T) {
			hands := NewHands(browser, nil, private)
			try(t, hands, "read_window", `{}`)
			try(t, hands, "type_text", `{"number":1,"text":"`+text+`"}`)
			if _, err := attempt(hands, "press_keys", `{"keys":"enter"}`, ""); (err == nil) != isFree {
				t.Errorf("%q: got %v", text, err)
			}
		})
	}
}

func TestDrawingStopsAtOnceWhenTheUserStopsJarvis(t *testing.T) {
	paint := in("mspaint", "Paint", Element{Number: 1, Kind: "area"})
	ctx, stop := context.WithCancel(context.Background())
	paint.onDrag = stop
	hands := NewHands(paint, nil, private)
	try(t, hands, "read_window", `{}`)
	strokes := `{"number":1,"strokes":[[[1,1],[2,2]],[[3,3],[4,4]],[[5,5],[6,6]]]}`
	_, err := hands.Use(ctx, models.Call{Tool: "draw", Arguments: json.RawMessage(strokes)}, "")
	if !errors.Is(err, context.Canceled) || paint.strokes != 1 {
		t.Errorf("drew %d strokes, %v", paint.strokes, err)
	}
}

func TestLongTextIsTypedInOrderAndInPieces(t *testing.T) {
	notepad := in("Notepad", "Notepad")
	long := strings.Repeat("héllo ", 50)
	if _, _, err := use(t, notepad, "type_text", `{"text":"`+long+`"}`); err != nil || len(notepad.typed) < 2 || strings.Join(notepad.typed, "") != long {
		t.Errorf("typed %d pieces, %v", len(notepad.typed), err)
	}
}

func TestMistakesOfTheModelAreExplainedToIt(t *testing.T) {
	for tool, arguments := range map[string]string{"click": `{"number":99}`, "draw": `{"number":1,"strokes":[[[10,10],[300,10]]]}`, "type_text": `{"text":5}`} {
		paint := in("mspaint", "Paint", Element{Number: 1, Kind: "area"})
		if _, said, err := use(t, paint, tool, arguments); err != nil || said == "" || paint.touched() != 0 {
			t.Errorf("%s: said %q, %v", tool, said, err)
		}
	}
}

func TestEveryToolOfTheHandsIsForACapableModel(t *testing.T) {
	offers := NewHands(in("Notepad", "Notepad"), nil, private).Offers()
	if slices.ContainsFunc(offers, func(tool models.Tool) bool { return !tool.Demanding }) {
		t.Error("a small model was offered to click and type")
	}
}

func TestAPictureIsFinishedBeforeItIsJudged(t *testing.T) {
	for _, isUnseen := range []bool{false, true} {
		paint := in("mspaint", "Paint", Element{Number: 1, Kind: "area"})
		paint.isUnseen = isUnseen
		hands := NewHands(paint, nil, nil)
		try(t, hands, "read_window", `{}`)
		result, err := hands.Use(t.Context(), models.Call{Tool: "draw", Arguments: json.RawMessage(`{"number":1,"strokes":[[[1,1],[2,2]],[[3,3],[4,4]]]}`)}, "")
		if err != nil || paint.strokes != 2 || result.Failed != isUnseen {
			t.Errorf("unseen %t: %d strokes, %+v, %v", isUnseen, paint.strokes, result, err)
		}
	}
}

func TestKeysArePressedInTurn(t *testing.T) {
	for keys, want := range map[string][]string{
		"right right right": {"right", "right", "right"},
		"Ctrl + A, Right":   {"ctrl+a", "right"},
		"tab enter":         nil,
		"rightright":        nil,
	} {
		paint := in("mspaint", "Paint")
		hands := NewHands(paint, nil, nil)
		try(t, hands, "read_window", `{}`)
		if _, err := hands.Use(t.Context(), models.Call{Tool: "press_keys", Arguments: json.RawMessage(`{"keys":"` + keys + `"}`)}, ""); err != nil || !slices.Equal(paint.pressed, want) {
			t.Errorf("%q pressed %q, want %q, %v", keys, paint.pressed, want, err)
		}
	}
}

func TestOnePlaceInAPictureCanBeClicked(t *testing.T) {
	paint := in("mspaint", "Paint", Element{Number: 1, Kind: "area"})
	hands := NewHands(paint, nil, private)
	try(t, hands, "read_window", `{}`)
	for _, mistake := range []string{`{"number":1,"at":[50]}`, `{"number":1,"at":[50,101]}`} {
		try(t, hands, "click", mistake)
	}
	try(t, hands, "click", `{"number":1,"at":[50.5,20]}`)
	if len(paint.places) != 1 || !slices.Equal(paint.places[0], []int{5050, 2000}) {
		t.Errorf("clicked at %v", paint.places)
	}
}

func TestTheModelLearnsWhetherAClickHadAnEffect(t *testing.T) {
	file := Element{Number: 2, Kind: "item", Name: "house.png"}
	open := Element{Number: 1, Kind: "button", Name: "Open"}
	for _, hasEffect := range []bool{true, false} {
		explorer := in("explorer", "Pictures", open, file)
		if hasEffect {
			explorer.onClick = func() { explorer.elements = []Element{open} }
		}
		hands := NewHands(explorer, nil, private)
		try(t, hands, "read_window", `{}`)
		if said := try(t, hands, "click", `{"number":1}`); strings.Contains(said, "nothing in the window changed") == hasEffect || !strings.Contains(said, `Clicked button "Open"`) {
			t.Errorf("effect %t: said %q", hasEffect, said)
		}
	}
}

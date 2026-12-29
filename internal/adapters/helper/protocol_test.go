package helper

import (
	"bytes"
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/desktop"
)

type exchange struct{ Request, Reply json.RawMessage }

// agreed are the examples that every desktop helper keeps to as well.
func agreed(t *testing.T) (all []exchange) {
	t.Helper()
	written, err := os.ReadFile("../../../platform/protocol.json")
	if err != nil {
		t.Fatal(err)
	}
	var protocol struct{ Exchanges []exchange }
	if err := json.Unmarshal(written, &protocol); err != nil {
		t.Fatal(err)
	}
	for _, each := range protocol.Exchanges {
		all = append(all, exchange{Request: inOneLine(t, each.Request), Reply: inOneLine(t, each.Reply)})
	}
	return all
}

func inOneLine(t *testing.T, written json.RawMessage) json.RawMessage {
	t.Helper()
	var line bytes.Buffer
	if err := json.Compact(&line, written); err != nil {
		t.Fatal(err)
	}
	return line.Bytes()
}

// steps use everything a helper can do, in the order of the examples, and give what comes back.
var steps = []func(t *testing.T, h *Helper) (any, error){
	func(t *testing.T, h *Helper) (any, error) { return h.Apps(t.Context(), false) },
	func(t *testing.T, h *Helper) (any, error) { return h.Apps(t.Context(), true) },
	func(t *testing.T, h *Helper) (any, error) {
		return nil, h.Open(t.Context(), desktop.App{ID: "notepad-id"})
	},
	func(t *testing.T, h *Helper) (any, error) { return nil, h.Browse(t.Context(), "https://example.com/") },
	func(t *testing.T, h *Helper) (any, error) { return h.Windows(t.Context()) },
	func(t *testing.T, h *Helper) (any, error) { return nil, h.BringToFront(t.Context(), notes) },
	func(t *testing.T, h *Helper) (any, error) { return nil, h.Arrange(t.Context(), notes, "left") },
	func(t *testing.T, h *Helper) (any, error) { return nil, h.Close(t.Context(), notes) },
	func(t *testing.T, h *Helper) (any, error) { return h.Read(t.Context(), notes) },
	func(t *testing.T, h *Helper) (any, error) {
		return nil, h.Click(t.Context(), notes, field, "double", []int{10, 20})
	},
	func(t *testing.T, h *Helper) (any, error) { return nil, h.Type(t.Context(), shell, field, "ls", true) },
	func(t *testing.T, h *Helper) (any, error) { return nil, h.Press(t.Context(), notes, "ctrl+n", false) },
	func(t *testing.T, h *Helper) (any, error) {
		return h.Draw(t.Context(), notes, field, []int{1, 2, 3, 4})
	},
	func(t *testing.T, h *Helper) (any, error) { return nil, h.Scroll(t.Context(), notes, field, "down") },
	func(t *testing.T, h *Helper) (any, error) { return nil, h.ChangeWallpaper(t.Context()) },
	func(t *testing.T, h *Helper) (any, error) { return nil, h.SwitchDesktop(t.Context(), "next") },
	func(t *testing.T, h *Helper) (any, error) { return h.ChangeVolume(t.Context(), "up") },
	func(t *testing.T, h *Helper) (any, error) { return h.MicrophoneUsers(t.Context()) },
	func(t *testing.T, h *Helper) (any, error) { return h.Played(t.Context(), 1500*time.Millisecond) },
	func(t *testing.T, h *Helper) (any, error) {
		picture, err := h.Picture(t.Context(), notes)
		if err != nil {
			return nil, err
		}
		return []any{picture.Image.At(0, 0), picture.Image.At(1, 0), picture.Texts[0].Text, picture.Texts[0].Place.Dx()}, nil
	},
	func(t *testing.T, h *Helper) (any, error) { return nil, h.ControlMedia(t.Context(), "pause") },
}

var (
	notes = desktop.Window{ID: 7, Title: "Shopping", App: "notepad", Front: true}
	shell = desktop.Window{ID: 8, Title: "zsh", App: "WindowsTerminal", Kind: desktop.Terminal, Minimised: true}
	field = desktop.Element{Number: 3, Kind: "field", Name: "Text editor", Value: "Milk", State: "focused"}
)

// comesBack is what the steps with an answer give.
var comesBack = map[int]any{
	0:  []desktop.App{{ID: "notepad-id", Name: "Notepad"}},
	1:  []desktop.App{},
	4:  []desktop.Window{notes, shell},
	8:  []desktop.Element{field},
	12: true,
	16: 40,
	17: []string{"Teams"},
	18: []float32{0, 0.5, -0.5},
	19: []any{color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}, "Milk", 1},
}

func TestJarvisSpeaksTheAgreedProtocol(t *testing.T) {
	examples := agreed(t)
	if len(examples) != len(steps) {
		t.Fatalf("there are %d examples for %d steps", len(examples), len(steps))
	}
	folder := t.TempDir()
	var replies strings.Builder
	for _, example := range examples {
		replies.Write(append(example.Reply, '\n'))
	}
	if err := os.WriteFile(filepath.Join(folder, "replies"), []byte(replies.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	helper := helperThat(t, `exec 3<'`+folder+`/replies'; while read -r asked; do echo "$asked" >> '`+folder+`/asked'; read -r reply <&3; echo "$reply"; done`)
	for i, step := range steps {
		got, err := step(t, helper)
		if refused := strings.Contains(string(examples[i].Reply), `"error"`); refused != (err != nil) {
			t.Errorf("%s: %v", examples[i].Request, err)
		}
		if want := comesBack[i]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s gave %+v, want %+v", examples[i].Request, got, want)
		}
	}
	asked, err := os.ReadFile(filepath.Join(folder, "asked"))
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(strings.TrimSpace(string(asked)), "\n") {
		if line != string(examples[i].Request) {
			t.Errorf("asked %s\nagreed %s", line, examples[i].Request)
		}
	}
}

func TestADamagedPictureIsNotShown(t *testing.T) {
	for _, damaged := range []picture{{}, {Width: 1 << 20, Height: 1 << 20}, {Width: 4, Height: 4, Pixels: "nonsense"}, {Width: 400, Height: 400, Pixels: "eJwDAAAAAAE="}} {
		if shown, err := damaged.unpacked(); err == nil || shown.Image != nil {
			t.Errorf("%dx%d was shown", damaged.Width, damaged.Height)
		}
	}
}

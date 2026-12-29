package assistant

import (
	"context"
	"strings"
	"testing"

	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// diary is a working stand-in for memory, with a wish about Notepad.
type diary struct{ added int }

func (d *diary) Offers() []models.Tool { return []models.Tool{{Name: "remember"}} }

func (d *diary) Use(context.Context, models.Call, string) (tools.Result, error) {
	d.added++
	return tools.Result{Text: "I'll remember that."}, nil
}

func (d *diary) Wishes() string { return "- Put Notepad on the left." }

func (d *diary) Concerns(name string) bool { return name == "notepad" || name == "youtube" }

func (d *diary) AfterReading(call models.Call) *tools.NeedsYes {
	if call.Tool != "remember" {
		return nil
	}
	return &tools.NeedsYes{Question: "Shall I remember this?"}
}

func TestTheModelIsToldWhatTheUserWants(t *testing.T) {
	model := says("Hello.")
	New(&screen{}, model, quarterPastNine, World{Sites: sites}, &diary{}).Answer(t.Context(), "hello")
	if told := model.asked[0].Instructions; !strings.Contains(told, "Keep to it in everything you do:\n- Put Notepad on the left.") {
		t.Errorf("it is told %q", told)
	}
}

func TestAPlainCommandGoesToTheModelOnlyWhenTheUserToldSomethingAboutIt(t *testing.T) {
	for request, isAsked := range map[string]bool{"open notepad": true, "open calculator and notepad": true, "play some jazz": true, "open calculator": false, "what time is it": false} {
		on, model := &screen{apps: []string{"notepad", "calculator"}}, says("There you are.")
		New(on, model, quarterPastNine, World{Sites: sites}, &diary{}).Answer(t.Context(), request)
		if (len(model.asked) > 0) != isAsked {
			t.Errorf("%q: asked the model %d times, did %v", request, len(model.asked), on.done)
		}
	}
}

func TestAPlainCommandStillWorksWhenNoModelCanReadTheWishes(t *testing.T) {
	on := &screen{apps: []string{"notepad"}}
	reply := New(on, &scripted{err: models.ErrNoModel}, quarterPastNine, World{Sites: sites}, &diary{}).Answer(t.Context(), "open notepad")
	if !reply.Worked || len(on.done) != 1 {
		t.Errorf("got %+v, done %v", reply, on.done)
	}
}

func TestWhatWasReadCantDecideWhatIsRemembered(t *testing.T) {
	keeps := &diary{}
	jarvis := New(&screen{}, asksFor(call("read_report", `{}`), call("remember", `{}`)), quarterPastNine, World{Sites: sites}, keeps, report{})
	if reply := jarvis.Answer(t.Context(), "What does it say?"); reply.Asks == nil || keeps.added != 0 {
		t.Errorf("got %+v after remembering %d things", reply, keeps.added)
	}
	if jarvis.Answer(t.Context(), "yes"); keeps.added != 1 {
		t.Errorf("after a yes it remembered %d things", keeps.added)
	}
	told := &diary{}
	if reply := New(&screen{}, asksFor(call("remember", `{}`)), quarterPastNine, World{Sites: sites}, told).Answer(t.Context(), "Remember this"); reply.Asks != nil || told.added != 1 {
		t.Errorf("when the user says it: %+v after %d", reply, told.added)
	}
}

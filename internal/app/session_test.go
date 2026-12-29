package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/assistant"
	"github.com/deep-muni/voice-assistant/internal/core/screen"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
	"github.com/deep-muni/voice-assistant/internal/core/work"
)

// desk is a working stand-in for Jarvis, its voice and its screen. Work called "long" lasts until it is stopped.
type desk struct {
	mu     sync.Mutex
	shown  screen.State
	awake  bool
	asleep bool
	slow   bool
}

func (d *desk) Answer(ctx context.Context, request string) assistant.Reply {
	if request == "long" || d.slow {
		<-ctx.Done()
	}
	if request == "delete it" {
		return assistant.Reply{Text: "Shall I?", Asks: &tools.NeedsYes{Question: "Shall I?", Exactly: "rm it"}}
	}
	return assistant.Reply{Text: "Did " + request + ".", Worked: true}
}

func (d *desk) Report(_ context.Context, news tools.News) string {
	return news.Title + ": " + news.Said
}

func (d *desk) Wake()    { d.awake = true }
func (d *desk) Quiet()   { d.asleep = true }
func (d *desk) Settled() {}

func (d *desk) show(state screen.State) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.shown = state
}

func (d *desk) session() *session {
	started := newSession(d, d.show)
	started.voice = d
	return started
}

func (d *desk) expect(t *testing.T, mode screen.Mode, text string, list ...string) {
	t.Helper()
	synctest.Wait()
	d.mu.Lock()
	defer d.mu.Unlock()
	var titles []string
	for _, item := range d.shown.Work {
		titles = append(titles, string(item.Status)+" "+item.Title)
	}
	if d.shown.Mode != mode || d.shown.Text != text || !slices.Equal(titles, list) {
		t.Errorf("shows %s %q with %q, want %s %q with %q", d.shown.Mode, d.shown.Text, titles, mode, text, list)
	}
}

func TestATypedRequestIsCarriedOutAndShown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var d desk
		d.session().obey(t.Context(), screen.Press{Did: "ask", Text: "mute"})
		d.expect(t, screen.Succeeded, "Did mute.")
	})
}

func TestStopEndsTheWorkAndTheListening(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var d desk
		session := d.session()
		session.obey(t.Context(), screen.Press{Did: "ask", Text: "long"})
		d.expect(t, screen.Working, "")
		session.obey(t.Context(), screen.Press{Did: "stop"})
		d.expect(t, screen.Succeeded, "Stopped.")
		if !d.asleep {
			t.Error("Jarvis went on listening")
		}
	})
}

// pressed records what the window asked for.
type pressed struct{ did []string }

func (j *pressed) Stop(id string) { j.did = append(j.did, "stop "+id) }
func (j *pressed) Show(id string) { j.did = append(j.did, "show "+id) }

func TestBackgroundWorkIsOpenedAndStoppedFromTheWindow(t *testing.T) {
	var d desk
	var asked pressed
	session := d.session()
	session.jobs = &asked
	session.obey(t.Context(), screen.Press{Did: "open", ID: "job1"})
	session.obey(t.Context(), screen.Press{Did: "cancel", ID: "job2"})
	if !slices.Equal(asked.did, []string{"show job1", "stop job2"}) {
		t.Errorf("did %q", asked.did)
	}
}

func TestTheOrbWakesJarvisAndTheCountOpensTheList(t *testing.T) {
	var d desk
	presses := make(chan screen.Press, 3)
	presses <- screen.Press{Did: "listen"}
	presses <- screen.Press{Did: "toggleList"}
	presses <- screen.Press{Did: "launch missiles"}
	close(presses)
	session := d.session()
	session.board.Running([]work.Item{{ID: "job1", Status: work.Doing, Title: "start the server"}})
	if err := session.follow(t.Context(), presses); !errors.Is(err, errWindowLost) {
		t.Errorf("a window that disappeared gave %v", err)
	}
	if !d.awake || !d.shown.ListOpen {
		t.Errorf("awake is %t, the list is open: %t", d.awake, d.shown.ListOpen)
	}
}

func TestClosingJarvisIsNotAFailure(t *testing.T) {
	var d desk
	presses := make(chan screen.Press, 1)
	presses <- screen.Press{Did: "close"}
	if err := d.session().follow(t.Context(), presses); err != nil {
		t.Errorf("got %v", err)
	}
}

func TestWordsAreLoggedOnlyWhenAskedFor(t *testing.T) {
	usual := slog.Default()
	t.Cleanup(func() { slog.SetDefault(usual) })
	for _, logsWords := range []bool{false, true} {
		var log bytes.Buffer
		slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
		var d desk
		session := d.session()
		session.logsWords = logsWords
		session.answerAloud(t.Context(), "open notepad")
		if !strings.Contains(log.String(), "worked=") || strings.Contains(log.String(), "notepad") != logsWords {
			t.Errorf("log words %t: wrote %s", logsWords, &log)
		}
	}
}

func TestAQuestionStaysOnTheScreenUntilItIsAnswered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var d desk
		session := d.session()
		session.obey(t.Context(), screen.Press{Did: "ask", Text: "delete it"})
		d.expect(t, screen.Asking, "Shall I?", "needs-you Shall I?")
		if ask := d.shown.Work[0].Ask; ask == nil || ask.Exactly != "rm it" {
			t.Errorf("shows %+v", ask)
		}
		session.obey(t.Context(), screen.Press{Did: "answer", Text: "yes"})
		d.expect(t, screen.Succeeded, "Did yes.")
	})
}

func TestWorkForTheUserIsNotListedAsBackgroundWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var d desk
		session := d.session()
		session.obey(t.Context(), screen.Press{Did: "ask", Text: "delete it"})
		synctest.Wait()
		d.slow = true
		session.obey(t.Context(), screen.Press{Did: "answer", Text: "yes"})
		d.expect(t, screen.Working, "")
		session.obey(t.Context(), screen.Press{Did: "stop"})
	})
}

func TestAQuestionDisappearsWhenNobodyAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var d desk
		d.session().obey(t.Context(), screen.Press{Did: "ask", Text: "delete it"})
		time.Sleep(46 * time.Second)
		d.expect(t, screen.Idle, "")
	})
}

func TestWhatGoesOnInTheBackgroundIsListed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var d desk
		session := d.session()
		session.showRunning([]tools.Running{{ID: "job1", Title: "start the server"}})
		d.expect(t, screen.Idle, "", "doing start the server")
		session.showRunning([]tools.Running{{ID: "job1", Title: "Timer", Due: time.Now()}})
		if detail := d.shown.Work[0].Detail; !strings.HasPrefix(detail, "At ") {
			t.Errorf("a timer shows %q", detail)
		}
		session.showRunning(nil)
		d.expect(t, screen.Idle, "")
	})
}

func TestASpokenAnswerIsNotWrittenUnlessAskedFor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var d desk
		session := d.session()
		session.answerAloud(t.Context(), "mute")
		d.expect(t, screen.Succeeded, "")
		session.board.ShowsWords = true
		session.answerAloud(t.Context(), "mute")
		d.expect(t, screen.Succeeded, "Did mute.")
	})
}

func TestAReminderIsSeenOnTimeEvenWhenItCantBeSaidYet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var d desk
		session := d.session()
		session.tell(tools.News{Title: "Timer", Outcome: tools.Outcome{Said: "Your timer is up.", InWords: true}})
		d.expect(t, screen.Succeeded, "Your timer is up.")
	})
}

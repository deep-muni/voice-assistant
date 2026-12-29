package reminders

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/tools"
	"github.com/deep-muni/voice-assistant/internal/core/tools/toolstest"
)

// drawer keeps reminders as long as the test lasts.
type drawer struct {
	mu     sync.Mutex
	all    []Reminder
	broken error
}

func (d *drawer) Read() ([]Reminder, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.all), d.broken
}

func (d *drawer) Write(all []Reminder) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.all = all
	return d.broken
}

func (d *drawer) kept() []Reminder {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.all)
}

func (d *drawer) breaks(how error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.broken = how
}

// room is one run of Jarvis, in which everything told is kept.
type room struct {
	*Reminders
	background *tools.Background
	told       chan string
}

func inUTC() time.Time { return time.Now().UTC() }

func start(store Store) room {
	background, told := tools.NewBackground(nil), make(chan string, 10)
	background.Watch(func([]tools.Running) {}, func(news tools.News) {
		told <- news.Said
		news.Told()
	})
	return room{New(store, background, inUTC), background, told}
}

func (r room) hears(t *testing.T, want ...string) {
	t.Helper()
	synctest.Wait()
	var heard []string
	for len(r.told) > 0 {
		heard = append(heard, <-r.told)
	}
	if !slices.Equal(heard, want) {
		t.Errorf("heard %q, want %q", heard, want)
	}
}

// The clock of a test begins at midnight UTC on Saturday, 1 January 2000.

func TestAReminderIsToldWhenItIsDueAndNotBefore(t *testing.T) {
	for name, test := range map[string]struct {
		about, when, promise, told string
		after                      time.Duration
	}{
		"timer":            {"", "10m", "Your timer for 10 minutes is running.", "Your timer for 10 minutes is up.", 10 * time.Minute},
		"spoken length":    {"", "1h 1m 1s", "Your timer for 1 hour 1 minute 1 second is running.", "Your timer for 1 hour 1 minute 1 second is up.", time.Hour + time.Minute + time.Second},
		"alarm":            {"", "7:00", "Your alarm is set for 7:00 AM.", "This is your alarm for 7:00 AM.", 7 * time.Hour},
		"in a while":       {"call your mother.", "20m", "I'll remind you in 20 minutes.", "You asked me to remind you: call your mother.", 20 * time.Minute},
		"at a time":        {"leave", "17:00", "I'll remind you at 5:00 PM.", "You asked me to remind you: leave.", 17 * time.Hour},
		"whichever first":  {"leave", "5:00 or 17:00", "I'll remind you at 5:00 AM.", "You asked me to remind you: leave.", 5 * time.Hour},
		"time that is now": {"leave", "0:00", "I'll remind you at 12:00 AM tomorrow.", "You asked me to remind you: leave.", 24 * time.Hour},
		"on a day":         {"leave", "2000-01-03 09:00", "I'll remind you at 9:00 AM on Monday, 3 January.", "You asked me to remind you: leave.", 57 * time.Hour},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := &drawer{}
				here := start(store)
				if result := here.Remind(test.about, test.when); result.Failed || result.Text != test.promise {
					t.Errorf("promised %+v", result)
				}
				time.Sleep(test.after - time.Second)
				here.hears(t)
				time.Sleep(time.Second)
				here.hears(t, test.told)
				if len(store.kept()) > 0 {
					t.Errorf("it is still kept: %+v", store.kept())
				}
			})
		})
	}
}

func TestWhatIsNotDueYetOutlivesJarvis(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &drawer{}
		before := start(store)
		before.Remind("", "10m")
		before.Remind("call Sam", "2h")
		before.background.Close()
		time.Sleep(time.Hour)
		before.hears(t)
		after := start(store)
		after.Resume()
		after.hears(t, "Your timer for 10 minutes is up. That was due at 12:10 AM, when I couldn't tell you.")
		time.Sleep(time.Hour)
		after.hears(t, "You asked me to remind you: call Sam.")
	})
}

func TestAReminderThatJarvisCouldNotTellBeforeItEndedIsToldAtTheNextStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &drawer{}
		busy := start(store)
		busy.background.Watch(func([]tools.Running) {}, func(tools.News) {})
		busy.Remind("call Sam", "10m")
		time.Sleep(10 * time.Minute)
		busy.background.Close()
		after := start(store)
		after.Resume()
		after.hears(t, "You asked me to remind you: call Sam.")
		if left := store.kept(); len(left) > 0 {
			t.Errorf("it is still kept: %+v", left)
		}
	})
}

func TestTimeThatPassesWhileTheComputerSleepsCounts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		here, slept := start(&drawer{}), make(chan time.Duration, 1)
		slept <- 0
		here.now = func() time.Time {
			asleep := <-slept
			slept <- asleep
			return inUTC().Add(asleep)
		}
		here.Remind("", "2h")
		<-slept
		slept <- 2 * time.Hour
		time.Sleep(glances)
		here.hears(t, "Your timer for 2 hours is up.")
	})
}

func TestACancelledReminderIsNotToldAndNotKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &drawer{}
		here := start(store)
		here.Remind("", "10m")
		here.Remind("call Sam", "20m")
		if seen := here.background.Glance(t.Context()); !strings.Contains(seen, "job1 (Timer for 10 minutes) is due at") || !strings.Contains(seen, "which is in 10m0s") {
			t.Errorf("the model sees %q", seen)
		}
		here.background.Stop("job1")
		synctest.Wait()
		if len(store.kept()) != 1 || store.kept()[0].About != "call Sam" {
			t.Errorf("kept %+v", store.kept())
		}
		time.Sleep(time.Hour)
		here.hears(t, "You asked me to remind you: call Sam.")
	})
}

func TestAReminderTheUserDeletedFromTheFileIsNotTold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &drawer{}
		here := start(store)
		here.Remind("", "10m")
		_ = store.Write(nil)
		time.Sleep(time.Hour)
		here.hears(t)
	})
}

func TestAReminderIsStillToldWhenItsFileBreaks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &drawer{}
		here := start(store)
		here.Remind("", "10m")
		store.breaks(errors.New("no disk"))
		time.Sleep(10 * time.Minute)
		here.hears(t, "Your timer for 10 minutes is up.")
		if result := here.Remind("", "10m"); !result.Failed || !strings.Contains(result.Text, "reminders.toml") {
			t.Errorf("without a file it promised %+v", result)
		}
		here.Resume()
		time.Sleep(time.Hour)
		here.hears(t)
	})
}

func TestWhatCannotBeKeptIsTurnedDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &drawer{}
		here := start(store)
		for name, asked := range map[string][2]string{
			"no time":     {"leave", ""},
			"other words": {"leave", "in the evening"},
			"half a time": {"leave", "5:00 or later"},
			"past":        {"leave", "1999-12-31 09:00"},
			"backwards":   {"leave", "-5m"},
			"far away":    {"leave", "2002-01-01 09:00"},
			"too long":    {strings.Repeat("a", longestAbout+1), "5m"},
			"secret":      {"password=hunter2hunter2", "5m"},
		} {
			if result := here.Remind(asked[0], asked[1]); !result.Failed || !result.ForModel || len(store.kept()) > 0 {
				t.Errorf("%s: %+v, kept %+v", name, result, store.kept())
			}
		}
		for range mostReminders + 1 {
			here.Remind("", "5m")
		}
		if len(store.kept()) != mostReminders {
			t.Errorf("it kept %d", len(store.kept()))
		}
		here.background.Close()
	})
}

func TestAModelCanSetReminders(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		here := start(&drawer{})
		result, err := here.Use(t.Context(), toolstest.Call(t, "remind", map[string]any{"when": "5m", "about": "call Sam"}), "")
		if err != nil || result.Failed {
			t.Errorf("got %+v, %v", result, err)
		}
		here.background.Close()
	})
	toolstest.Check(t, New(&drawer{}, tools.NewBackground(nil), time.Now))
}

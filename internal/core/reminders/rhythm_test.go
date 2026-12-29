package reminders

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

// The clock of a test begins at midnight UTC on Saturday, 1 January 2000.

func TestARepeatingReminderIsToldOnEachOfItsDays(t *testing.T) {
	for name, test := range map[string]struct {
		about, when, promise, told string
		// quiet and between are the days before the first time and from there to the second.
		quiet, between int
	}{
		"every day":     {"stretch.", "9:00 every day", "I'll remind you every day at 9:00 AM.", "You asked me to remind you: stretch.", 0, 1},
		"every weekday": {"", "9:00 every weekday", "Your alarm is set for 9:00 AM every weekday.", "This is your alarm for 9:00 AM.", 2, 1},
		"certain days":  {"call Sam", "09:00 every Friday, Mondays and wednesday", "I'll remind you every Monday, Wednesday and Friday at 9:00 AM.", "You asked me to remind you: call Sam.", 2, 2},
		"once a week":   {"call Sam", "9:00 every sunday", "I'll remind you every Sunday at 9:00 AM.", "You asked me to remind you: call Sam.", 1, 7},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				here, day := start(&drawer{}), 24*time.Hour
				if result := here.Remind(test.about, test.when); result.Failed || result.Text != test.promise {
					t.Errorf("promised %+v", result)
				}
				time.Sleep(time.Duration(test.quiet)*day + 9*time.Hour - time.Second)
				here.hears(t)
				time.Sleep(time.Second)
				here.hears(t, test.told)
				time.Sleep(time.Duration(test.between)*day - time.Second)
				here.hears(t)
				time.Sleep(time.Second)
				here.hears(t, test.told)
				here.background.Close()
			})
		})
	}
}

func TestDaysWithoutJarvisAreToldOnceAndNotEach(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &drawer{}
		before := start(store)
		before.Remind("stretch", "9:00 every day")
		before.background.Close()
		time.Sleep(3*24*time.Hour + 10*time.Hour)
		after := start(store)
		after.Resume()
		after.hears(t, "You asked me to remind you: stretch. That was due at 9:00 AM, when I couldn't tell you.")
		time.Sleep(23 * time.Hour)
		after.hears(t, "You asked me to remind you: stretch.")
		after.background.Close()
	})
}

func TestARepeatingReminderThatCouldNotBeToldStaysDueForTheNextStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &drawer{}
		busy := start(store)
		busy.background.Watch(func([]tools.Running) {}, func(tools.News) {})
		busy.Remind("stretch", "9:00 every day")
		time.Sleep(9 * time.Hour)
		synctest.Wait()
		busy.background.Close()
		after := start(store)
		after.Resume()
		after.hears(t, "You asked me to remind you: stretch.")
		if kept := store.kept(); len(kept) != 1 || !kept[0].At.Equal(inUTC().Add(24*time.Hour)) {
			t.Errorf("kept %+v", kept)
		}
		after.background.Close()
	})
}

func TestCancellingARepeatingReminderEndsAllOfIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &drawer{}
		here := start(store)
		here.Remind("stretch", "9:00 every day")
		time.Sleep(9 * time.Hour)
		here.hears(t, "You asked me to remind you: stretch.")
		if seen := here.background.Glance(t.Context()); !strings.Contains(seen, "job2 (Reminder every day: stretch) is due at") {
			t.Errorf("the model sees %q", seen)
		}
		here.background.Stop("job2")
		synctest.Wait()
		if kept := store.kept(); len(kept) > 0 {
			t.Errorf("it is still kept: %+v", kept)
		}
		time.Sleep(48 * time.Hour)
		here.hears(t)
	})
}

func TestARepeatingReminderCancelledBeforeItIsToldDoesNotComeBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &drawer{}
		here := start(store)
		waiting := make(chan func(), 1)
		here.background.Watch(func([]tools.Running) {}, func(news tools.News) { waiting <- news.Told })
		here.Remind("stretch", "9:00 every day")
		time.Sleep(9 * time.Hour)
		synctest.Wait()
		here.background.Stop("job2")
		synctest.Wait()
		(<-waiting)()
		if kept := store.kept(); len(kept) > 0 {
			t.Errorf("it is kept again: %+v", kept)
		}
	})
}

func TestTheSameRepeatingReminderIsSetOnlyOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &drawer{}
		here := start(store)
		here.Remind("stretch", "9:00 every day")
		if result := here.Remind("stretch", "9:00 every day"); !result.Failed || !strings.Contains(result.Text, "already") {
			t.Errorf("got %+v", result)
		}
		if result := here.Remind("stretch", "15:00 every day"); result.Failed || len(store.kept()) != 2 {
			t.Errorf("another time: %+v", result)
		}
		here.background.Close()
	})
}

func TestARepeatingReminderGoesOnWhileItsFileIsBroken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &drawer{}
		here := start(store)
		here.Remind("stretch", "9:00 every day")
		store.breaks(errors.New("no disk"))
		time.Sleep(9 * time.Hour)
		here.hears(t, "You asked me to remind you: stretch.")
		time.Sleep(24 * time.Hour)
		here.hears(t, "You asked me to remind you: stretch.")
		here.background.Close()
	})
}

func TestARhythmThatIsNotClearIsTurnedDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &drawer{}
		here := start(store)
		for _, when := range []string{"every day", "every 10m", "9:00 every", "9:00 every and", "9:00 every month", "9:00 every other day", "9:00 or 21:00 every day", "25:00 every day"} {
			if result := here.Remind("stretch", when); !result.Failed || !result.ForModel || len(store.kept()) > 0 {
				t.Errorf("%s: %+v", when, result)
			}
		}
	})
}

func TestARepeatingReminderKeepsItsTimeWhenTheClocksChange(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("this computer has no time zones:", err)
	}
	every, err := ParseRhythm("2:30 every day")
	if err != nil {
		t.Fatal(err)
	}
	// On 28 March 2027 the clocks go from 2:00 to 3:00, so there is no 2:30.
	at := time.Date(2027, 3, 26, 12, 0, 0, 0, berlin)
	var seen []string
	for range 3 {
		at = every.after(at)
		seen = append(seen, at.Format("2 15:04"))
	}
	if seen[0] != "27 02:30" || !strings.HasPrefix(seen[1], "28 ") || seen[2] != "29 02:30" {
		t.Errorf("it is due at %q", seen)
	}
}

package reminders

import (
	"fmt"
	"strings"
	"time"
)

const (
	clock = "3:04 PM"
	// late is how much later than planned is worth a word.
	late = time.Minute
	// furthest is how far ahead a reminder can be.
	furthest = 366 * 24 * time.Hour
)

// planned reads when a reminder is due: "10m", "17:00", "5:00 or 17:00" for whichever comes first, "2027-01-31 17:00",
// or "17:00 every day".
func planned(about, when string, now time.Time) (reminder Reminder, why string) {
	if strings.Contains(when, "every") {
		every, err := ParseRhythm(when)
		if err != nil {
			return Reminder{}, err.Error() + `. To repeat it, "when" has to be like "17:00 every day", "7:30 every weekday" or "9:00 every monday, friday".`
		}
		return Reminder{About: about, At: every.after(now.Round(0)), Every: every}, ""
	}
	at, length := timeIn(when, now)
	switch {
	case at.IsZero():
		return Reminder{}, `"when" has to be like "10m", "1h30m", "17:00" or "2027-01-31 17:00".`
	case !at.After(now):
		return Reminder{}, "that time is over."
	case at.Sub(now) > furthest:
		return Reminder{}, "it can be at most a year ahead."
	default:
		// Without this, Go would measure how long the computer was awake instead of looking at the clock.
		return Reminder{About: about, At: at.Round(0), Length: length}, ""
	}
}

func timeIn(when string, now time.Time) (at time.Time, length time.Duration) {
	when = strings.TrimSpace(when)
	if length, err := time.ParseDuration(strings.ReplaceAll(when, " ", "")); err == nil {
		return now.Add(length), length
	}
	if at, err := time.ParseInLocation("2006-01-02 15:04", when, now.Location()); err == nil {
		return at, 0
	}
	for each := range strings.SplitSeq(when, " or ") {
		read, err := time.Parse("15:04", each)
		if err != nil {
			return time.Time{}, 0
		}
		if next := nextTime(read.Hour(), read.Minute(), now); at.IsZero() || next.Before(at) {
			at = next
		}
	}
	return at, 0
}

func nextTime(hour, minute int, now time.Time) time.Time {
	year, month, day := now.Date()
	at := time.Date(year, month, day, hour, minute, 0, 0, now.Location())
	if !at.After(now) {
		at = time.Date(year, month, day+1, hour, minute, 0, 0, now.Location())
	}
	return at
}

// around gives the latest time it was due, so that days without Jarvis are told once and not each, and the next one.
func (r Reminder) around(now time.Time) (latest, next Reminder) {
	latest, next = r, r
	for r.Every.Repeats() && !next.At.After(now) {
		latest = next
		next.At = r.Every.after(next.At.In(now.Location()))
	}
	return latest, next
}

func (r Reminder) title() string {
	switch {
	case r.About != "" && r.Every.Repeats():
		return "Reminder " + r.Every.spoken() + ": " + r.About
	case r.Every.Repeats():
		return "Alarm " + r.Every.spoken()
	case r.About != "":
		return "Reminder: " + r.About
	case r.Length > 0:
		return "Timer for " + spoken(r.Length)
	default:
		return "Alarm"
	}
}

// promise is what the user hears when it is set.
func (r Reminder) promise(now time.Time) string {
	switch {
	case r.About == "" && r.Every.Repeats():
		return "Your alarm is set for " + r.At.Format(clock) + " " + r.Every.spoken() + "."
	case r.Every.Repeats():
		return "I'll remind you " + r.Every.spoken() + " at " + r.At.Format(clock) + "."
	case r.About == "" && r.Length > 0:
		return "Your timer for " + spoken(r.Length) + " is running."
	case r.About == "":
		return "Your alarm is set for " + moment(r.At, now) + "."
	case r.Length > 0:
		return "I'll remind you in " + spoken(r.Length) + "."
	default:
		return "I'll remind you at " + moment(r.At, now) + "."
	}
}

// words are what the user hears when it is due.
func (r Reminder) words(now time.Time) string {
	said := "You asked me to remind you: " + r.About + "."
	switch {
	case r.About == "" && r.Length > 0:
		said = "Your timer for " + spoken(r.Length) + " is up."
	case r.About == "":
		said = "This is your alarm for " + r.At.In(now.Location()).Format(clock) + "."
	}
	if now.Sub(r.At) > late {
		said += " That was due at " + moment(r.At, now) + ", when I couldn't tell you."
	}
	return said
}

// moment leaves out the day when it is the same one.
func moment(at, now time.Time) string {
	at = at.In(now.Location())
	switch at.Format(time.DateOnly) {
	case now.Format(time.DateOnly):
		return at.Format(clock)
	case now.AddDate(0, 0, 1).Format(time.DateOnly):
		return at.Format(clock) + " tomorrow"
	case now.AddDate(0, 0, -1).Format(time.DateOnly):
		return at.Format(clock) + " yesterday"
	default:
		return at.Format(clock + " on Monday, 2 January")
	}
}

// spoken turns 1h30m into "1 hour 30 minutes".
func spoken(length time.Duration) string {
	seconds := int(max(length, time.Second).Round(time.Second).Seconds())
	var parts []string
	for _, unit := range []struct {
		name string
		size int
	}{{"hour", 3600}, {"minute", 60}, {"second", 1}} {
		count := seconds / unit.size
		seconds %= unit.size
		switch {
		case count == 1:
			parts = append(parts, "1 "+unit.name)
		case count > 1:
			parts = append(parts, fmt.Sprintf("%d %ss", count, unit.name))
		}
	}
	return strings.Join(parts, " ")
}

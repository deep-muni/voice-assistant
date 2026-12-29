package reminders

import (
	"fmt"
	"strings"
	"time"
)

const (
	everyDay     = "day"
	everyWeekday = "weekday"
)

// Rhythm is when something repeats: at the same time on each of its days. The zero one never does.
type Rhythm struct {
	days         [7]bool
	hour, minute int
}

// ParseRhythm reads "9:00 every day", "7:30 every weekday" or "17:00 every monday, friday".
func ParseRhythm(text string) (Rhythm, error) {
	clock, names, _ := strings.Cut(strings.ToLower(strings.TrimSpace(text)), " every ")
	at, err := time.Parse("15:04", clock)
	if err != nil {
		return Rhythm{}, fmt.Errorf("%q does not begin with a time such as 17:00", text)
	}
	read := Rhythm{hour: at.Hour(), minute: at.Minute()}
	for _, name := range strings.FieldsFunc(names, func(r rune) bool { return r == ' ' || r == ',' }) {
		if name != "and" && !read.add(strings.TrimSuffix(name, "s")) {
			return Rhythm{}, fmt.Errorf("%q has %q, which is no day of the week", text, name)
		}
	}
	if !read.Repeats() {
		return Rhythm{}, fmt.Errorf("%q names no day", text)
	}
	return read, nil
}

func (r *Rhythm) add(name string) (isKnown bool) {
	for day := range r.days {
		weekday := time.Weekday(day)
		isWorkday := weekday != time.Saturday && weekday != time.Sunday
		if name == everyDay || name == everyWeekday && isWorkday || name == strings.ToLower(weekday.String()) {
			r.days[day], isKnown = true, true
		}
	}
	return isKnown
}

func (r Rhythm) Repeats() bool { return r.days != [7]bool{} }

// String is what ParseRhythm reads.
func (r Rhythm) String() string {
	return fmt.Sprintf("%d:%02d every %s", r.hour, r.minute, strings.ToLower(strings.Join(r.names(), ", ")))
}

// spoken is "every Monday, Wednesday and Friday".
func (r Rhythm) spoken() string {
	names := r.names()
	last := len(names) - 1
	if last == 0 {
		return "every " + names[0]
	}
	return "every " + strings.Join(names[:last], ", ") + " and " + names[last]
}

func (r Rhythm) names() []string {
	switch r.days {
	case [7]bool{true, true, true, true, true, true, true}:
		return []string{everyDay}
	case [7]bool{time.Monday: true, time.Tuesday: true, time.Wednesday: true, time.Thursday: true, time.Friday: true}:
		return []string{everyWeekday}
	}
	var names []string
	for day, isOne := range r.days {
		if isOne {
			names = append(names, time.Weekday(day).String())
		}
	}
	return names
}

// after is the first time later than another one. It looks at the calendar, because not every day has 24 hours.
func (r Rhythm) after(other time.Time) time.Time {
	year, month, day := other.Date()
	for ahead := 0; ; ahead++ {
		at := time.Date(year, month, day+ahead, r.hour, r.minute, 0, 0, other.Location())
		if r.days[(int(other.Weekday())+ahead)%len(r.days)] && at.After(other) {
			return at
		}
	}
}

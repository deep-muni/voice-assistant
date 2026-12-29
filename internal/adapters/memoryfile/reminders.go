package memoryfile

import (
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/deep-muni/voice-assistant/internal/core/reminders"
)

const aboveReminders = `# Timers and reminders that are not due yet. Jarvis writes this file anew with each change.
# One that you delete here is not told, and one that you add is known from the next start of Jarvis.
# "at" is when it is told next. One with "repeats" goes on after that, such as "9:00 every day" or "9:00 every monday, friday".

`

// Reminders is the file with what is not due yet.
type Reminders struct{ path string }

func NewReminders(path string) Reminders { return Reminders{path} }

type writtenReminders struct {
	Reminders []reminder `toml:"reminders"`
}

type reminder struct {
	About  string    `toml:"about"`
	At     time.Time `toml:"at"`
	Length string    `toml:"length,omitempty"`
	// Repeats is empty for one that is told once.
	Repeats string `toml:"repeats,omitempty"`
}

func (r Reminders) Read() ([]reminders.Reminder, error) {
	var found writtenReminders
	known, err := toml.DecodeFile(r.path, &found)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", r.path, err)
	}
	if unknown := known.Undecoded(); len(unknown) > 0 {
		return nil, fmt.Errorf("%s has something Jarvis does not know: %s", r.path, unknown[0])
	}
	var all []reminders.Reminder
	for _, each := range found.Reminders {
		var length time.Duration
		if each.Length != "" {
			if length, err = time.ParseDuration(each.Length); err != nil {
				return nil, fmt.Errorf("read %s: %w", r.path, err)
			}
		}
		var every reminders.Rhythm
		if each.Repeats != "" {
			if every, err = reminders.ParseRhythm(each.Repeats); err != nil {
				return nil, fmt.Errorf("read %s: %w", r.path, err)
			}
		}
		all = append(all, reminders.Reminder{About: each.About, At: each.At, Length: length, Every: every})
	}
	return all, nil
}

func (r Reminders) Write(all []reminders.Reminder) error {
	var kept writtenReminders
	for _, each := range all {
		length, repeats := "", ""
		if each.Length > 0 {
			length = each.Length.String()
		}
		if each.Every.Repeats() {
			repeats = each.Every.String()
		}
		kept.Reminders = append(kept.Reminders, reminder{About: each.About, At: each.At, Length: length, Repeats: repeats})
	}
	return replace(r.path, aboveReminders, kept)
}

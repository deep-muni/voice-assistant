// Package reminders tells the user something at a time they chose. What is not due yet outlives a restart.
package reminders

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
)

const (
	mostReminders = 50
	longestAbout  = 200
	// glances is how often the clock is looked at, because waiting stands still while the computer sleeps.
	glances = 5 * time.Second

	remindTool = "remind"
)

// Reminder is due once, or again and again.
type Reminder struct {
	// About is what the user wants to be told, or empty for a timer or an alarm.
	About string
	At    time.Time
	// Length is how long it was set for, or 0 when the user named a time of day.
	Length time.Duration
	// Every is when it is due again, if it repeats. At is then the next time.
	Every Rhythm
}

// isSame takes one that repeats for the same whenever it is due next.
func (r Reminder) isSame(other Reminder) bool {
	return r.About == other.About && r.Every == other.Every && (r.Every.Repeats() || r.At.Equal(other.At))
}

// Store keeps what is not due yet.
type Store interface {
	Read() ([]Reminder, error)
	Write(all []Reminder) error
}

// Reminders is a box with which a model sets them. Each is a job in the background, where it can be seen and stopped.
type Reminders struct {
	mu         sync.Mutex
	store      Store
	background *tools.Background
	now        func() time.Time
}

func New(store Store, background *tools.Background, now func() time.Time) *Reminders {
	return &Reminders{store: store, background: background, now: now}
}

func (r *Reminders) Offers() []models.Tool {
	return []models.Tool{{Name: remindTool, Demanding: true,
		Description: "Set a timer, an alarm or a reminder. You tell the user by yourself when it is due, as long as you are running, and otherwise at the next start. It is due once, or again and again on days of the week; it can't repeat by the hour, the month or the date. It is then one of your jobs in the background: stop that job to cancel it, and to change it, stop it and set a new one.",
		Parameters: tools.Object(map[string]any{
			"when":  map[string]any{"type": "string", "description": `How long from now, such as "10m" or "1h30m", or when, such as "17:00" for the next time it is that late, or "2027-01-31 17:00". To repeat it: "17:00 every day", "7:30 every weekday" or "9:00 every monday, friday"`},
			"about": map[string]any{"type": "string", "description": "What to remind the user of, in a few words said to them, such as: call your mother. Leave it out for a timer or an alarm."},
		}, "when")}}
}

func (r *Reminders) Use(_ context.Context, call models.Call, _ string) (tools.Result, error) {
	var asked struct {
		When  string `json:"when"`
		About string `json:"about"`
	}
	if err := json.Unmarshal(call.Arguments, &asked); err != nil {
		return refused(`"when" has to be a text.`), nil
	}
	return r.Remind(asked.About, asked.When), nil
}

func refused(why string) tools.Result {
	return tools.Result{Text: "No reminder was set: " + why, ForModel: true, Failed: true}
}

// Remind sets a reminder. It is a timer or an alarm when it is about nothing.
func (r *Reminders) Remind(about, when string) tools.Result {
	about = strings.TrimRight(strings.Join(strings.Fields(about), " "), ".?!")
	switch {
	case len([]rune(about)) > longestAbout:
		return refused(fmt.Sprintf("it has at most %d characters. Say it shorter.", longestAbout))
	case tools.HoldsSecret(about):
		return refused("passwords, keys and card numbers are never kept. Tell the user so.")
	}
	now := r.now()
	added, why := planned(about, when, now)
	if why != "" {
		return refused(why)
	}
	if why := r.write(added); why != "" {
		return refused(why)
	}
	r.keep(added)
	return tools.Result{Text: added.promise(now)}
}

func (r *Reminders) write(added Reminder) (why string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	all, err := r.store.Read()
	if err == nil && len(all) >= mostReminders {
		return fmt.Sprintf("there are already %d, which is the most. Ask the user which to cancel.", mostReminders)
	}
	if err == nil && added.Every.Repeats() && slices.ContainsFunc(all, added.isSame) {
		return "the same one is set already. Tell the user so."
	}
	if err == nil {
		err = r.store.Write(append(all, added))
	}
	if err != nil {
		slog.Error("can't keep a reminder", "error", err)
		return "the file with your reminders can't be read or written. Tell the user that reminders.toml needs a look."
	}
	return ""
}

// isKept is false once the user deleted it from the file. When that can't be known, telling it for nothing is better than
// not at all.
func (r *Reminders) isKept(due Reminder) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	all, err := r.store.Read()
	if err != nil {
		slog.Error("can't read the reminders", "error", err)
		return true
	}
	return slices.ContainsFunc(all, due.isSame)
}

func (r *Reminders) remove(old Reminder) {
	r.rewrite(func(all []Reminder) []Reminder { return slices.DeleteFunc(all, old.isSame) })
}

// moveOn leaves out what is not kept any more, because the user cancelled it meanwhile.
func (r *Reminders) moveOn(next Reminder) {
	r.rewrite(func(all []Reminder) []Reminder {
		for i, each := range all {
			if each.isSame(next) {
				all[i] = next
			}
		}
		return all
	})
}

func (r *Reminders) rewrite(change func(all []Reminder) []Reminder) {
	r.mu.Lock()
	defer r.mu.Unlock()
	all, err := r.store.Read()
	if err == nil {
		err = r.store.Write(change(all))
	}
	if err != nil {
		slog.Error("can't change the kept reminders", "error", err)
	}
}

// Resume waits again for what was set before Jarvis started. What was due meanwhile is told at once.
func (r *Reminders) Resume() {
	r.mu.Lock()
	all, err := r.store.Read()
	r.mu.Unlock()
	if err != nil {
		slog.Error("goes on without the reminders set before", "error", err)
		return
	}
	for _, each := range all[:min(mostReminders, len(all))] {
		r.keep(each)
	}
}

func (r *Reminders) keep(reminder Reminder) {
	ctx, cancel := context.WithCancel(context.Background())
	outcomes := make(chan tools.Outcome, 1)
	remove := func() { r.remove(reminder) }
	r.background.KeepUntil(reminder.At, reminder.title(), waiting{leave: cancel, remove: remove}, outcomes)
	go func() {
		defer cancel()
		defer close(outcomes)
		if !r.wait(ctx, reminder.At) || !r.isKept(reminder) {
			return
		}
		// The file changes only once it is told, in case Jarvis ends before that.
		now, told := r.now(), remove
		latest, next := reminder.around(now)
		if next.Every.Repeats() {
			told = func() { r.moveOn(next) }
			r.keep(next)
		}
		outcomes <- tools.Outcome{Said: latest.words(now), InWords: true, Told: told}
	}()
}

// wait reports whether the time came before it was given up.
func (r *Reminders) wait(ctx context.Context, due time.Time) bool {
	for {
		left := due.Sub(r.now())
		if left <= 0 {
			return ctx.Err() == nil
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(min(left, glances)):
		}
	}
}

// waiting is a reminder as a job in the background.
type waiting struct {
	leave  func()
	remove func()
}

func (waiting) SoFar() string      { return "It is not due yet." }
func (waiting) Watching() []string { return nil }
func (w waiting) Leave()           { w.leave() }

func (w waiting) Stop() {
	w.leave()
	w.remove()
}

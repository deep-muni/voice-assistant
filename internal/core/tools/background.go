package tools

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
)

const (
	// mostEnded is how many jobs that ended can still be asked about.
	mostEnded = 5

	checkJob = "check_background"
	stopJob  = "stop_background"
	showJob  = "show_background"
)

// Job is something that goes on in the background.
type Job interface {
	SoFar() string
	Stop()
	// Watching is the command line that shows it in a terminal, or nothing when there is nothing to show any more.
	Watching() []string
	// Leave is called when Jarvis ends.
	Leave()
}

// Outcome is something worth telling about a job.
type Outcome struct {
	Said string
	// NeedsUser means that the job waits for the user and is not over.
	NeedsUser bool
	// InWords means that it is said in words for the user already, so no model has to find them.
	InWords bool
	// Told is called once the user is told, unless it is nil.
	Told func()
	// GoesOn means that the job said what was waited for and is not over.
	GoesOn bool
}

// Running is a job that goes on.
type Running struct {
	ID    string
	Title string
	Since time.Time
	// Due is when it tells the user something, or zero for other jobs.
	Due time.Time
	// Waits means that it can't go on without the user.
	Waits bool
}

// News is an outcome that the user did not see coming.
type News struct {
	Title string
	Outcome
}

// Background holds all jobs, whatever kind they are, so that each can be listed, shown, checked and stopped in the same way.
type Background struct {
	changed func([]Running)
	tell    func(News)
	show    func(commandLine []string) error

	mu     sync.Mutex
	kept   []*kept
	lastID int
	// early is the news from before anybody listened.
	early []News
}

type kept struct {
	Running
	job Job
	// endedAt is zero while it goes on.
	endedAt   time.Time
	outcome   Outcome
	isStopped bool
}

// NewBackground takes how to show a command line in a terminal.
func NewBackground(show func(commandLine []string) error) *Background {
	return &Background{changed: func([]Running) {}, show: show}
}

// Watch tells changed which jobs go on, after every change, and tell about each outcome the user did not cause.
func (b *Background) Watch(changed func([]Running), tell func(News)) {
	b.mu.Lock()
	early := b.early
	b.changed, b.tell, b.early = changed, tell, nil
	if len(b.kept) > 0 {
		b.update()
	}
	b.mu.Unlock()
	for _, news := range early {
		tell(news)
	}
}

func (b *Background) announce(news News) {
	b.mu.Lock()
	tell := b.tell
	if tell == nil {
		b.early = append(b.early, news)
	}
	b.mu.Unlock()
	if tell != nil {
		tell(news)
	}
}

func (b *Background) Offers() []models.Tool {
	job := map[string]any{"type": "string", "description": "Such as job1"}
	id := Object(map[string]any{"id": job}, "id")
	return []models.Tool{
		{Name: checkJob, Demanding: true, Parameters: id, Description: "See how a job in the background is doing, or how it ended. Always use it when the user asks about one."},
		{Name: stopJob, Demanding: true, Parameters: id, Description: "Stop a job in the background. To stop several, call it for each."},
		{Name: showJob, Demanding: true, Parameters: id, Description: "Open a job in the background in a terminal, so the user sees what it does. This is how to open a session that you started."},
		{Name: TellWhen, Demanding: true, Description: "Have the user told as soon as a job in the background gets somewhere while it goes on, such as a server that is up. The end of a job is told anyway.",
			Parameters: Object(map[string]any{"id": job, "words": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "What it writes then, in several likely wordings, such as \"listening on\", \"successfully started\" and \"ready in\""}}, "id", "words")},
	}
}

func (b *Background) Use(_ context.Context, call models.Call, _ string) (Result, error) {
	var asked struct {
		ID    string   `json:"id"`
		Words []string `json:"words"`
	}
	// An ID that can't be read is not found either.
	_ = json.Unmarshal(call.Arguments, &asked)
	found, isOver := b.find(asked.ID)
	switch {
	case found == nil:
		return Result{Text: "There is no such job. " + b.Glance(context.Background()), ForModel: true, Failed: true}, nil
	case call.Tool == showJob && len(found.job.Watching()) > 0:
		if err := b.show(found.job.Watching()); err != nil {
			return Result{}, fmt.Errorf("show a job: %w", err)
		}
		return Result{Text: "It is open in a terminal.", ForModel: true}, nil
	case isOver:
		return Result{Text: b.describe(found) + "\n" + found.outcome.Said, ForModel: true}, nil
	case call.Tool == TellWhen:
		return b.await(found, asked.Words), nil
	case call.Tool == stopJob:
		b.Stop(asked.ID)
		return Result{Text: "It is stopped.", ForModel: true}, nil
	default:
		return Result{Text: b.describe(found) + " So far it said:\n" + found.job.SoFar(), ForModel: true, Passing: true}, nil
	}
}

// Glance tells the model what goes on in the background.
func (b *Background) Glance(context.Context) string {
	b.mu.Lock()
	all := slices.Clone(b.kept)
	b.mu.Unlock()
	if len(all) == 0 {
		return "Nothing goes on in the background."
	}
	seen := make([]string, len(all))
	for i, each := range all {
		seen[i] = b.describe(each)
	}
	return "Your jobs in the background, which are not windows. You tell the user by yourself when one ends or needs them, and with " + TellWhen + " when one gets as far as they asked for, so they never have to ask: " + strings.Join(seen, " ")
}

func (b *Background) describe(each *kept) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	state := "goes on since " + each.Since.Format(time.Kitchen)
	switch {
	case each.isStopped:
		state = "was stopped"
	case !each.endedAt.IsZero():
		state = "ended at " + each.endedAt.Format(time.Kitchen)
	case !each.Due.IsZero():
		state = "is due at " + each.Due.Local().Format("3:04 PM on Monday, 2 January") + ", which is in " + max(0, time.Until(each.Due)).Round(time.Second).String()
	case each.Waits:
		state = "waits for the user, who has to open it"
	}
	return fmt.Sprintf("%s (%s) %s.", each.ID, each.Title, state)
}

func (b *Background) find(id string) (found *kept, isOver bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	i := slices.IndexFunc(b.kept, func(each *kept) bool { return each.ID == id })
	if i < 0 {
		return nil, false
	}
	return b.kept[i], !b.kept[i].endedAt.IsZero()
}

// Keep follows a job until outcomes closes. Its title is what the job does.
func (b *Background) Keep(title string, job Job, outcomes <-chan Outcome) (id string) {
	return b.KeepSince(time.Now(), title, job, outcomes)
}

func (b *Background) KeepSince(since time.Time, title string, job Job, outcomes <-chan Outcome) (id string) {
	return b.keep(Running{Title: title, Since: since}, job, outcomes)
}

// KeepUntil is for a job that waits for a time.
func (b *Background) KeepUntil(due time.Time, title string, job Job, outcomes <-chan Outcome) (id string) {
	return b.keep(Running{Title: title, Since: time.Now(), Due: due}, job, outcomes)
}

func (b *Background) keep(running Running, job Job, outcomes <-chan Outcome) (id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lastID++
	running.ID = fmt.Sprintf("job%d", b.lastID)
	added := &kept{Running: running, job: job}
	b.kept = append(b.kept, added)
	b.update()
	go b.follow(added, outcomes)
	return added.ID
}

func (b *Background) follow(added *kept, outcomes <-chan Outcome) {
	for outcome := range outcomes {
		b.mu.Lock()
		added.outcome, added.Waits = outcome, outcome.NeedsUser
		b.update()
		isNews := !added.isStopped
		b.mu.Unlock()
		if isNews {
			b.announce(News{Title: added.Title, Outcome: outcome})
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	added.endedAt = time.Now()
	b.forgetOldest()
	b.update()
}

func (b *Background) forgetOldest() {
	ended := 0
	for _, each := range slices.Backward(b.kept) {
		if each.endedAt.IsZero() {
			continue
		}
		if ended++; ended > mostEnded {
			b.kept = slices.DeleteFunc(b.kept, func(other *kept) bool { return other == each })
			return
		}
	}
}

func (b *Background) update() {
	still := []Running{}
	for _, each := range b.kept {
		if each.endedAt.IsZero() && !each.isStopped {
			still = append(still, each.Running)
		}
	}
	b.changed(still)
}

// Stop ends a job. It leaves the list at once, however long the job takes to end.
func (b *Background) Stop(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, each := range b.kept {
		if each.ID == id && each.endedAt.IsZero() && !each.isStopped {
			each.isStopped = true
			go each.job.Stop()
			b.update()
		}
	}
}

// Show opens a job in a terminal.
func (b *Background) Show(id string) {
	if found, _ := b.find(id); found != nil && len(found.job.Watching()) > 0 {
		if err := b.show(found.job.Watching()); err != nil {
			slog.Error("could not show a job", "error", err)
		}
	}
}

// Close is for when Jarvis ends.
func (b *Background) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, each := range b.kept {
		if each.endedAt.IsZero() {
			each.job.Leave()
		}
	}
}

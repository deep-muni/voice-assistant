// Package work keeps the list of what Jarvis is doing and still has to do, and does one thing at a time.
package work

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"
)

type Status string

const (
	Next  Status = "next"
	Doing Status = "doing"
	// NeedsYou waits for a yes or a no.
	NeedsYou Status = "needs-you"

	clock = "3:04 PM"
)

// ErrStopped means the user stopped or removed the work.
var ErrStopped = errors.New("stopped by the user")

type Item struct {
	ID     string
	Status Status
	Title  string
	Detail string
	Ask    *Ask
}

// Ask is a question to the user. Exactly is what will happen after a yes, and Yes is the text of that button.
type Ask struct {
	Question string
	Exactly  string
	Yes      string
}

// Since describes when work began.
func Since(start time.Time) string { return "Since " + start.Format(clock) }

// Due describes when something will be told, with the day if that is not today.
func Due(at, now time.Time) string {
	at = at.In(now.Location())
	if at.Format(time.DateOnly) == now.Format(time.DateOnly) {
		return "At " + at.Format(clock)
	}
	return "At " + at.Format(clock+", Mon 2 Jan")
}

type Queue struct {
	changed func([]Item)

	mu     sync.Mutex
	jobs   []*job // The first is being done; the others wait in order.
	lastID int
}

type job struct {
	id, title string
	turn      chan struct{}
	startedAt time.Time
	ctx       context.Context
	stop      context.CancelFunc
}

// NewQueue tells changed about every new state of the list. It must not call the queue back.
func NewQueue(changed func([]Item)) *Queue { return &Queue{changed: changed} }

// Do waits until everything asked for earlier is finished, and then runs the task. Finished work leaves the list at once.
func (q *Queue) Do(ctx context.Context, title string, task func(context.Context)) error {
	added := q.add(ctx, title)
	defer added.stop()
	select {
	case <-added.turn:
	case <-added.ctx.Done():
	}
	if added.ctx.Err() == nil {
		task(added.ctx)
	}
	return q.finish(added)
}

// StopCurrent ends what is being done now. What waits is done next.
func (q *Queue) StopCurrent() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.jobs) > 0 {
		q.jobs[0].stop()
	}
}

func (q *Queue) add(ctx context.Context, title string) *job {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.lastID++
	added := &job{id: strconv.Itoa(q.lastID), title: title, turn: make(chan struct{})}
	added.ctx, added.stop = context.WithCancel(ctx)
	q.jobs = append(q.jobs, added)
	q.moveOn()
	return added
}

func (q *Queue) finish(ended *job) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.jobs = slices.DeleteFunc(q.jobs, func(each *job) bool { return each == ended })
	q.moveOn()
	if ended.ctx.Err() != nil {
		return ErrStopped
	}
	return nil
}

func (q *Queue) moveOn() {
	if len(q.jobs) > 0 && q.jobs[0].startedAt.IsZero() {
		q.jobs[0].startedAt = time.Now()
		close(q.jobs[0].turn)
	}
	q.changed(q.items())
}

func (q *Queue) items() []Item {
	items := make([]Item, 0, len(q.jobs))
	for _, each := range q.jobs {
		item := Item{ID: each.id, Status: Next, Title: each.title, Detail: "Waiting for its turn"}
		if !each.startedAt.IsZero() {
			item.Status, item.Detail = Doing, Since(each.startedAt)
		}
		items = append(items, item)
	}
	return items
}

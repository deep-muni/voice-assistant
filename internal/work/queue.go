// Package work keeps the list of what Jarvis has to do, and does one thing at a time.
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
	Done  Status = "done"

	mostFinished = 5
	clock        = "3:04 PM"
)

// ErrStopped means the user stopped or removed the work.
var ErrStopped = errors.New("stopped by the user")

type Item struct {
	ID     string `json:"id"`
	Status Status `json:"status"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type Queue struct {
	changed func([]Item)

	mu       sync.Mutex
	jobs     []*job // The first is being done; the others wait in order.
	finished []Item
	lastID   int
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

// Do waits until everything asked for earlier is finished, and then runs the task, which reports whether it worked.
func (q *Queue) Do(ctx context.Context, title string, task func(context.Context) (worked bool)) error {
	added := q.add(ctx, title)
	defer added.stop()
	select {
	case <-added.turn:
	case <-added.ctx.Done():
	}
	worked := added.ctx.Err() == nil && task(added.ctx)
	return q.finish(added, worked)
}

// Stop ends the work with this ID, or takes it off the list when it has not begun.
func (q *Queue) Stop(id string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, each := range q.jobs {
		if each.id == id {
			each.stop()
		}
	}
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

func (q *Queue) finish(ended *job, worked bool) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.jobs = slices.DeleteFunc(q.jobs, func(each *job) bool { return each == ended })
	stopped := ended.ctx.Err() != nil
	if !stopped {
		q.finished = append([]Item{{ID: ended.id, Status: Done, Title: ended.title, Detail: outcome(worked)}}, q.finished...)
		q.finished = q.finished[:min(len(q.finished), mostFinished)]
	}
	q.moveOn()
	if stopped {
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
	items := make([]Item, 0, len(q.jobs)+len(q.finished))
	for _, each := range q.jobs {
		item := Item{ID: each.id, Status: Next, Title: each.title, Detail: "Waiting for its turn"}
		if !each.startedAt.IsZero() {
			item.Status, item.Detail = Doing, "Since "+each.startedAt.Format(clock)
		}
		items = append(items, item)
	}
	return append(items, q.finished...)
}

func outcome(worked bool) string {
	at := time.Now().Format(clock)
	if worked {
		return "Finished at " + at
	}
	return "Didn't work, at " + at
}

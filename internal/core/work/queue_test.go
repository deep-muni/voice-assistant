package work

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// board remembers the latest list, as the screen would show it.
type board struct{ items []Item }

func (b *board) show(items []Item) { b.items = items }

func (b *board) expect(t *testing.T, want ...string) {
	t.Helper()
	synctest.Wait()
	var got []string
	for _, item := range b.items {
		got = append(got, string(item.Status)+" "+item.Title)
	}
	if !slices.Equal(got, want) {
		t.Errorf("the list shows %q, want %q", got, want)
	}
}

func TestTheDayIsNamedWhenItIsNotToday(t *testing.T) {
	now := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	for at, want := range map[time.Time]string{now.Add(time.Hour): "At 10:00", now.Add(24 * time.Hour): "Wed 30 Dec"} {
		if said := Due(at, now); !strings.Contains(said, want) {
			t.Errorf("got %q, want %q", said, want)
		}
	}
}

// errand is work that lasts until it is told to finish, or is stopped.
type errand struct {
	finish chan struct{}
	result chan error
}

func ask(t *testing.T, queue *Queue, title string) errand {
	asked := errand{finish: make(chan struct{}), result: make(chan error, 1)}
	go func() {
		asked.result <- queue.Do(t.Context(), title, func(ctx context.Context) {
			select {
			case <-asked.finish:
			case <-ctx.Done():
			}
		})
	}()
	synctest.Wait()
	return asked
}

func TestWorkIsDoneInOrderAndLeavesTheListWhenFinished(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var list board
		queue := NewQueue(list.show)
		first, second := ask(t, queue, "open notepad"), ask(t, queue, "mute")
		list.expect(t, "doing open notepad", "next mute")
		close(first.finish)
		list.expect(t, "doing mute")
		close(second.finish)
		list.expect(t)
		if err := errors.Join(<-first.result, <-second.result); err != nil {
			t.Error(err)
		}
	})
}

func TestStoppingTheCurrentWorkStartsTheNext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var list board
		queue := NewQueue(list.show)
		first, second := ask(t, queue, "open notepad"), ask(t, queue, "mute")
		queue.StopCurrent()
		list.expect(t, "doing mute")
		if err := <-first.result; !errors.Is(err, ErrStopped) {
			t.Errorf("got %v", err)
		}
		close(second.finish)
	})
}

func TestStoppingNothingIsHarmless(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var list board
		queue := NewQueue(list.show)
		queue.StopCurrent()
		list.expect(t)
	})
}

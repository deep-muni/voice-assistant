package work

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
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

// errand is work that lasts until it is told how it went, or is stopped.
type errand struct {
	worked chan bool
	result chan error
}

func ask(t *testing.T, queue *Queue, title string) errand {
	asked := errand{worked: make(chan bool), result: make(chan error, 1)}
	go func() {
		asked.result <- queue.Do(t.Context(), title, func(ctx context.Context) bool {
			select {
			case worked := <-asked.worked:
				return worked
			case <-ctx.Done():
				return false
			}
		})
	}()
	synctest.Wait()
	return asked
}

func TestWorkIsDoneOneAtATimeInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var list board
		queue := NewQueue(list.show)
		first, second := ask(t, queue, "open notepad"), ask(t, queue, "mute")
		list.expect(t, "doing open notepad", "next mute")
		first.worked <- true
		list.expect(t, "doing mute", "done open notepad")
		second.worked <- false
		list.expect(t, "done mute", "done open notepad")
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
		second.worked <- true
	})
}

func TestWaitingWorkCanBeTakenOffTheList(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var list board
		queue := NewQueue(list.show)
		first, second := ask(t, queue, "open notepad"), ask(t, queue, "mute")
		queue.Stop(list.items[1].ID)
		list.expect(t, "doing open notepad")
		if err := <-second.result; !errors.Is(err, ErrStopped) {
			t.Errorf("got %v", err)
		}
		first.worked <- true
	})
}

func TestStoppingNothingIsHarmless(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var list board
		queue := NewQueue(list.show)
		queue.StopCurrent()
		queue.Stop("7")
		list.expect(t)
	})
}

func TestOnlyTheLatestFinishedWorkStaysOnTheList(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var list board
		queue := NewQueue(list.show)
		for i := range mostFinished + 2 {
			if err := queue.Do(t.Context(), fmt.Sprint("job ", i), func(context.Context) bool { return true }); err != nil {
				t.Fatal(err)
			}
		}
		if len(list.items) != mostFinished || list.items[0].Title != "job 6" {
			t.Errorf("got %v", list.items)
		}
	})
}

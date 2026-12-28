package desktop

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

const callCheck = 2 * time.Second

// CallWatch knows whether the user is in a call, which is when an app other than those in notCalls uses the microphone.
type CallWatch struct{ inCall atomic.Bool }

// WatchCalls checks until ctx ends. As long as it is unsure, it says there is a call, so Jarvis never listens in on one.
func WatchCalls(ctx context.Context, users func(context.Context) ([]string, error), notCalls []string) *CallWatch {
	watch := &CallWatch{}
	watch.inCall.Store(true)
	go func() {
		for ctx.Err() == nil {
			using, err := users(ctx)
			if err != nil && ctx.Err() == nil {
				slog.Warn("cannot tell whether there is a call", "error", err)
			}
			watch.inCall.Store(err != nil || slices.ContainsFunc(using, func(app string) bool { return !isIn(notCalls, app) }))
			select {
			case <-ctx.Done():
			case <-time.After(callCheck):
			}
		}
	}()
	return watch
}

func (w *CallWatch) InCall() bool { return w.inCall.Load() }

func isIn(names []string, app string) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		return strings.Contains(strings.ToLower(app), strings.ToLower(name))
	})
}

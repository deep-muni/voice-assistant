package desktop

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type recording struct {
	apps []string
	err  error
}

func TestJarvisKnowsWhenThereIsACall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var now atomic.Pointer[recording]
		now.Store(&recording{})
		answered := make(chan struct{})
		users := func(context.Context) ([]string, error) { <-answered; return now.Load().apps, now.Load().err }
		watch := WatchCalls(ctx, users, []string{"msrdc.exe", "ScreenRec"})

		expect := func(when string, inCall bool) {
			t.Helper()
			synctest.Wait()
			if watch.InCall() != inCall {
				t.Errorf("%s: in a call is %t, want %t", when, watch.InCall(), inCall)
			}
			time.Sleep(callCheck)
		}
		expect("before the first check", true)
		close(answered)
		expect("nobody is recording", false)
		now.Store(&recording{apps: []string{"msrdc.exe", "Company.ScreenRecorder_8wek"}})
		time.Sleep(callCheck)
		expect("only apps that are no call", false)
		now.Store(&recording{apps: []string{"msrdc.exe", "ms-teams.exe"}})
		time.Sleep(callCheck)
		expect("Teams is recording", true)
		now.Store(&recording{err: errors.New("no answer")})
		time.Sleep(callCheck)
		expect("it cannot be checked", true)
	})
}

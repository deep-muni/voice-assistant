package window

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/screen"
)

func windowThat(t *testing.T, wait time.Duration, script string) (*Window, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "window")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	return openWindow(wait, path)
}

func TestTheWindowShowsAStateAndPassesOnAPress(t *testing.T) {
	window, err := windowThat(t, time.Minute, `echo '{"did":"ready"}'; read state; case "$state" in *working*) echo '{"did":"ask","text":"mute"}';; esac; read x`)
	if err != nil {
		t.Fatal(err)
	}
	defer window.Close()
	window.Show(screen.State{Mode: screen.Working})
	if press := <-window.Presses(); press.Did != "ask" || press.Text != "mute" {
		t.Errorf("got %+v", press)
	}
}

func TestTheOrbMovesWithTheSound(t *testing.T) {
	window, err := windowThat(t, time.Minute, `echo '{"did":"ready"}'; read heard; [ "$heard" = '{"level":0.5}' ] && echo '{"did":"moved"}'; read x`)
	if err != nil {
		t.Fatal(err)
	}
	defer window.Close()
	window.Hear(0.5)
	if press := <-window.Presses(); press.Did != "moved" {
		t.Errorf("got %+v", press)
	}
}

func TestClosingTheWindowEndsThePresses(t *testing.T) {
	window, err := windowThat(t, time.Minute, `echo '{"did":"ready"}'`)
	if err != nil {
		t.Fatal(err)
	}
	if press, open := <-window.Presses(); open {
		t.Errorf("got %+v", press)
	}
	window.Show(screen.State{})
	window.Close()
}

func TestNonsenseFromTheWindowIsIgnored(t *testing.T) {
	tooLong := strings.Repeat("a", longestRequest+1)
	window, err := windowThat(t, time.Minute, `echo '{"did":"ready"}'; echo nonsense; echo '{"did":"ask","text":"`+tooLong+`"}'; echo '{"did":"stop"}'`)
	if err != nil {
		t.Fatal(err)
	}
	if press := <-window.Presses(); press.Did != "stop" {
		t.Errorf("got %+v", press)
	}
}

func TestAWindowThatCannotOpenSaysWhy(t *testing.T) {
	for name, script := range map[string]string{
		"WebView2 is missing": `echo '{"did":"failed","text":"WebView2 is missing"}'; read x`,
		"closed before":       `exit 1`,
		"in time":             `exec sleep 5`,
	} {
		if _, err := windowThat(t, 200*time.Millisecond, script); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if _, err := OpenWindow("/nowhere/window"); err == nil {
		t.Error("a missing window went unnoticed")
	}
}

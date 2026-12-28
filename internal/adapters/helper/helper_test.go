package helper

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/desktop"
)

func helperThat(t *testing.T, script string) *Helper {
	t.Helper()
	path := filepath.Join(t.TempDir(), "helper")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	helper := NewHelper(path)
	t.Cleanup(helper.Stop)
	return helper
}

func TestTheHelperAnswersOneRequestAfterAnother(t *testing.T) {
	helper := helperThat(t, `read x; echo '{"id":1,"volume":30}'; read x; echo '{"id":2,"apps":[{"id":"n","name":"Notepad"}]}'; read x`)
	if volume, err := helper.ChangeVolume(context.Background(), "up"); err != nil || volume != 30 {
		t.Errorf("volume %d, %v", volume, err)
	}
	if apps, err := helper.Apps(context.Background(), false); err != nil || len(apps) != 1 || apps[0].Name != "Notepad" {
		t.Errorf("apps %v, %v", apps, err)
	}
}

func TestWhatTheHelperRefusesIsPassedOn(t *testing.T) {
	helper := helperThat(t, `read x; echo '{"id":1,"error":"That window is no longer open."}'; read x`)
	if err := helper.BringToFront(context.Background(), desktop.Window{ID: 1}); err == nil || err.Error() != "That window is no longer open." {
		t.Errorf("got %v", err)
	}
}

func TestACrashedHelperIsStartedAgainForTheNextRequest(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "crashed")
	helper := helperThat(t, `read x; if [ ! -e `+marker+` ]; then touch `+marker+`; exit 1; fi; echo '{"id":2,"volume":50}'; read x`)
	if _, err := helper.ChangeVolume(context.Background(), "up"); err == nil {
		t.Fatal("the crash went unnoticed")
	}
	if volume, err := helper.ChangeVolume(context.Background(), "up"); err != nil || volume != 50 {
		t.Errorf("volume %d, %v", volume, err)
	}
}

func TestAStuckHelperDoesNotBlockJarvis(t *testing.T) {
	helper := helperThat(t, `read x; read x`)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := helper.SwitchDesktop(ctx, "next"); err == nil {
		t.Error("a request without an answer was reported as done")
	}
}

func TestAMissingHelperIsReported(t *testing.T) {
	if err := NewHelper("/nowhere/helper").Start(); err == nil {
		t.Error("a missing helper went unnoticed")
	}
}

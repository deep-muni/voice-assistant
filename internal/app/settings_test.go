package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/deep-muni/voice-assistant/internal/models"
)

func TestTheSettingsThatComeWithJarvisWork(t *testing.T) {
	read, err := readSettings("../../jarvis.toml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := models.Choose(read.Models, read.Jobs.Conversation); err != nil {
		t.Error(err)
	}
}

func TestASpellingMistakeInTheSettingsIsPointedOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jarvis.toml")
	if err := os.WriteFile(path, []byte("[jobs]\nconversashun = []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readSettings(path); err == nil || !strings.Contains(err.Error(), "conversashun") {
		t.Errorf("got %v", err)
	}
}

func TestMissingSettingsAreReported(t *testing.T) {
	if _, err := readSettings(filepath.Join(t.TempDir(), "none.toml")); err == nil {
		t.Error("missing settings went unnoticed")
	}
}

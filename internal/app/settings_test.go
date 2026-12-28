package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/deep-muni/voice-assistant/internal/adapters/llm"
)

func TestTheSettingsThatComeWithJarvisWork(t *testing.T) {
	read, err := readSettings("../../jarvis.toml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := llm.Choose(read.Models, read.Jobs.Conversation); err != nil {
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

func TestALocalFileAddsToTheSettings(t *testing.T) {
	folder := t.TempDir()
	for name, content := range map[string]string{
		"jarvis.toml":       "calls_you = \"sir\"\n[nicknames]\nmail = \"Outlook\"\n",
		"jarvis.local.toml": "notes = \"Works on boats.\"\n[nicknames]\nboat = \"Boat Planner\"\n",
	} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read, err := readSettings(filepath.Join(folder, "jarvis.toml"))
	if err != nil || read.CallsYou != "sir" || read.Notes != "Works on boats." || len(read.Nicknames) != 2 {
		t.Errorf("read %+v, %v", read, err)
	}
}

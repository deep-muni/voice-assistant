package app

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/deep-muni/voice-assistant/internal/adapters/platform"
)

// withoutScreen is a system that nobody wrote a desktop helper for.
var withoutScreen = platform.System{Name: "Plan 9"}

// started runs all of Jarvis with these settings, and gives what it says.
func started(t *testing.T, system platform.System, settings, typed string, arguments ...string) (string, error) {
	t.Helper()
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "jarvis.toml"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	var said bytes.Buffer
	err := run(t.Context(), arguments, folder, system, strings.NewReader(typed), &said)
	return said.String(), err
}

func TestJarvisWorksOnASystemWithoutADesktopHelper(t *testing.T) {
	said, err := started(t, withoutScreen, `calls_you = "sir"`, "", "what time is it")
	if err != nil || !strings.HasPrefix(said, "It's ") {
		t.Errorf("said %q, %v", said, err)
	}
	said, err = started(t, withoutScreen, "", "", "open", "notepad")
	if err != nil || !strings.Contains(said, "I can't do that yet") {
		t.Errorf("said %q, %v", said, err)
	}
	if _, err := started(t, withoutScreen, "", "", "-voice"); !errors.Is(err, errNoWindow) {
		t.Errorf("without a window to show that it listens: %v", err)
	}
}

func TestRequestsCanBeTypedOneAfterAnother(t *testing.T) {
	said, err := started(t, withoutScreen, "", "what time is it\n\nwhat's the date\n")
	if err != nil || !strings.Contains(said, "> It's ") || strings.Count(said, "\n") != 3 {
		t.Errorf("said %q, %v", said, err)
	}
}

func TestAMistakeInTheSettingsStopsJarvisBeforeItStarts(t *testing.T) {
	for mistake, named := range map[string]string{
		"[jobs]\nconversation = [\"nobody\"]": "nobody",
		"[search]\nusual = \"kagi\"":          "kagi",
		"[search]\nmedia = \"tapes\"\n[websites]\ntapes = { address = \"https://a.example/\" }": "tapes",
		"[programs.git]\ncommand = []": "git",
	} {
		if said, err := started(t, withoutScreen, mistake, "", "what time is it"); err == nil || !strings.Contains(err.Error(), named) {
			t.Errorf("%q: said %q, %v", mistake, said, err)
		}
	}
}

func TestTheModelsInTheSettingsCanBeTried(t *testing.T) {
	said, err := started(t, withoutScreen, "", "", "-test-models")
	if err != nil || !strings.Contains(said, "no models") {
		t.Errorf("said %q, %v", said, err)
	}
	said, err = started(t, withoutScreen, "[models.far]\ntype = \"openai\"\naddress = \"http://127.0.0.1:1\"\nmodel = \"any\"", "", "-test-models")
	if err != nil || !strings.HasPrefix(said, "far: failed") {
		t.Errorf("said %q, %v", said, err)
	}
}

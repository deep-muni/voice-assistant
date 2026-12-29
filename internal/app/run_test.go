package app

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// replying is a service with an AI model that gives these answers, and keeps what it was asked.
func replying(t *testing.T, answers ...string) (settings string, asked *[]string) {
	t.Helper()
	asked = &[]string{}
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		question, err := io.ReadAll(r.Body)
		if err != nil || len(*asked) >= len(answers) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		*asked = append(*asked, string(question))
		fmt.Fprintf(w, `{"choices":[{"message":%s}]}`, answers[len(*asked)-1])
	}))
	t.Cleanup(service.Close)
	return "[jobs]\nconversation = [\"near\"]\n[models.near]\ntype = \"openai\"\naddress = \"" + service.URL + "\"\nmodel = \"any\"\n", asked
}

func TestJarvisStillKnowsAfterARestartWhatItWasTold(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, home)
	}
	settings, asked := replying(t,
		`{"tool_calls":[{"id":"1","type":"function","function":{"name":"remember","arguments":"{\"note\":\"Never use tabs.\"}"}}]}`,
		`{"content":"Noted."}`, `{"content":"Hello."}`, `{"content":"Hello."}`)
	for _, step := range []struct {
		request, said string
		mayRemember   bool
		knows         bool
	}{{"never use tabs again", "Noted.", true, false}, {"tell me about spaces", "Hello.", true, true}, {"tell me about spaces", "Hello.", false, false}} {
		allowed := fmt.Sprintf("%s[tools]\nmemory = %t\n", settings, step.mayRemember)
		said, err := started(t, withoutScreen, allowed, "", step.request)
		if err != nil || strings.TrimSpace(said) != step.said {
			t.Fatalf("%q: said %q, %v", step.request, said, err)
		}
		if first := (*asked)[len(*asked)-1]; step.request != "never use tabs again" && strings.Contains(first, "- Never use tabs.") != step.knows {
			t.Errorf("with memory %t it was asked %s", step.mayRemember, first)
		}
	}
}

func TestATimerThatWasDueMeanwhileIsToldAtTheNextStart(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, home)
	}
	const allowed = "[tools]\nreminders = true\n"
	if said, err := started(t, withoutScreen, allowed, "set a timer for 1 second\n"); err != nil || !strings.Contains(said, "Your timer for 1 second is running.") {
		t.Fatalf("said %q, %v", said, err)
	}
	time.Sleep(time.Second)
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "jarvis.toml"), []byte(allowed), 0o600); err != nil {
		t.Fatal(err)
	}
	keyboard, typing := io.Pipe()
	screen, said := io.Pipe()
	ended := make(chan error, 1)
	go func() {
		err := run(t.Context(), nil, folder, withoutScreen, keyboard, said)
		ended <- errors.Join(err, said.Close())
	}()
	lines := bufio.NewScanner(screen)
	for lines.Scan() {
		if strings.Contains(lines.Text(), "Your timer for 1 second is up.") {
			break
		}
	}
	go func() { _, _ = io.Copy(io.Discard, screen) }()
	typing.Close()
	if err := <-ended; err != nil || !strings.Contains(lines.Text(), "is up") {
		t.Errorf("said %q, %v", lines.Text(), err)
	}
}

func TestJarvisSetsNoTimerWhenItEndsAfterTheAnswer(t *testing.T) {
	if said, err := started(t, withoutScreen, "[tools]\nreminders = true\n", "", "set a timer for 1 minute"); err != nil || !strings.Contains(said, "I can't do that yet") {
		t.Errorf("said %q, %v", said, err)
	}
}

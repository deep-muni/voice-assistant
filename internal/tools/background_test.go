package tools

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

const soon = 5 * time.Second

// watched is a background whose changes and news can be waited for.
type watched struct {
	*Background
	running chan []Running
	news    chan News
	shown   chan []string
}

func watch() watched {
	seen := watched{running: make(chan []Running, 20), news: make(chan News, 20), shown: make(chan []string, 5)}
	seen.Background = NewBackground(func(commandLine []string) error {
		seen.shown <- commandLine
		return nil
	})
	seen.Watch(func(now []Running) { seen.running <- now }, func(news News) { seen.news <- news })
	return seen
}

func next[T any](t *testing.T, from <-chan T) T {
	t.Helper()
	select {
	case value := <-from:
		return value
	case <-time.After(soon):
		t.Fatal("nothing happened")
		panic("unreachable")
	}
}

func (w watched) use(t *testing.T, tool, id string) string {
	t.Helper()
	result, err := w.Use(t.Context(), call(t, tool, map[string]any{"id": id}), "")
	if err != nil {
		t.Fatal(err)
	}
	return result.Text
}

// begins starts a command that goes on in the background as job1.
func (w watched) begins(t *testing.T, line string) {
	t.Helper()
	shell := NewShell(w.Background)
	shell.patience = 100 * time.Millisecond
	result, err := agree(t, shell, command(t, line))
	if err != nil || !strings.Contains(result.Text, "goes on in the background as job1") {
		t.Fatalf("got %+v, %v", result, err)
	}
	if now := next(t, w.running); len(now) != 1 || now[0].Title != "try it" {
		t.Fatalf("shows %+v", now)
	}
}

func TestABackgroundJobCanBeStoppedInTheWindowAndByTheModel(t *testing.T) {
	for name, stop := range map[string]func(*testing.T, watched){
		"window": func(_ *testing.T, seen watched) { seen.Stop("job1") },
		"model":  func(t *testing.T, seen watched) { seen.use(t, stopJob, "job1") },
	} {
		seen := watch()
		seen.begins(t, "echo ready; sleep 30")
		job, _ := seen.find("job1")
		stop(t, seen)
		if now := next(t, seen.running); len(now) != 0 {
			t.Errorf("%s: still shows %+v", name, now)
		}
		select {
		case <-job.job.(*commandJob).ended:
		case <-time.After(soon):
			t.Errorf("%s: the program goes on", name)
		}
		if len(seen.news) > 0 {
			t.Errorf("%s: told the user what they did themselves", name)
		}
	}
}

func TestAFrozenProgramCanBeStopped(t *testing.T) {
	seen := watch()
	seen.begins(t, "kill -STOP $$")
	job, _ := seen.find("job1")
	seen.Stop("job1")
	select {
	case <-job.job.(*commandJob).ended:
	case <-time.After(soon):
		t.Error("it goes on")
	}
}

func TestTheEndOfAJobIsToldAndCanBeAskedAbout(t *testing.T) {
	seen := watch()
	seen.begins(t, "sleep 0.5; echo all good")
	if glance := seen.Glance(t.Context()); !strings.Contains(glance, "job1 (try it) goes on since") {
		t.Errorf("the model sees %q", glance)
	}
	if news := next(t, seen.news); news.Title != "try it" || news.Said != "all good" || news.NeedsUser {
		t.Errorf("told %+v", news)
	}
	for _, isOver := seen.find("job1"); !isOver; _, isOver = seen.find("job1") {
		next(t, seen.running)
	}
	if said := seen.use(t, checkJob, "job1"); !strings.Contains(said, "all good") || !strings.Contains(said, "ended") {
		t.Errorf("the model gets %q", said)
	}
}

func TestAJobIsShownInATerminalWhileItGoesOn(t *testing.T) {
	seen := watch()
	seen.begins(t, "echo working on it; sleep 30")
	defer seen.Close()
	seen.Show("job1")
	line := next(t, seen.shown)
	written, err := os.ReadFile(line[len(line)-1])
	if err != nil || strings.TrimSpace(string(written)) != "working on it" {
		t.Errorf("%q shows %q, %v", line, written, err)
	}
	if said := seen.use(t, showJob, "job1"); !strings.Contains(said, "open in a terminal") || !slices.Equal(next(t, seen.shown), line) {
		t.Errorf("the model gets %q", said)
	}
}

func TestAnUnknownJobIsExplainedToTheModel(t *testing.T) {
	seen := watch()
	for _, tool := range []string{checkJob, stopJob, showJob} {
		if said := seen.use(t, tool, "job7"); !strings.Contains(said, "no such job") {
			t.Errorf("%s gave %q", tool, said)
		}
	}
	seen.Show("job7")
	seen.Stop("job7")
}

func TestAServerThatIsUpIsToldWhileItGoesOn(t *testing.T) {
	w := watch()
	shell := NewShell(w.Background)
	shell.patience = 50 * time.Millisecond
	if _, err := agree(t, shell, command(t, "sleep 1; echo Migrating; echo 'Server LISTENING on port 1'; sleep 60")); err != nil {
		t.Fatal(err)
	}
	defer w.Stop("job1")
	ask := func(words ...string) string {
		result, err := w.Use(t.Context(), call(t, tellWhen, map[string]any{"id": "job1", "words": words}), "")
		if err != nil {
			t.Fatal(err)
		}
		return result.Text
	}
	if said := ask(" "); !strings.HasPrefix(said, "Nothing is waited for") {
		t.Errorf("without words: %q", said)
	}
	ask("listening on", "started")
	if news := next(t, w.news); news.Said != "Server LISTENING on port 1" || !news.GoesOn {
		t.Errorf("told %+v", news)
	}
	if said := ask("listening"); !strings.HasPrefix(said, "It says so already") {
		t.Errorf("afterwards: %q", said)
	}
}

func TestTheNewestLinesOfALongOutputAreKept(t *testing.T) {
	result, err := agree(t, NewShell(nil), command(t, "seq 1 9000; echo it broke here; exit 3"))
	if err != nil || !strings.HasPrefix(result.Text, "It failed") || !strings.HasSuffix(result.Text, "it broke here") {
		t.Errorf("got %d characters, %v", len(result.Text), err)
	}
}

func TestACommandRunsInATerminalThatStaysOpen(t *testing.T) {
	w := watch()
	run := call(t, "run_command", map[string]any{"command": `echo "it's; here" && greet`, "purpose": "greet", "in_terminal": true})
	t.Setenv("SHELL", "/bin/bash")
	t.Setenv("HOME", t.TempDir())
	if err := os.WriteFile(os.Getenv("HOME")+"/.bashrc", []byte("alias greet='echo hello from an alias'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := agree(t, NewShell(w.Background), run); err != nil {
		t.Fatal(err)
	}
	commandLine := next(t, w.shown)
	terminal := exec.Command(commandLine[0], commandLine[1:]...)
	ownGroup(terminal)
	terminal.Stdin = strings.NewReader("echo still open\n")
	said, _ := terminal.Output()
	for _, wanted := range []string{`$ echo "it's; here" && greet`, "it's; here\n", "hello from an alias\n", "still open\n"} {
		if !strings.Contains(string(said), wanted) {
			t.Errorf("%q is missing in %q", wanted, said)
		}
	}
	if ran(commandLine[len(commandLine)-1]) {
		t.Error("the file was left behind")
	}
}

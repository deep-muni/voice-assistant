//go:build unix

package programs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
	"github.com/deep-muni/voice-assistant/internal/core/tools/toolstest"
)

const soon = 5 * time.Second

func command(t *testing.T, line string) models.Call {
	t.Setenv("SHELL", "")
	return toolstest.Call(t, "run_command", map[string]any{"command": line, "purpose": "try it"})
}

// begins starts a command that goes on in the background as job1.
func begins(t *testing.T, w toolstest.Watched, line string) {
	t.Helper()
	shell := NewShell(w.Background, w.ShowInTerminal)
	shell.patience = 100 * time.Millisecond
	result, err := toolstest.Do(t, shell, command(t, line))
	if err != nil || !strings.Contains(result.Text, "goes on in the background as job1") {
		t.Fatalf("got %+v, %v", result, err)
	}
	if now := toolstest.Next(t, w.Running); len(now) != 1 || now[0].Title != "try it" {
		t.Fatalf("shows %+v", now)
	}
}

func TestOnlyACommandThatCouldDoHarmNeedsAYes(t *testing.T) {
	made := filepath.Join(t.TempDir(), "made")
	if result, err := NewShell(nil, nil).Use(t.Context(), command(t, "touch '"+made+"' && echo ok"), ""); err != nil || result.Text != "ok" || !ran(made) {
		t.Errorf("got %+v, %v", result, err)
	}
	deleting := command(t, "rm '"+made+"' && echo ok")
	if _, err := NewShell(nil, nil).Use(t.Context(), deleting, ""); err == nil || !ran(made) {
		t.Errorf("deleted without a yes: %v", err)
	}
	if result, err := toolstest.Agree(t, NewShell(nil, nil), deleting); err != nil || result.Text != "ok" || ran(made) {
		t.Errorf("got %+v, %v", result, err)
	}
}

func TestAProgramKeepsItsRulesInTheShell(t *testing.T) {
	for line, isFree := range map[string]bool{"az group list": true, "az vm start --name a": false, "az keyvault secret show --name a": false} {
		asked := azSaying(t, "echo found")
		if _, err := NewShell(nil, nil, shipped(t, "az").Account()).Use(t.Context(), command(t, line), ""); (err == nil) != isFree || ran(asked) != isFree {
			t.Errorf("%s: %v", line, err)
		}
	}
}

func TestACommandIsNeverHeldUpByATerminal(t *testing.T) {
	result, err := toolstest.Do(t, NewShell(nil, nil), command(t, "ps -o sid= -p $$ && echo $$"))
	if err != nil {
		t.Fatal(err)
	}
	if ids := strings.Fields(result.Text); len(ids) != 2 || ids[0] != ids[1] {
		t.Errorf("it shares the session of Jarvis: %q", result.Text)
	}
}

func TestACommandKeepsToWhatEveryToolDoes(t *testing.T) {
	toolstest.Check(t, NewShell(nil, nil))
}

func TestWipingADiskNeverRuns(t *testing.T) {
	if result, err := NewShell(nil, nil).Use(t.Context(), command(t, "rm -rf /"), ""); err != nil || result.Text != tools.Refused {
		t.Errorf("gave %+v, %v", result, err)
	}
}

func TestStoppingAJobEndsTheProgramEvenWhenItIsFrozen(t *testing.T) {
	for name, line := range map[string]string{"running": "sleep 30", "frozen": "kill -STOP $$"} {
		started := filepath.Join(t.TempDir(), "started")
		seen := toolstest.Watch()
		begins(t, seen, "echo $$ > '"+started+"'; "+line)
		seen.Stop("job1")
		written, err := os.ReadFile(started)
		if err != nil {
			t.Fatal(err)
		}
		id, err := strconv.Atoi(strings.TrimSpace(string(written)))
		if err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(soon); syscall.Kill(id, 0) == nil; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("the %s program goes on", name)
			}
		}
	}
}

func TestAJobIsShownInATerminalWhileItGoesOn(t *testing.T) {
	seen := toolstest.Watch()
	begins(t, seen, "echo working on it; sleep 30")
	defer seen.Close()
	seen.Show("job1")
	line := toolstest.Next(t, seen.Shown)
	written, err := os.ReadFile(line[len(line)-1])
	if err != nil || strings.TrimSpace(string(written)) != "working on it" {
		t.Errorf("%q shows %q, %v", line, written, err)
	}
}

func TestTheNewestLinesOfALongOutputAreKept(t *testing.T) {
	result, err := toolstest.Do(t, NewShell(nil, nil), command(t, "seq 1 9000; echo it broke here; exit 3"))
	if err != nil || !strings.HasPrefix(result.Text, "It failed") || !strings.HasSuffix(result.Text, "it broke here") {
		t.Errorf("got %d characters, %v", len(result.Text), err)
	}
}

func TestACommandRunsInATerminalThatStaysOpen(t *testing.T) {
	w := toolstest.Watch()
	run := toolstest.Call(t, "run_command", map[string]any{"command": `echo "it's; here" && greet`, "purpose": "greet", "in_terminal": true})
	t.Setenv("SHELL", "/bin/bash")
	t.Setenv("HOME", t.TempDir())
	if err := os.WriteFile(os.Getenv("HOME")+"/.bashrc", []byte("alias greet='echo hello from an alias'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := toolstest.Do(t, NewShell(w.Background, w.ShowInTerminal), run); err != nil {
		t.Fatal(err)
	}
	commandLine := toolstest.Next(t, w.Shown)
	terminal := exec.Command(commandLine[0], commandLine[1:]...)
	terminal.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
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

func TestACommandThatWorkedInATerminalIsToldAbout(t *testing.T) {
	for _, name := range []string{"bash", "zsh"} {
		shell, err := exec.LookPath(name)
		if err != nil {
			t.Logf("%s is not here", name)
			continue
		}
		for line, isTold := range map[string]bool{"true": true, "sleep 30": true, "false": false, "exit 3": false, "echo 'unclosed": false} {
			t.Run(name+" "+line, func(t *testing.T) {
				folder := t.TempDir()
				// Ubuntu lets zsh prepare its completions at the first start in a new home, which takes long on a busy computer.
				for variable, value := range map[string]string{"SHELL": shell, "HOME": folder, "ZDOTDIR": folder, "TMPDIR": folder, "skip_global_compinit": "yes"} {
					t.Setenv(variable, value)
				}
				w, told := toolstest.Watch(), make(chan string, 1)
				starter := NewShell(w.Background, w.ShowInTerminal)
				starter.patience = 700 * time.Millisecond
				starter.TellWhatWorked(func(purpose, line string) { told <- purpose + ": " + line })
				if _, err := starter.Use(t.Context(), toolstest.Call(t, "run_command", map[string]any{"command": line, "purpose": "try it", "in_terminal": true}), ""); err != nil {
					t.Fatal(err)
				}
				commandLine := toolstest.Next(t, w.Shown)
				terminal := exec.CommandContext(t.Context(), commandLine[0], commandLine[1:]...)
				terminal.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
				if err := terminal.Start(); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = syscall.Kill(-terminal.Process.Pid, syscall.SIGKILL); _ = terminal.Wait() })
				for deadline := time.Now().Add(terminalPatience); ; time.Sleep(10 * time.Millisecond) {
					if left, _ := filepath.Glob(folder + "/jarvis-*.ending"); len(left) == 0 {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("nobody noticed how it ended")
					}
				}
				select {
				case got := <-told:
					if !isTold || got != "try it: "+line {
						t.Errorf("told about %q", got)
					}
				case <-time.After(100 * time.Millisecond):
					if isTold {
						t.Error("nobody was told")
					}
				}
			})
		}
	}
}

func TestOnlyCommandsThatWorkedAreToldAbout(t *testing.T) {
	w := toolstest.Watch()
	defer w.Close()
	var told []string
	shell := NewShell(w.Background, w.ShowInTerminal)
	shell.patience = time.Second
	shell.TellWhatWorked(func(purpose, line string) { told = append(told, purpose+": "+line) })
	for _, line := range []string{"true", "false", "sleep 30"} {
		if _, err := toolstest.Do(t, shell, command(t, line)); err != nil {
			t.Fatal(err)
		}
	}
	// One that keeps running, such as a server, works too.
	if got := strings.Join(told, ", "); got != "try it: true, try it: sleep 30" {
		t.Errorf("told about %q", got)
	}
}

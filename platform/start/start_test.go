//go:build unix

// Package start holds only this test: it starts a stand-in for Jarvis the way each system does, in a home folder of its own.
package start

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// laptop is a pretend computer: a home folder with Jarvis in it, and stand-ins for the programs of its system.
type laptop struct {
	t           *testing.T
	home        string
	jarvis      string
	environment []string
}

// newLaptop has a system as uname names it, and the name of the Linux in WSL, if it is one.
func newLaptop(t *testing.T, uname, wsl string) *laptop {
	t.Helper()
	// The home has a space and a quote in its name, because those break scripts most easily.
	home := filepath.Join(t.TempDir(), "some one's home")
	pc := &laptop{t: t, home: home, jarvis: filepath.Join(home, "code", "jarvis")}
	pc.environment = []string{"HOME=" + home, "WSL_DISTRO_NAME=" + wsl, "PATH=" + filepath.Join(home, "programs") + ":" + os.Getenv("PATH")}
	pc.program("programs/uname", "echo "+uname)
	pc.program("code/jarvis/build/jarvis/jarvis", `echo "Jarvis runs in $(dirname "$0") with [$*]"; echo "[$*]" >> "$HOME/started"`)
	for _, name := range []string{"bin/background", "platform/start/starter.sh", "platform/start/wsl.sh", "platform/start/linux.sh", "platform/start/macos.sh", "platform/start/windows.ps1", "platform/start/jarvis.ico"} {
		content, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		pc.write("code/jarvis/"+name, string(content), 0o755)
	}
	if wsl != "" {
		// Windows notes what it is asked to do, and does it.
		pc.program("programs/cmd.exe", "echo 'C:\\wslg.exe'")
		pc.program("programs/wslpath", `for last; do :; done; echo "$last"`)
		pc.program("programs/powershell.exe", `case "$*" in *Popup*) echo "$*" >> "$HOME/told" ;; *) sed -n 's/^& { //p' >> "$HOME/asked"; echo "ended well" ;; esac`)
	}
	return pc
}

func (l *laptop) write(name, content string, mode os.FileMode) {
	l.t.Helper()
	path := filepath.Join(l.home, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		l.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		l.t.Fatal(err)
	}
}

func (l *laptop) program(name, does string) { l.write(name, "#!/bin/sh\n"+does+"\n", 0o755) }

// read gives an empty text for a file that is not there.
func (l *laptop) read(name string) string {
	content, _ := os.ReadFile(filepath.Join(l.home, name))
	return string(content)
}

func (l *laptop) run(program string, arguments ...string) (string, error) {
	command := exec.Command(program, arguments...)
	command.Env, command.Dir = l.environment, l.home
	said, err := command.CombinedOutput()
	return string(said), err
}

func (l *laptop) background(command string) string {
	l.t.Helper()
	said, err := l.run(filepath.Join(l.jarvis, "bin/background"), command)
	if err != nil {
		l.t.Fatalf("bin/background %s: %v\n%s", command, err, said)
	}
	return said
}

func (l *laptop) starter() string { return filepath.Join(l.home, ".local/share/jarvis/start") }

func (l *laptop) move(to string) {
	l.t.Helper()
	moved := filepath.Join(l.home, to)
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		l.t.Fatal(err)
	}
	if err := os.Rename(l.jarvis, moved); err != nil {
		l.t.Fatal(err)
	}
	l.jarvis = moved
}

func TestEachSystemGetsAShortcutToTheFixedPlaceAndCanLoseItAgain(t *testing.T) {
	for uname, shortcut := range map[string]string{"Linux": ".local/share/applications/jarvis.desktop", "Darwin": "Desktop/Jarvis.command"} {
		pc := newLaptop(t, uname, "")
		pc.background("shortcut")
		if made := pc.read(shortcut); !strings.Contains(made, `"`+pc.starter()+`"`) {
			t.Errorf("%s: the shortcut is %q", uname, made)
		}
		pc.background("no-shortcut")
		if left := pc.read(shortcut); left != "" {
			t.Errorf("%s: it is still there: %q", uname, left)
		}
	}
}

func TestTheShortcutOnMacOSOpensJarvis(t *testing.T) {
	pc := newLaptop(t, "Darwin", "")
	pc.background("shortcut")
	if said, err := pc.run(filepath.Join(pc.home, "Desktop/Jarvis.command")); err != nil || !strings.Contains(said, "with []") {
		t.Errorf("said %q, %v", said, err)
	}
}

func TestWindowsStartsJarvisInWSLFromTheFixedPlace(t *testing.T) {
	pc := newLaptop(t, "Linux", "Debian")
	pc.background("shortcut")
	asked := pc.read("asked")
	quoted := strings.ReplaceAll(pc.starter(), "'", "''")
	if !strings.HasPrefix(asked, "Add-JarvisShortcut ") || !strings.Contains(asked, `'-d Debian --cd ~ -- "`+quoted+`"'`) {
		t.Errorf("Windows was asked %q", asked)
	}
	if said, err := pc.run(pc.starter()); err != nil || pc.read("started") != "[-voice]\n" {
		t.Errorf("the starter said %q, %v, and started %q", said, err, pc.read("started"))
	}
}

func TestJarvisIsFoundAgainAfterItsFolderMoved(t *testing.T) {
	pc := newLaptop(t, "Linux", "")
	pc.background("shortcut")
	pc.move("other place/renamed")
	// A copy in the old place's neighbourhood is not the folder that moved.
	pc.program("code/copy/bin/background", "echo wrong copy")
	said, err := pc.run(pc.starter())
	if err != nil || !strings.Contains(said, "has moved") || !strings.Contains(said, "Jarvis runs in "+pc.jarvis) {
		t.Fatalf("said %q, %v", said, err)
	}
	if said, err = pc.run(pc.starter()); err != nil || strings.Contains(said, "has moved") {
		t.Errorf("it does not remember the new place: %q, %v", said, err)
	}
}

func TestTheUserIsToldWhenJarvisIsGone(t *testing.T) {
	for _, wsl := range []string{"", "Debian"} {
		pc := newLaptop(t, "Linux", wsl)
		pc.background("shortcut")
		if err := os.RemoveAll(pc.jarvis); err != nil {
			t.Fatal(err)
		}
		said, err := pc.run(pc.starter())
		if err == nil || !strings.Contains(said, "Jarvis is no longer in "+pc.jarvis) {
			t.Errorf("said %q, %v", said, err)
		}
		// Without a terminal nobody sees what was said, so Windows shows it.
		if wsl != "" && !strings.Contains(pc.read("told"), "Jarvis is no longer in ") {
			t.Errorf("Windows showed %q", pc.read("told"))
		}
	}
}

func TestJarvisSaysThatItIsNotBuiltYet(t *testing.T) {
	pc := newLaptop(t, "Linux", "Debian")
	if err := os.RemoveAll(filepath.Join(pc.jarvis, "build")); err != nil {
		t.Fatal(err)
	}
	if said, err := pc.run(filepath.Join(pc.jarvis, "bin/background"), "start"); err == nil || !strings.Contains(said, "not built yet") {
		t.Errorf("said %q, %v", said, err)
	}
}

func TestWithoutAWindowJarvisOpensInTheTerminalAndNeverHides(t *testing.T) {
	pc := newLaptop(t, "Linux", "")
	if said := pc.background("start"); !strings.Contains(said, "with []") {
		t.Errorf("start said %q", said)
	}
	if said, err := pc.run(filepath.Join(pc.jarvis, "bin/background"), "on"); err == nil || !strings.Contains(said, "no window on this system yet") {
		t.Errorf("on said %q, %v", said, err)
	}
}

func TestJarvisStartsOnceWhenLinuxMadeNoFolderForTheSession(t *testing.T) {
	pc := newLaptop(t, "Linux", "Debian")
	pc.environment = append(pc.environment, "XDG_RUNTIME_DIR="+filepath.Join(pc.home, "never made"))
	if said := pc.background("status"); !strings.Contains(said, "Running now: no") {
		t.Errorf("before it is started: %q", said)
	}
	pc.program("code/jarvis/build/jarvis/jarvis", `echo "[$*]" >> "$HOME/started"; "$HOME/code/jarvis/bin/background" status >> "$HOME/seen"; "$HOME/code/jarvis/bin/background" run`)
	pc.background("run")
	if started := pc.read("started"); started != "[-voice]\n" {
		t.Errorf("it started %q", started)
	}
	if seen := pc.read("seen"); !strings.Contains(seen, "Running now: yes") {
		t.Errorf("while it runs: %q", seen)
	}
}

package platform

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// installed puts stand-ins for programs on the PATH, each with its own script.
func installed(t *testing.T, scripts map[string]string) (folder string) {
	t.Helper()
	folder = t.TempDir()
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
	return folder
}

func TestEverySystemIsRecognised(t *testing.T) {
	for _, test := range []struct{ os, linux, name string }{
		{"windows", "", "Windows"}, {"linux", "Ubuntu", "Windows"}, {"linux", "", "Linux"}, {"darwin", "", "macOS"}, {"freebsd", "", "Linux"},
	} {
		if system := systemOf(test.os, test.linux); system.Name != test.name {
			t.Errorf("%s with %q is taken for %s", test.os, test.linux, system.Name)
		}
	}
	if Here().Name == "" {
		t.Error("this system has no name")
	}
}

func TestASystemWithoutAHelperSaysSo(t *testing.T) {
	for _, os := range []string{"linux", "darwin"} {
		system := systemOf(os, "")
		if _, err := system.HelperCommand(t.Context(), Setting{}, "/jarvis"); !errors.Is(err, ErrNoHelper) {
			t.Errorf("%s: %v", os, err)
		}
		if err := system.ShowInTerminal([]string{"sh"}); !errors.Is(err, ErrNoTerminal) {
			t.Errorf("%s: %v", os, err)
		}
	}
}

func TestTheHelperIsFoundFromWindowsAndFromLinuxInside(t *testing.T) {
	folder := installed(t, map[string]string{"dotnet.exe": "", "wslpath": `echo "W:$2"`})
	dotnet, setting := filepath.Join(folder, "dotnet.exe"), Setting{Dotnet: "dotnet.exe"}
	for linux, want := range map[string][]string{
		"":       {dotnet, "/jarvis/desktop/jarvis-desktop.dll"},
		"Ubuntu": {dotnet, "W:/jarvis/desktop/jarvis-desktop.dll"},
	} {
		os := map[bool]string{true: "windows", false: "linux"}[linux == ""]
		if command, err := systemOf(os, linux).HelperCommand(t.Context(), setting, "/jarvis"); err != nil || !slices.Equal(command, want) {
			t.Errorf("%s: %q, %v", os, command, err)
		}
	}
}

func TestAMissingDotnetIsExplained(t *testing.T) {
	_, err := systemOf("linux", "Ubuntu").HelperCommand(t.Context(), Setting{Dotnet: "no-such-dotnet"}, "/jarvis")
	if err == nil || !strings.Contains(err.Error(), "[windows]") {
		t.Errorf("got %v", err)
	}
}

func TestATerminalOpensWithTheProgramInIt(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	folder := installed(t, map[string]string{"wt.exe": `echo "$@" > '` + seen + `.new' && mv '` + seen + `.new' '` + seen + `'`, "greet": ""})
	if err := systemOf("linux", "Ubuntu").ShowInTerminal([]string{"greet", "me"}); err != nil {
		t.Fatal(err)
	}
	want := "-w new wsl.exe -d Ubuntu --cd ~ --exec " + filepath.Join(folder, "greet") + " me\n"
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if opened, err := os.ReadFile(seen); err == nil {
			if string(opened) != want {
				t.Errorf("opened %q, want %q", opened, want)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no terminal opened")
		}
	}
}

func TestAMissingProgramOpensNoTerminal(t *testing.T) {
	if err := systemOf("windows", "").ShowInTerminal([]string{"no-such-program"}); err == nil {
		t.Error("nobody noticed")
	}
}

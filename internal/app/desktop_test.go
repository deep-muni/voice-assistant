//go:build unix

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/deep-muni/voice-assistant/internal/adapters/platform"
)

// windowsPC puts stand-ins for the programs of Windows on the PATH. Its helper knows
// Notepad, shows a window for whatever was opened, and keeps what it was asked.
func windowsPC(t *testing.T) (system platform.System, asked string) {
	t.Helper()
	folder := t.TempDir()
	asked = filepath.Join(folder, "asked")
	for name, script := range map[string]string{
		"wslpath": `echo "$2"`,
		"dotnet.exe": `shown=
while read -r line; do
  echo "$line" >> '` + asked + `'
  id=$(echo "$line" | sed 's/{"id":\([0-9]*\).*/\1/')
  case "$line" in
    *'"apps"'*) echo "{\"id\":$id,\"apps\":[{\"id\":\"notepad-id\",\"name\":\"Notepad\"}]}" ;;
    *'"windows"'*) echo "{\"id\":$id,\"windows\":[$shown]}" ;;
    *'"open"'* | *'"browse"'*)
      shown='{"id":7,"title":"Notepad and kagi","app":"notepad","front":true,"minimised":false}'
      echo "{\"id\":$id}" ;;
    *) echo "{\"id\":$id}" ;;
  esac
done`,
	} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WSL_DISTRO_NAME", "Ubuntu")
	return platform.Here(), asked
}

func TestARequestReachesTheScreen(t *testing.T) {
	const settings = `
[search]
usual = "kagi"
[websites]
kagi = { address = "https://kagi.example/", search = "https://kagi.example/search?q=" }
[windows]
dotnet = "dotnet.exe"
`
	for request, want := range map[string]string{
		"open notepad":           `"action":"open","app":"notepad-id"`,
		"search for red bicycle": `"action":"browse","value":"https://kagi.example/search?q=red+bicycle"`,
		"open kagi":              `"action":"browse","value":"https://kagi.example/"`,
	} {
		system, asked := windowsPC(t)
		if said, err := started(t, system, settings, "", request); err != nil || said == "" {
			t.Errorf("%s: said %q, %v", request, said, err)
		}
		if lines, err := os.ReadFile(asked); err != nil || !strings.Contains(string(lines), want) {
			t.Errorf("%s: the helper was asked %s, %v", request, lines, err)
		}
	}
}

func TestAMissingDotnetStopsJarvisWithWhatToDo(t *testing.T) {
	system, _ := windowsPC(t)
	if _, err := started(t, system, "[windows]\ndotnet = \"no-such-dotnet\"", "", "open notepad"); err == nil || !strings.Contains(err.Error(), "install its runtime") {
		t.Errorf("got %v", err)
	}
}

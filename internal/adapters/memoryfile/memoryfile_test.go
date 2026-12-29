package memoryfile

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/memory"
)

func TestWhatIsRememberedOutlivesJarvis(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "memory.toml")
	if kept, err := New(path).Read(); err != nil || len(kept.Notes)+len(kept.Commands) != 0 {
		t.Errorf("before anything is remembered: %+v, %v", kept, err)
	}
	all := memory.Kept{
		Notes:    []string{`Say "hello" in C:\new.`, "Ångström’s app is Notion."},
		Commands: []memory.Command{{Purpose: "start the shop", Line: `cd ~/shop && ./start "now" 'it'`, Times: 3, Last: time.Date(2026, 12, 29, 20, 0, 0, 0, time.UTC)}},
	}
	for range 2 {
		if err := New(path).Write(all); err != nil {
			t.Fatal(err)
		}
	}
	if kept, err := New(path).Read(); err != nil || !reflect.DeepEqual(kept, all) {
		t.Errorf("got %+v, %v", kept, err)
	}
	if beside, err := os.ReadDir(filepath.Dir(path)); err != nil || len(beside) != 1 {
		t.Errorf("it leaves %v behind, %v", beside, err)
	}
	if about, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && about.Mode().Perm() != 0o600 {
		t.Errorf("others may read it: %v, %v", about.Mode(), err)
	}
}

func TestAMistakeInTheFileIsPointedOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.toml")
	for mistake, named := range map[string]string{"[[notes]]\ntekst = \"a\"": "tekst", "[[notes]\n": "memory.toml"} {
		if err := os.WriteFile(path, []byte(mistake), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := New(path).Read(); err == nil || !strings.Contains(err.Error(), named) {
			t.Errorf("%q: %v", mistake, err)
		}
	}
}

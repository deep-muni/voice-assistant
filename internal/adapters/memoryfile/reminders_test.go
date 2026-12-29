package memoryfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/deep-muni/voice-assistant/internal/core/reminders"
)

func TestRemindersOutliveJarvis(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "reminders.toml")
	if all, err := NewReminders(path).Read(); err != nil || len(all) != 0 {
		t.Errorf("before any is set: %+v, %v", all, err)
	}
	every, err := reminders.ParseRhythm("9:05 every monday, friday")
	if err != nil {
		t.Fatal(err)
	}
	set := []reminders.Reminder{
		{About: "stretch", At: time.Now().Add(time.Hour).Round(0), Every: every},
		{About: `Say "hello"`, At: time.Now().Add(time.Hour).Round(0)},
		{At: time.Date(2027, 1, 31, 17, 0, 0, 0, time.FixedZone("", 19800)), Length: 90 * time.Minute},
	}
	if err := NewReminders(path).Write(set); err != nil {
		t.Fatal(err)
	}
	all, err := NewReminders(path).Read()
	if err != nil || len(all) != len(set) {
		t.Fatalf("got %+v, %v", all, err)
	}
	for i, each := range all {
		if each.About != set[i].About || !each.At.Equal(set[i].At) || each.Length != set[i].Length || each.Every != set[i].Every {
			t.Errorf("got %+v, want %+v", each, set[i])
		}
	}
}

func TestAMistakeInTheRemindersIsPointedOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reminders.toml")
	for mistake, named := range map[string]string{
		"[[reminders]]\nwhen = \"a\"": "when",
		"[[reminders]\n":              "reminders.toml",
		"[[reminders]]\nat = 2027-01-31T17:00:00Z\nlength = \"a while\"":             "a while",
		"[[reminders]]\nat = 2027-01-31T17:00:00Z\nrepeats = \"9:00 every moonday\"": "moonday",
	} {
		if err := os.WriteFile(path, []byte(mistake), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := NewReminders(path).Read(); err == nil || !strings.Contains(err.Error(), named) {
			t.Errorf("%q: %v", mistake, err)
		}
	}
}

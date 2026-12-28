package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheWordsAfterTheOptionsAreTheRequest(t *testing.T) {
	chosen, err := parse([]string{"-settings", "mine.toml", "open", "notepad"}, "/jarvis")
	if err != nil || chosen.request != "open notepad" || chosen.settings != "mine.toml" {
		t.Errorf("got %+v, %v", chosen, err)
	}
}

func TestSettingsAreLookedForBesideTheProgram(t *testing.T) {
	if chosen, err := parse(nil, "/jarvis"); err != nil || chosen.settings != filepath.Join("/jarvis", "jarvis.toml") {
		t.Errorf("got %+v, %v", chosen, err)
	}
}

func TestALargeLogMakesRoomForANewOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jarvis.log")
	for _, size := range []int64{0, largestLog - 1, largestLog} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(path, size); err != nil {
			t.Fatal(err)
		}
		if err := makeRoom(path); err != nil {
			t.Fatal(err)
		}
		_, err := os.Stat(path)
		if madeRoom := os.IsNotExist(err); madeRoom != (size == largestLog) {
			t.Errorf("%d bytes: made room is %t", size, madeRoom)
		}
	}
}

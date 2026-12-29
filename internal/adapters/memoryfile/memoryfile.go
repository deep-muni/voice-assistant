// Package memoryfile keeps what Jarvis remembers, and what it reminds of, in files that the user can read and change.
package memoryfile

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/deep-muni/voice-assistant/internal/core/memory"
)

const heading = `# What Jarvis remembers. You can change or delete anything here, also while Jarvis runs.
# Jarvis writes this file anew when it remembers something, so comments of your own are not kept.

`

// File is read each time, so that what the user changes in it counts at once.
type File struct{ path string }

func New(path string) File { return File{path} }

type written struct {
	Notes    []note    `toml:"notes"`
	Commands []command `toml:"commands"`
}

type note struct {
	Text string `toml:"text"`
}

type command struct {
	Purpose string    `toml:"purpose"`
	Line    string    `toml:"line"`
	Times   int       `toml:"times"`
	Last    time.Time `toml:"last"`
}

func (f File) Read() (memory.Kept, error) {
	var found written
	known, err := toml.DecodeFile(f.path, &found)
	if errors.Is(err, fs.ErrNotExist) {
		return memory.Kept{}, nil
	}
	if err != nil {
		return memory.Kept{}, fmt.Errorf("read %s: %w", f.path, err)
	}
	// Writing the file anew would lose what is not understood.
	if unknown := known.Undecoded(); len(unknown) > 0 {
		return memory.Kept{}, fmt.Errorf("%s has something Jarvis does not know: %s", f.path, unknown[0])
	}
	var kept memory.Kept
	for _, each := range found.Notes {
		kept.Notes = append(kept.Notes, each.Text)
	}
	for _, each := range found.Commands {
		kept.Commands = append(kept.Commands, memory.Command(each))
	}
	return kept, nil
}

func (f File) Write(kept memory.Kept) error {
	var all written
	for _, text := range kept.Notes {
		all.Notes = append(all.Notes, note{text})
	}
	for _, each := range kept.Commands {
		all.Commands = append(all.Commands, command(each))
	}
	return replace(f.path, heading, all)
}

// replace puts a whole new file in place of the old one, so that a crash never leaves half of it. Only its owner may read it.
func replace(path, above string, all any) error {
	content := bytes.NewBufferString(above)
	if err := toml.NewEncoder(content).Encode(all); err != nil {
		return err
	}
	folder := filepath.Dir(path)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(folder, "jarvis-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(content.Bytes())
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

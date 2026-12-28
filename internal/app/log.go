package app

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"runtime/debug"
)

const largestLog = 5 << 20

// logTo adds to the log at path. A log that has grown large makes room for a new one, and one old log is kept.
func logTo(path string) (closeLog func(), err error) {
	if err := makeRoom(path); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	// In the background nobody sees the terminal, so what a crash prints goes to the log too.
	if err := debug.SetCrashOutput(file, debug.CrashOptions{}); err != nil {
		file.Close()
		return nil, err
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(file, nil)))
	return func() { file.Close() }, nil
}

func makeRoom(path string) error {
	log, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || log.Size() < largestLog {
		return err
	}
	return os.Rename(path, path+".old")
}

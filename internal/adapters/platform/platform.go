// Package platform knows what differs between operating systems. Nothing else in Jarvis does.
//
// To support another system, describe it in systems and write a desktop helper for it that speaks the messages in
// platform/protocol.json. Until it has one, Jarvis works there without the screen.
package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

var (
	// ErrNoHelper means that nobody wrote a desktop helper for this system yet.
	ErrNoHelper = errors.New("there is no desktop helper for this system yet")
	// ErrNoTerminal means that nobody wrote down yet how this system opens a terminal.
	ErrNoTerminal = errors.New("opening a terminal is not known for this system yet")
)

// Setting is what the settings file says about each system that needs it.
type Setting struct {
	// Dotnet is the .NET program that runs the helper on Windows.
	Dotnet string
}

// System is what Jarvis runs on.
type System struct {
	// Name is how people call it.
	Name string
	// helper gives the command that starts the desktop helper, which lies in the folder of Jarvis. It may be nil.
	helper func(ctx context.Context, setting Setting, folder string) ([]string, error)
	// inTerminal gives the command that opens a terminal with a program in it. It may be nil.
	inTerminal func(commandLine []string) []string
}

// Here is the system Jarvis runs on now.
func Here() System { return systemOf(runtime.GOOS, os.Getenv(linuxOnWindows)) }

// systemOf takes the name of the Linux that runs inside of Windows, or nothing.
func systemOf(os, linux string) System {
	switch {
	case os == "windows":
		return System{Name: "Windows", helper: helperOnWindows, inTerminal: inWindowsTerminal}
	case linux != "":
		return System{Name: "Windows", helper: helperFromLinux, inTerminal: fromLinuxInWindowsTerminal(linux)}
	case os == "darwin":
		return System{Name: "macOS"}
	default:
		return System{Name: "Linux"}
	}
}

// HelperCommand is how to start the desktop helper. It fails with ErrNoHelper where there is none.
func (s System) HelperCommand(ctx context.Context, setting Setting, folder string) ([]string, error) {
	if s.helper == nil {
		return nil, ErrNoHelper
	}
	return s.helper(ctx, setting, folder)
}

// ShowInTerminal opens a new terminal with a program in it.
func (s System) ShowInTerminal(commandLine []string) error {
	if s.inTerminal == nil {
		return ErrNoTerminal
	}
	program, err := exec.LookPath(commandLine[0])
	if err != nil {
		return err
	}
	opening := s.inTerminal(append([]string{program}, commandLine[1:]...))
	opened := exec.Command(opening[0], opening[1:]...)
	if err := opened.Start(); err != nil {
		return fmt.Errorf("open a terminal: %w", err)
	}
	// It only passes the work on, so how it ended says nothing.
	go func() { _ = opened.Wait() }()
	return nil
}

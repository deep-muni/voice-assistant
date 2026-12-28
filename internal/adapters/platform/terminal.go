package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
)

const windowsTerminal = "wt.exe"

// ShowInTerminal opens a new window of Windows Terminal with a program of this Linux in it.
func ShowInTerminal(commandLine []string) error {
	linux := os.Getenv("WSL_DISTRO_NAME")
	if linux == "" {
		return errors.New("opening a terminal is only known for Linux on Windows")
	}
	program, err := exec.LookPath(commandLine[0])
	if err != nil {
		return err
	}
	arguments := slices.Concat([]string{"-w", "new", "wsl.exe", "-d", linux, "--cd", "~", "--exec", program}, commandLine[1:])
	opened := exec.Command(windowsTerminal, arguments...)
	if err := opened.Start(); err != nil {
		return fmt.Errorf("open Windows Terminal: %w", err)
	}
	// It only passes the work on, so how it ended says nothing.
	go func() { _ = opened.Wait() }()
	return nil
}

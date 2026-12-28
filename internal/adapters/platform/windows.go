// Package platform knows what differs between operating systems. Nothing else in Jarvis does.
package platform

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// WindowsCommand is how to start the Windows helper, from Windows itself or from WSL.
// Microsoft's dotnet runs it, so Jarvis adds no program of its own to Windows.
func WindowsCommand(ctx context.Context, dotnet, helper string) ([]string, error) {
	found, err := exec.LookPath(dotnet)
	if err != nil {
		return nil, fmt.Errorf("find .NET on Windows (install its runtime, or set dotnet under [windows] in the settings): %w", err)
	}
	if runtime.GOOS == "windows" {
		return []string{found, helper}, nil
	}
	path, err := exec.CommandContext(ctx, "wslpath", "-w", helper).Output()
	if err != nil {
		return nil, fmt.Errorf("find %s from Windows (has bin/build been run?): %w", helper, err)
	}
	return []string{found, strings.TrimSpace(string(path))}, nil
}

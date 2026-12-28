package platform

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// linuxOnWindows is set by Windows in every Linux that it runs (WSL).
	linuxOnWindows  = "WSL_DISTRO_NAME"
	windowsTerminal = "wt.exe"
	windowsHelper   = "desktop/jarvis-desktop.dll"
)

// helperOnWindows is run by Microsoft's dotnet, so Jarvis adds no program of its own to Windows.
func helperOnWindows(_ context.Context, setting Setting, folder string) ([]string, error) {
	dotnet, err := exec.LookPath(setting.Dotnet)
	if err != nil {
		return nil, fmt.Errorf("find .NET on Windows (install its runtime, or set dotnet under [windows] in the settings): %w", err)
	}
	return []string{dotnet, filepath.Join(folder, windowsHelper)}, nil
}

func helperFromLinux(ctx context.Context, setting Setting, folder string) ([]string, error) {
	command, err := helperOnWindows(ctx, setting, folder)
	if err != nil {
		return nil, err
	}
	helper := command[1]
	path, err := exec.CommandContext(ctx, "wslpath", "-w", helper).Output()
	if err != nil {
		return nil, fmt.Errorf("find %s from Windows (has bin/build been run?): %w", helper, err)
	}
	return []string{command[0], strings.TrimSpace(string(path))}, nil
}

func inWindowsTerminal(commandLine []string) []string {
	return slices.Concat([]string{windowsTerminal, "-w", "new"}, commandLine)
}

func fromLinuxInWindowsTerminal(linux string) func([]string) []string {
	return func(commandLine []string) []string {
		return inWindowsTerminal(slices.Concat([]string{"wsl.exe", "-d", linux, "--cd", "~", "--exec"}, commandLine))
	}
}

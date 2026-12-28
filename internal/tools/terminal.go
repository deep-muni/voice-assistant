package tools

import (
	"fmt"
	"os"
)

// inTerminal gives the command line that runs a line in the user's own shell and then leaves that shell open. The line goes
// through a file, because each program between here and the terminal has its own rules for quotes and semicolons.
func inTerminal(line string) (commandLine []string, err error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "sh"
	}
	// Only its owner may read a temporary file. It deletes itself.
	file, err := os.CreateTemp("", "jarvis-*.sh")
	if err != nil {
		return nil, fmt.Errorf("write down the command: %w", err)
	}
	defer file.Close()
	if _, err := fmt.Fprintf(file, "rm -f %s\nprintf '%%s\\n' %s\n%s\nexec %s -i\n", quoted([]string{file.Name()}), quoted([]string{"$ " + line}), line, quoted([]string{shell})); err != nil {
		return nil, fmt.Errorf("write down the command: %w", err)
	}
	return []string{shell, "-i", file.Name()}, nil
}

package programs

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	// terminalPatience is how long a terminal may take to open.
	terminalPatience = time.Minute
	betweenGlances   = 200 * time.Millisecond

	hasBegun = "begins"
	worked   = "0"
)

// telling are the shells that can say how a line ended, all in the same way.
var telling = []string{"sh", "bash", "dash", "ksh", "zsh"}

// inTerminal gives the command line that runs a line in the user's own shell and then leaves that shell open. The line goes
// through a file, because each program between here and the terminal has its own rules for quotes and semicolons. How it went
// is written to the ending, unless that is empty or gone.
func inTerminal(line, ending string) (commandLine []string, err error) {
	shell := shellName()
	// Only its owner may read a temporary file. It deletes itself.
	file, err := os.CreateTemp("", "jarvis-*.sh")
	if err != nil {
		return nil, fmt.Errorf("write down the command: %w", err)
	}
	defer file.Close()
	script := []string{"rm -f " + quoted([]string{file.Name()}), "printf '%s\\n' " + quoted([]string{"$ " + line})}
	if ending == "" {
		script = append(script, line)
	} else {
		script = append(script, "jarvis_ending="+quoted([]string{ending}), `echo `+hasBegun+` >> "$jarvis_ending"`,
			// A line can also end the shell itself.
			`trap 'jarvis_code=$?; [ -e "$jarvis_ending" ] && echo $jarvis_code >> "$jarvis_ending"' EXIT`,
			line,
			`jarvis_code=$?; trap - EXIT; [ -e "$jarvis_ending" ] && echo $jarvis_code >> "$jarvis_ending"`)
	}
	script = append(script, "exec "+quoted([]string{shell})+" -i", "")
	if _, err := file.WriteString(strings.Join(script, "\n")); err != nil {
		return nil, fmt.Errorf("write down the command: %w", err)
	}
	return []string{shell, "-i", file.Name()}, nil
}

// newEnding makes the file in which a terminal tells how a line went. It is empty for a shell that can't.
func newEnding() (path string) {
	if !slices.Contains(telling, filepath.Base(shellName())) {
		return ""
	}
	file, err := os.CreateTemp("", "jarvis-*.ending")
	if err != nil {
		slog.Warn("nobody will know how a command in a terminal ends", "error", err)
		return ""
	}
	file.Close()
	return file.Name()
}

// didWork waits until a line in a terminal ended, or went on for so long that it does what it should, as a server does.
func didWork(ending string, patience time.Duration) bool {
	if ending == "" {
		return false
	}
	defer os.Remove(ending)
	var began time.Time
	for opened := time.Now(); time.Since(opened) < terminalPatience; time.Sleep(betweenGlances) {
		content, err := os.ReadFile(ending)
		if err != nil {
			slog.Warn("nobody knows how a command in a terminal ended", "error", err)
			return false
		}
		said := strings.Fields(string(content))
		switch {
		case len(said) > 1:
			return said[1] == worked
		case len(said) == 1 && began.IsZero():
			began = time.Now()
		case !began.IsZero() && time.Since(began) >= patience:
			return true
		}
	}
	return false
}

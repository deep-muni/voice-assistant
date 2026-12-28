//go:build unix

package process

import (
	"os/exec"
	"syscall"
	"time"
)

const timeToEnd = 2 * time.Second

// ownGroup gives the program a session without a terminal. In the terminal of Jarvis, an interactive shell in the
// background is halted as soon as it reaches for it, and never goes on.
func ownGroup(command *exec.Cmd) { command.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// killGroup asks first, because a program may want to tidy up. It may find that everything ended already, which is what we want.
func killGroup(command *exec.Cmd) {
	group := -command.Process.Pid
	_ = syscall.Kill(group, syscall.SIGTERM)
	time.AfterFunc(timeToEnd, func() { _ = syscall.Kill(group, syscall.SIGKILL) })
}

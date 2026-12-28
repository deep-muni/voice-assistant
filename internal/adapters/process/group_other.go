//go:build !unix

package process

import "os/exec"

func ownGroup(*exec.Cmd) {}

// killGroup may find that it ended already, which is what we want.
func killGroup(command *exec.Cmd) { _ = command.Process.Kill() }

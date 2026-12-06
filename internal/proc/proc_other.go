//go:build !unix

package proc

import "os/exec"

func setGroup(*exec.Cmd) {}

// Not a group signal: process groups are unix-only, so descendants may remain.
func terminate(cmd *exec.Cmd) { cmd.Process.Kill() }

func kill(cmd *exec.Cmd) { cmd.Process.Kill() }

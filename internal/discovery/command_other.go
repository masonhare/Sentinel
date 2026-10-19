//go:build !windows

package discovery

import "os/exec"

func hideCommand(cmd *exec.Cmd) {}

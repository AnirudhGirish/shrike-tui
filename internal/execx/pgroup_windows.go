//go:build windows

package execx

import "os/exec"

func setProcessGroup(cmd *exec.Cmd) {}

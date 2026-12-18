//go:build !windows

package cli

import "os/exec"

func ownConsole(*exec.Cmd) {}

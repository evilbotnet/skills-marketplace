//go:build !windows

package launch

import "syscall"

func sysExec(bin string, argv, env []string) error {
	return syscall.Exec(bin, argv, env)
}

//go:build !windows

package selfupdate

import (
	"os"
	"syscall"
)

// Restart turns this process into the new program: same terminal, same process number, so tmux and systemd notice nothing.
func Restart(exe string) error {
	return syscall.Exec(exe, append([]string{exe}, os.Args[1:]...), os.Environ())
}

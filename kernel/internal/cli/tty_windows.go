package cli

import (
	"os"
	"syscall"
)

// isTerminal reports whether f is a Windows console. Git Bash's own window is a pipe, not a console:
// there, start the command with `winpty`.
func isTerminal(f *os.File) bool {
	var mode uint32
	return syscall.GetConsoleMode(syscall.Handle(f.Fd()), &mode) == nil
}

package cli

import (
	"os"
	"syscall"
	"unsafe"
)

// isTerminal asks the kernel for f's terminal settings: /dev/null and a pipe have none.
func isTerminal(f *os.File) bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCGETA, uintptr(unsafe.Pointer(&t)))
	return errno == 0
}

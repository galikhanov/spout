//go:build unix

package spout

import (
	"os/exec"
	"syscall"
	"time"
)

// killGroupOnCancel makes canceling c kill its whole process group. Killing
// only the command would leave its children, such as a `sleep` in a shell
// script, holding stdout open, and c.Wait would block until they exit.
func killGroupOnCancel(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	c.WaitDelay = time.Second
}

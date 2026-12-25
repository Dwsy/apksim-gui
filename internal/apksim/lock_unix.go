//go:build unix

package apksim

import (
	"os"
	"path/filepath"
	"syscall"
)

func slotLockState(slotPath string) (bool, int) {
	f, err := os.Open(filepath.Join(slotPath, ".lock"))
	if os.IsNotExist(err) {
		return false, 0
	}
	if err != nil {
		return true, 0
	}
	defer f.Close()
	lock := syscall.Flock_t{Type: syscall.F_WRLCK}
	if err := syscall.FcntlFlock(f.Fd(), syscall.F_GETLK, &lock); err != nil {
		return true, 0
	}
	if lock.Type != syscall.F_UNLCK {
		return true, max(0, int(lock.Pid))
	}
	// BSD locks may have no identifiable process owner.
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return true, 0
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false, 0
}

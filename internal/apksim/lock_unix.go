//go:build unix

package apksim

import (
	"os"
	"path/filepath"
	"syscall"
)

func IsSlotLocked(slotPath string) bool {
	lockFile := filepath.Join(slotPath, ".lock")
	f, err := os.OpenFile(lockFile, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return true
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

//go:build !unix

package apksim

func slotLockState(slotPath string) (bool, int) {
	return false, 0
}

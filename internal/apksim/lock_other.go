//go:build !unix

package apksim

// IsSlotLocked 在非 Unix 目标（如 js/wasm 浏览器预览）下不探测本机文件锁。
func IsSlotLocked(slotPath string) bool {
	return false
}

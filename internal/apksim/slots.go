package apksim

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var slotPrefixRe = regexp.MustCompile(`^[a-z][a-z0-9]{0,15}$`)

func IsValidSlotPrefix(name string) bool {
	trimmed := strings.TrimSpace(name)
	return trimmed == "" || slotPrefixRe.MatchString(trimmed)
}

func SlotPrefix(slotName string) string {
	name := strings.TrimSpace(slotName)
	if name == "" || name == "default" || strings.HasPrefix(name, "instance-") {
		return ""
	}
	if idx := strings.LastIndexByte(name, '-'); idx > 0 && idx < len(name)-1 {
		prefix := name[:idx]
		suffix := name[idx+1:]
		allDigits := true
		for i := 0; i < len(suffix); i++ {
			if suffix[i] < '0' || suffix[i] > '9' {
				allDigits = false
				break
			}
		}
		if allDigits && slotPrefixRe.MatchString(prefix) {
			return prefix
		}
	}
	return ""
}

func SlotPrefixesForPackage(slots []SlotInfo, pkg string) []string {
	seen := map[string]bool{}
	var out []string
	for _, sl := range slots {
		if pkg != "" && sl.Package != pkg {
			continue
		}
		p := SlotPrefix(sl.Name)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

type SlotInfo struct {
	Package        string
	Name           string
	Path           string
	DeviceDir      string
	InUse          bool
	LockPID        int
	Files          []string
	PreferencesPBs []string
}

func ListSlots(env EnvInfo) []SlotInfo {
	dataRoot := filepath.Join(env.StateDir, "cache", "data")
	pkgs, err := os.ReadDir(dataRoot)
	if err != nil {
		return nil
	}

	var out []SlotInfo
	for _, pkgEntry := range pkgs {
		if !pkgEntry.IsDir() {
			continue
		}
		pkgDir := filepath.Join(dataRoot, pkgEntry.Name())
		slots, err := os.ReadDir(pkgDir)
		if err != nil {
			continue
		}
		for _, slotEntry := range slots {
			name := slotEntry.Name()
			if !slotEntry.IsDir() || strings.HasSuffix(name, ".device") {
				continue
			}
			slotPath := filepath.Join(pkgDir, name)
			deviceDir := filepath.Join(pkgDir, name+".device")
			if fi, err := os.Stat(deviceDir); err != nil || !fi.IsDir() {
				deviceDir = ""
			}
			files, pbs := listSlotContents(slotPath)
			inUse, owner := slotLockState(slotPath)
			out = append(out, SlotInfo{
				Package:        pkgEntry.Name(),
				Name:           name,
				Path:           slotPath,
				DeviceDir:      deviceDir,
				InUse:          inUse,
				LockPID:        owner,
				Files:          files,
				PreferencesPBs: pbs,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Package != out[j].Package {
			return out[i].Package < out[j].Package
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func IsSlotLocked(slotPath string) bool {
	locked, _ := slotLockState(slotPath)
	return locked
}

func (slot SlotInfo) HeldBy(pid int) bool {
	if pid <= 0 {
		return false
	}
	_, owner := slotLockState(slot.Path)
	return owner == pid
}

func DeleteSlot(slot SlotInfo) error {
	if slot.Path == "" {
		return fmt.Errorf("槽路径为空")
	}
	if IsSlotLocked(slot.Path) {
		return fmt.Errorf("数据槽 %s/%s 正在被运行中的实例占用，请先停止实例", slot.Package, slot.Name)
	}
	if err := os.RemoveAll(slot.Path); err != nil {
		return fmt.Errorf("删除槽目录失败: %w", err)
	}
	if slot.DeviceDir != "" {
		_ = os.RemoveAll(slot.DeviceDir)
	}
	return nil
}

func listSlotContents(root string) ([]string, []string) {
	var files, pbs []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || rel == "." || rel == ".lock" {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		files = append(files, rel)
		if strings.HasPrefix(rel, "files/datastore/") && strings.HasSuffix(rel, ".preferences_pb") {
			pbs = append(pbs, rel)
		}
		if len(files) >= 200 {
			return filepath.SkipAll
		}
		return nil
	})
	sort.Strings(files)
	sort.Strings(pbs)
	return files, pbs
}

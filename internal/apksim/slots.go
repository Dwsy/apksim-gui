package apksim

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type SlotInfo struct {
	Package        string
	Name           string
	Path           string
	DeviceDir      string
	InUse          bool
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
			out = append(out, SlotInfo{
				Package:        pkgEntry.Name(),
				Name:           name,
				Path:           slotPath,
				DeviceDir:      deviceDir,
				InUse:          IsSlotLocked(slotPath),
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

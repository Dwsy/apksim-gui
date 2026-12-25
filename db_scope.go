package main

import (
	"path/filepath"
	"strings"

	"github.com/dengwenyu/apksim-gui/internal/apksim"
)

// A live DB scope is established by the engine's actual fcntl data-slot lock,
// not by an APK filename, a slot prefix, or a guessed default data directory.
type instanceDBTarget struct {
	PID                 int
	Package, Slot, Path string
}

func (t instanceDBTarget) owns(db apksim.DatabaseInfo) bool {
	if t.PID == 0 {
		return true
	}
	if t.Path == "" || db.Package != t.Package || db.Slot != t.Slot {
		return false
	}
	rel, err := filepath.Rel(t.Path, db.Path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (t instanceDBTarget) held() bool {
	return t.Path != "" && (apksim.SlotInfo{Path: t.Path}).HeldBy(t.PID)
}

func (s *appState) setDatabaseTarget(target instanceDBTarget) {
	if s.dbTarget.GetUntracked() == target {
		return
	}
	s.dbTarget.Set(target)
	s.dbSearch.Set("")
	s.selectDatabase("")
}

func (s *appState) syncInstanceDatabase() {
	if s.section.GetUntracked() != navInstances || s.instanceTab.GetUntracked() != "db" {
		target := s.dbTarget.GetUntracked()
		if target.PID != 0 && (target.PID != s.selectedPID.GetUntracked() || (target.Path != "" && !target.held())) {
			s.setDatabaseTarget(instanceDBTarget{})
		}
		return
	}
	inst := s.selectedInstanceUntracked()
	if inst == nil {
		s.setDatabaseTarget(instanceDBTarget{})
		return
	}
	target := instanceDBTarget{PID: inst.PID}
	// Verify the established lock each poll. Discover candidates from the
	// actual slot list (refreshed on entry, selection, or explicit rescan).
	for _, slot := range s.slots.GetUntracked() {
		if !slot.HeldBy(inst.PID) {
			continue
		}
		if target.Path != "" || (inst.Package != "" && slot.Package != inst.Package) {
			target = instanceDBTarget{PID: inst.PID}
			break
		}
		target.Package, target.Slot, target.Path = slot.Package, slot.Name, slot.Path
	}
	s.setDatabaseTarget(target)
	if target.Path == "" {
		return
	}
	if s.databasePathAllowed(s.selectedDB.GetUntracked()) {
		return
	}
	s.selectDatabase("")
	for _, db := range s.databases.GetUntracked() {
		if target.owns(db) {
			s.selectDatabase(db.Path)
			return
		}
	}
}

func (s *appState) databasePathAllowed(path string) bool {
	if path == "" {
		return false
	}
	target := s.dbTarget.GetUntracked()
	if target.PID == 0 {
		return true
	}
	if s.selectedPID.GetUntracked() != target.PID || !target.held() {
		return false
	}
	for _, db := range s.databases.GetUntracked() {
		if db.Path == path && target.owns(db) {
			return true
		}
	}
	return false
}

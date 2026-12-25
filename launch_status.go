package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dengwenyu/apksim-gui/internal/apksim"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	launchAttemptsStorageKey = "launch_attempts"
	maxLaunchRecords         = 30
	launchStarting           = "starting"
	launchReady              = "ready"
	launchFailed             = "failed"
	launchTimedOut           = "timeout"
)

type launchAttempt struct {
	ID                   uint64
	PID                  int
	ClientPID            int
	APK                  string
	SlotPrefix           string
	StartedAt            time.Time
	Status               string
	NeedAdb, NeedControl bool
	Dismissed            bool
	Steps                []pipelineStep
}

func loadLaunchAttempts(cx *core.Scope) ([]launchAttempt, uint64) {
	var records []launchAttempt
	if raw, ok := cx.Storage().GetItem(launchAttemptsStorageKey); ok {
		_ = json.Unmarshal([]byte(raw), &records)
	}
	var seq uint64
	for _, record := range records {
		if record.ID > seq {
			seq = record.ID
		}
	}
	return records, seq
}

func (a launchAttempt) portsReady(obs apksim.StartupObservation) bool {
	return (!a.NeedAdb || obs.AdbPort > 0) && (!a.NeedControl || obs.ControlPort > 0)
}

func (a launchAttempt) withStep(i int, state uint8, detail, err string) launchAttempt {
	a.Steps = append([]pipelineStep(nil), a.Steps...)
	a.Steps[i].State = state
	a.Steps[i].Detail = detail
	a.Steps[i].Error = err
	return a
}

func (a launchAttempt) fail(status string, index int, detail, err string) launchAttempt {
	a = a.withStep(index, stepFailed, detail, err)
	a.Status = status
	for i, step := range a.Steps {
		if step.State == stepReady || step.State == stepRunning {
			a = a.withStep(i, stepSkipped, "", "")
		}
	}
	return a
}

func (s *appState) saveLaunchAttempt(a launchAttempt) {
	records := append([]launchAttempt(nil), s.launchAttempts.GetUntracked()...)
	found := false
	for i := range records {
		if records[i].ID == a.ID {
			records[i] = a
			found = true
			break
		}
	}
	if !found {
		records = append([]launchAttempt{a}, records...)
	}
	kept := make([]launchAttempt, 0, len(records))
	completed := make([]launchAttempt, 0, maxLaunchRecords)
	for _, record := range records {
		if record.Status == launchStarting {
			kept = append(kept, record)
		} else if len(completed) < maxLaunchRecords {
			kept = append(kept, record)
			completed = append(completed, record)
		}
	}
	s.launchAttempts.Set(kept)
	if a.Status != launchStarting {
		if raw, err := json.Marshal(completed); err == nil {
			_ = s.cx.Storage().SetItem(launchAttemptsStorageKey, string(raw))
		}
	}
}

func launchAttemptByID(records []launchAttempt, id uint64) *launchAttempt {
	if id != 0 {
		for _, record := range records {
			if record.ID == id {
				return &record
			}
		}
	}
	return nil
}

func (s *appState) dismissLaunch(id uint64) {
	if a := launchAttemptByID(s.launchAttempts.GetUntracked(), id); a != nil {
		a.Dismissed = true
		s.saveLaunchAttempt(*a)
	}
}

func (s *appState) instanceLaunchAttempt(it apksim.Instance) *launchAttempt {
	records := s.launchAttempts.Get()
	a := launchAttemptByID(records, s.liveLaunches[it.PID])
	if a == nil || a.Dismissed || a.Status == launchReady {
		return nil
	}
	if a.Status == launchTimedOut && it.FirstFrame && a.portsReady(apksim.StartupObservation{AdbPort: it.AdbPort, ControlPort: it.ControlPort}) {
		return nil
	}
	return a
}

func (s *appState) formLaunchAttempt() *launchAttempt {
	a := launchAttemptByID(s.launchAttempts.Get(), s.formLaunchID.Get())
	if a == nil || a.PID != 0 || a.Dismissed || a.Status != launchFailed {
		return nil
	}
	if a.APK != strings.TrimSpace(s.apkPath.Get()) || a.SlotPrefix != strings.TrimSpace(s.dataSlots.Get()) {
		return nil
	}
	return a
}

func (s *appState) focusLaunchedInstance(instances []apksim.Instance) {
	if s.focusLaunchID == 0 {
		return
	}
	if s.section.GetUntracked() != navInstances || s.launchSheetOpen.GetUntracked() {
		s.focusLaunchID = 0
		return
	}
	a := launchAttemptByID(s.launchAttempts.GetUntracked(), s.focusLaunchID)
	if a == nil || s.liveLaunches[a.PID] != a.ID {
		s.focusLaunchID = 0
		return
	}
	for _, it := range instances {
		if it.PID != a.PID {
			continue
		}
		s.focusLaunchID = 0
		s.selectedHistoryKey.Set("")
		s.selectedPID.Set(it.PID)
		s.ensureLogcatForSelected()
		return
	}
}

func (s *appState) startOne(opts apksim.LaunchOptions) {
	s.startOneWithin(opts, 45*time.Second)
}

func (s *appState) startOneWithin(opts apksim.LaunchOptions, startupWait time.Duration) {
	s.launchSeq++
	id := s.launchSeq
	s.focusLaunchID = 0
	s.formLaunchID.Set(0)
	a := launchAttempt{
		ID: id, APK: strings.TrimSpace(opts.APK), SlotPrefix: strings.TrimSpace(opts.DataSlots),
		StartedAt: time.Now(), Status: launchStarting,
		NeedAdb:     apksim.NormalizeEngine(opts.Engine) == apksim.EngineApksim && opts.AdbMode != "" && opts.AdbMode != "off",
		NeedControl: opts.ControlMode != "" && opts.ControlMode != "off",
		Steps: []pipelineStep{
			{Title: "数据槽配置", State: stepReady},
			{Title: "启动进程", State: stepReady},
			{Title: "首帧就绪", State: stepReady},
			{Title: "adb / control 就绪", State: stepReady},
		},
	}
	if s.launchSheetOpen.GetUntracked() {
		s.formLaunchID.Set(id)
	}
	if _, err := opts.BuildArgs(); err != nil {
		index := 1
		if a.SlotPrefix != "" && !apksim.IsValidSlotPrefix(a.SlotPrefix) {
			index = 0
		}
		a = a.fail(launchFailed, index, "启动参数无效", err.Error())
		s.saveLaunchAttempt(a)
		s.showNotice(ui.ToastError, s.t("启动失败"), err.Error())
		return
	}
	slotName := a.SlotPrefix + "-N"
	if a.SlotPrefix == "" {
		slotName = "default / instance-N"
	}
	a = a.withStep(0, stepDone, slotName, "")
	a = a.withStep(1, stepRunning, "正在启动 apksim 子进程", "")
	s.saveLaunchAttempt(a)

	var mu sync.Mutex
	var tail []string
	var runtimePID atomic.Int64
	startedAt, apk := a.StartedAt, a.APK
	mp, err := s.procs.Start(s.env, opts, func(line string) {
		s.appendLogSource(apksim.LogSourceProcess, line)
		if runtimePID.Load() == 0 {
			pid := apksim.AnnouncedRuntimePID(s.env, line, apk, startedAt)
			if pid > 0 && runtimePID.CompareAndSwap(0, int64(pid)) {
				s.cx.Post(func() {
					s.bindRuntimePID(id, pid)
				})
			}
		}
		if line = strings.TrimSpace(line); line == "" {
			return
		}
		if chars := []rune(line); len(chars) > 500 {
			line = string(chars[:500])
		}
		mu.Lock()
		tail = append(tail, line)
		if len(tail) > 4 {
			tail = tail[len(tail)-4:]
		}
		mu.Unlock()
	}, func(pid int, waitErr error) {
		mu.Lock()
		lastLines := strings.Join(tail, "\n")
		mu.Unlock()
		s.cx.Post(func() {
			s.finishExitedLaunch(id, pid, waitErr, lastLines)
			s.refresh()
		})
	})
	if err != nil {
		a = a.fail(launchFailed, 1, "启动失败", err.Error())
		s.saveLaunchAttempt(a)
		s.showNotice(ui.ToastError, s.t("启动失败"), err.Error())
		return
	}
	a.PID = mp.PID
	a.ClientPID = mp.PID
	a = a.withStep(1, stepDone, fmt.Sprintf("PID %d", mp.PID), "")
	a = a.withStep(2, stepRunning, "等待首帧标记文件", "")
	if a.NeedAdb || a.NeedControl {
		a = a.withStep(3, stepRunning, "等待端口写入", "")
	} else {
		a = a.withStep(3, stepSkipped, "启动参数未启用端口", "")
	}
	s.liveLaunches[mp.PID] = id
	s.saveLaunchAttempt(a)
	s.launchSheetOpen.Set(false)
	s.formLaunchID.Set(0)
	s.setSection(navInstances)
	s.setInstanceTab("live")
	s.focusLaunchID = id
	s.showNotice(ui.ToastInfo, s.t("正在启动实例"), filepath.Base(a.APK))
	s.refresh()
	go s.pollStartup(id, mp, a, startupWait, &runtimePID)
}

func (s *appState) bindRuntimePID(id uint64, pid int) {
	a := launchAttemptByID(s.launchAttempts.GetUntracked(), id)
	if a == nil || a.PID == pid || s.liveLaunches[a.PID] != id {
		return
	}
	if owner := s.liveLaunches[pid]; owner != 0 && owner != id {
		return
	}
	delete(s.liveLaunches, a.PID)
	a.PID = pid
	s.liveLaunches[pid] = id
	*a = a.withStep(1, stepDone, fmt.Sprintf("PID %d", pid), "")
	s.saveLaunchAttempt(*a)
	s.refresh()
}

func (s *appState) finishExitedLaunch(id uint64, clientPID int, waitErr error, lastLines string) {
	a := launchAttemptByID(s.launchAttempts.GetUntracked(), id)
	if a == nil {
		for pid, owner := range s.liveLaunches {
			if owner == id {
				delete(s.liveLaunches, pid)
			}
		}
		return
	}
	if a.ClientPID != clientPID || s.liveLaunches[a.PID] != id {
		return
	}
	pid := a.PID
	delete(s.liveLaunches, pid)
	if s.focusLaunchID == id {
		s.focusLaunchID = 0
	}
	if a.Status == launchStarting {
		reason := s.t("实例尚未就绪便已退出")
		if waitErr != nil {
			reason += ": " + waitErr.Error()
		}
		if lastLines != "" {
			reason += "\n" + lastLines
		}
		i := 2
		if a.Steps[2].State == stepDone {
			i = 3
		}
		*a = a.fail(launchFailed, i, "启动失败", reason)
		s.saveLaunchAttempt(*a)
		s.showNotice(ui.ToastWarning, s.t("启动失败"), fmt.Sprintf("PID %d · %s", pid, s.t("请查看启动记录")))
		return
	}
	if waitErr != nil {
		s.showNotice(ui.ToastWarning, s.tf("实例 %d 已退出", pid), waitErr.Error())
	}
}

func (s *appState) pollStartup(id uint64, mp *apksim.ManagedProcess, initial launchAttempt, startupWait time.Duration, runtimePID *atomic.Int64) {
	deadline := time.Now().Add(startupWait)
	var previous apksim.StartupObservation
	previousPID := mp.PID
	for s.procs.Owns(mp) {
		pid := mp.PID
		if actual := runtimePID.Load(); actual > 0 {
			pid = int(actual)
		}
		obs := apksim.ReadStartupObservation(s.env, pid, initial.StartedAt)
		ready := obs.FirstFrame && initial.portsReady(obs)
		timedOut := !ready && time.Now().After(deadline)
		if obs != previous || pid != previousPID || ready || timedOut {
			s.cx.Post(func() {
				if !s.procs.Owns(mp) {
					return
				}
				if pid != mp.PID {
					s.bindRuntimePID(id, pid)
				}
				a := launchAttemptByID(s.launchAttempts.GetUntracked(), id)
				if a == nil || a.Status != launchStarting || a.PID != pid || s.liveLaunches[pid] != id {
					return
				}
				if obs.FirstFrame {
					*a = a.withStep(2, stepDone, "首帧已就绪", "")
				}
				if a.portsReady(obs) && (a.NeedAdb || a.NeedControl) {
					*a = a.withStep(3, stepDone, fmt.Sprintf("adb:%d control:%d", obs.AdbPort, obs.ControlPort), "")
				}
				switch {
				case ready:
					a.Status = launchReady
				case timedOut:
					if !obs.FirstFrame {
						*a = a.withStep(2, stepFailed, "首帧等待超时", startupWait.String()+" · "+s.t("请检查 logcat 或 --timeout / 兼容性报告"))
					}
					if !a.portsReady(obs) {
						*a = a.withStep(3, stepFailed, "端口等待超时", fmt.Sprintf("%s · adb:%d control:%d", startupWait, obs.AdbPort, obs.ControlPort))
					}
					a.Status = launchTimedOut
					s.showNotice(ui.ToastWarning, s.t("启动等待超时"), fmt.Sprintf("PID %d · %s", pid, s.t("请查看启动记录")))
				}
				s.saveLaunchAttempt(*a)
				s.refresh()
			})
		}
		if ready || timedOut {
			return
		}
		previous = obs
		previousPID = pid
		time.Sleep(500 * time.Millisecond)
	}
}

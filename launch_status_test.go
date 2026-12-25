package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dengwenyu/apksim-gui/internal/apksim"
	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestRealLaunchAttemptIsolation(t *testing.T) {
	if os.Getenv("APKSIM_E2E") != "1" {
		t.Skip("set APKSIM_E2E=1 to exercise two real simulator processes")
	}
	env := apksim.DiscoverEnv()
	apk := os.Getenv("APKSIM_E2E_APK")
	if apk == "" {
		version := strings.Fields(env.Version)
		if len(version) < 2 {
			t.Fatal("apksim version unavailable")
		}
		apk = filepath.Join(env.StateDir, "testapp-"+version[1]+".apk")
	}
	if _, err := os.Stat(apk); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APKSIM_HOME", t.TempDir())
	t.Setenv("APKSIM_NO_TRAIN", "1")
	t.Setenv("APKSIM_STANDBY", "0")
	var s *appState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		_ = workspaceui.Apply(cx)
		s = newAppState(cx)
		return renderApp(cx, s)
	}, nsgotest.Size(1440, 900))
	defer func() {
		deadline := time.Now().Add(25 * time.Second)
		stopped := map[int]bool{}
		for len(s.procs.ManagedPIDs()) > 0 && time.Now().Before(deadline) {
			for _, it := range apksim.ListInstances(s.env) {
				if it.ControlPort > 0 && !stopped[it.PID] {
					_, err := apksim.SendControl(it.ControlPort, "quit", 2*time.Second)
					if err == nil {
						stopped[it.PID] = true
					}
				}
			}
			time.Sleep(200 * time.Millisecond)
		}
		if len(s.procs.ManagedPIDs()) > 0 {
			t.Error("isolated sample processes did not finish via control quit")
		}
	}()
	opts := apksim.DefaultLaunchOptions()
	opts.APK = apk
	opts.AdbMode = "off"
	opts.WindowMode = "headless"
	opts.NoNetwork = true
	opts.Owner = "apksim-gui-startup-e2e"
	opts.DataSlots = "alpha"
	s.startOne(opts)
	firstID := s.launchSeq
	first := launchAttemptByID(s.launchAttempts.GetUntracked(), firstID)
	if first == nil || first.PID == 0 {
		t.Fatalf("first launch did not start: %+v", first)
	}
	opts.DataSlots = "beta"
	s.startOne(opts)
	secondID := s.launchSeq
	second := launchAttemptByID(s.launchAttempts.GetUntracked(), secondID)
	if second == nil || second.PID == 0 || first.PID == second.PID {
		t.Fatalf("second launch did not start independently: %+v", second)
	}
	t.Logf("started isolated pids %d, %d", first.PID, second.PID)
	app.WaitUntil(45*time.Second, func() bool {
		if launchAttemptByID(s.launchAttempts.GetUntracked(), firstID).Status != launchReady ||
			launchAttemptByID(s.launchAttempts.GetUntracked(), secondID).Status != launchReady {
			return false
		}
		// Launch probes and the instance-list poll are independent. Do not
		// interact with the ready-state UI until its observed snapshot is ready.
		seen := 0
		for _, it := range s.instances.GetUntracked() {
			if (it.PID == first.PID || it.PID == second.PID) && it.FirstFrame {
				seen++
			}
		}
		return seen == 2
	})
	s.selectInstancePID(first.PID)
	s.setInstanceTab("overview")
	app.WaitForGone("id:launch-attempt-strip", 5*time.Second)
	// The actual launch form rejects the same numeric prefix reported by the user.
	app.Press("id:content-header >> role:button 导入 APK")
	s.apkPath.Set(apk)
	s.dataSlots.Set("2000")
	app.WaitFor("text:槽前缀: 2000-N", 3*time.Second)
	app.Settle()
	app.Press("role:button 启动实例")
	app.WaitUntil(3*time.Second, func() bool { return s.launchSeq > secondID })
	failedID := s.launchSeq
	failed := launchAttemptByID(s.launchAttempts.GetUntracked(), failedID)
	if failed == nil || failed.PID != 0 || failed.Status != launchFailed || !strings.Contains(failed.Steps[0].Error, `"2000" 无效`) {
		t.Fatalf("invalid slot not recorded: %+v", failed)
	}
	if len(s.procs.ManagedPIDs()) != 2 {
		t.Fatal("invalid prefix spawned an extra process")
	}
	app.WaitFor("id:launch-attempt-strip", 5*time.Second)
	app.Screenshot("startup-failure")
	app.Press("role:button 关闭启动提示")
	app.WaitForGone("id:launch-attempt-strip", 3*time.Second)
	app.Press("role:button 启动记录")
	app.WaitFor("role:button 关闭启动记录", 5*time.Second)
	app.WaitFor("text:数据槽配置: 数据槽前缀", 3*time.Second)
	app.Screenshot("startup-history")
	app.Press("role:button 关闭启动记录")
	app.Press("role:button 返回")
	for _, pid := range []int{first.PID, second.PID, first.PID} {
		s.selectInstancePID(pid)
		app.WaitForGone("id:launch-attempt-strip", 3*time.Second)
		if cur := s.selectedInstanceUntracked(); cur == nil || cur.PID != pid || !cur.FirstFrame {
			t.Fatalf("wrong or unready instance selected: %+v", cur)
		}
		if visible := s.instanceLaunchAttempt(*s.selectedInstanceUntracked()); visible != nil {
			t.Fatalf("unrelated pipeline shown on ready PID %d: %+v", pid, visible)
		}
	}
	time.Sleep(time.Second)
	app.WaitUntil(3*time.Second, func() bool { return s.selectedPID.GetUntracked() == first.PID })
	app.Screenshot("startup-ready-no-strip")
	saved, _ := loadLaunchAttempts(s.cx)
	if record := launchAttemptByID(saved, failedID); record == nil || !record.Dismissed || record.Steps[0].Error != failed.Steps[0].Error {
		t.Fatalf("dismissed error not preserved: %+v", record)
	}
	t.Log("both ready instances remained clear; numeric prefix error dismisses and persists; selection stable")

	opts.APK = filepath.Join(s.env.StateDir, "absent.apk")
	opts.DataSlots = "failure"
	s.startOne(opts)
	exitID := s.launchSeq
	app.WaitUntil(15*time.Second, func() bool {
		record := launchAttemptByID(s.launchAttempts.GetUntracked(), exitID)
		return record != nil && record.Status == launchFailed
	})
	if record := launchAttemptByID(s.launchAttempts.GetUntracked(), exitID); record.Steps[2].Error == "" {
		t.Fatalf("early process exit missing diagnostic: %+v", record)
	}
	t.Log("real early engine exit preserved in launch history")
	opts.APK = apk
	opts.DataSlots = "retry"
	s.startOne(opts)
	retryID := s.launchSeq
	s.selectInstancePID(first.PID)
	app.WaitUntil(45*time.Second, func() bool {
		return launchAttemptByID(s.launchAttempts.GetUntracked(), retryID).Status == launchReady
	})
	app.WaitForGone("id:launch-attempt-strip", 3*time.Second)
	if old := launchAttemptByID(s.launchAttempts.GetUntracked(), failedID); old.Status != launchFailed || !old.Dismissed {
		t.Fatalf("retry modified previous failed launch: %+v", old)
	}
	if s.selectedPID.GetUntracked() != first.PID {
		t.Fatal("retry stole the manually selected ready instance")
	}
	t.Log("successful retry did not inherit earlier failure or steal the selection")

	opts.DataSlots = "slow"
	s.startOneWithin(opts, 0)
	timeoutID := s.launchSeq
	app.WaitUntil(5*time.Second, func() bool {
		return launchAttemptByID(s.launchAttempts.GetUntracked(), timeoutID).Status == launchTimedOut
	})
	record := launchAttemptByID(s.launchAttempts.GetUntracked(), timeoutID)
	if record.Steps[2].State != stepFailed {
		t.Fatalf("real startup timed out without a first-frame failure: %+v", record)
	}
	var late *apksim.Instance
	app.WaitUntil(45*time.Second, func() bool {
		for _, it := range s.instances.GetUntracked() {
			if it.PID == record.PID && it.FirstFrame && it.ControlPort > 0 {
				late = &it
				return true
			}
		}
		return false
	})
	s.selectInstancePID(late.PID)
	app.WaitForGone("id:launch-attempt-strip", 3*time.Second)
	if s.instanceLaunchAttempt(*late) != nil {
		t.Fatal("late-ready instance still displays its timeout")
	}
	if launchAttemptByID(s.launchAttempts.GetUntracked(), timeoutID).Status != launchTimedOut {
		t.Fatal("actual timeout record was erased")
	}
	t.Log("shortened real startup deadline timed out; later actual readiness cleared the strip while history retained the timeout")

	t.Setenv("TMPDIR", "/tmp")
	t.Setenv("APKSIM_STANDBY", "1")
	t.Setenv("APKSIM_STANDBY_REFILL", "0")
	client := filepath.Join(s.env.ApksimDir, "work", "runtime", "apksim-client")
	socketOut, err := exec.Command(client, "sock", s.env.ApksimDir+":"+s.env.StateDir, "n", "1").Output()
	if err != nil {
		t.Fatal(err)
	}
	socket := strings.TrimSpace(string(socketOut))
	if out, err := exec.Command(s.env.ApksimPath, "--spawn-standby", "n", "1").CombinedOutput(); err != nil {
		t.Fatalf("isolated standby: %v %s", err, out)
	}
	defer func() {
		if _, err := os.Stat(socket + ".pid"); err == nil {
			cmd := exec.Command(s.env.ApksimPath, "--stop-standbys")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("stop isolated standby: %v %s", err, out)
			}
		}
	}()
	app.WaitUntil(25*time.Second, func() bool {
		fi, err := os.Stat(socket)
		return err == nil && fi.Mode()&os.ModeSocket != 0
	})
	opts.DataSlots = "warm"
	s.startOne(opts)
	warmID := s.launchSeq
	app.WaitUntil(30*time.Second, func() bool {
		a := launchAttemptByID(s.launchAttempts.GetUntracked(), warmID)
		return a != nil && a.Status == launchReady
	})
	warm := launchAttemptByID(s.launchAttempts.GetUntracked(), warmID)
	if warm.ClientPID == warm.PID {
		t.Fatalf("warm launch was not associated with a different real JVM PID: %+v", warm)
	}
	app.WaitUntil(10*time.Second, func() bool {
		it := s.selectedInstanceUntracked()
		return it != nil && it.PID == warm.PID && it.FirstFrame && it.ControlPort > 0
	})
	app.WaitForGone("id:launch-attempt-strip", 3*time.Second)
	t.Logf("native warm handoff associated launcher PID %d with actual JVM PID %d; real frame ready", warm.ClientPID, warm.PID)
}

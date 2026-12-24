package apksim

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRealApksimE2E(t *testing.T) {
	if os.Getenv("APKSIM_E2E") != "1" {
		t.Skip("set APKSIM_E2E=1 to run real apksim E2E test")
	}

	env := DiscoverEnv()
	if env.ApksimPath == "" {
		t.Fatal("apksim not found")
	}
	if !strings.Contains(env.Version, "0.104.0") {
		t.Logf("apksim version: %s", env.Version)
	}
	t.Logf("env: bin=%s adb=%s scripts=%s state=%s aot=%v", env.ApksimPath, env.AdbPath, env.ScriptsDir, env.StateDir, env.HasAOTCache)

	testAPK := filepath.Join(env.StateDir, "testapp-0.104.0.apk")
	if _, err := os.Stat(testAPK); err != nil {
		t.Fatalf("missing testapp APK: %v", err)
	}

	// 1. Real compat --json check on testapp
	report, err := RunCompat(context.Background(), env, testAPK)
	if err != nil {
		t.Fatalf("RunCompat(testapp) failed: %v", err)
	}
	if report.Package == "" || len(report.Findings) == 0 {
		t.Fatalf("unexpected compat report: %+v", report)
	}
	t.Logf("testapp compat: pkg=%s minSDK=%d targetSDK=%d abis=%v findings=%d libs=%d",
		report.Package, report.MinSDK, report.TargetSDK, report.ABIs, len(report.Findings), len(report.Libraries))

	// 2. Real compat --json check on cabinet APK if present
	cabinetAPK := "/Users/dengwenyu/Dev/code/company/bw-platform-worktrees/dynts-host-boundary-governance-20261216/intelligent-platform-ui-cabinet/app/build/outputs/apk/appDev/debug/Dev_V1.1.2_beta.apk"
	if _, err := os.Stat(cabinetAPK); err == nil {
		cabReport, err := RunCompat(context.Background(), env, cabinetAPK)
		if err != nil {
			t.Fatalf("RunCompat(cabinet) failed: %v", err)
		}
		t.Logf("cabinet compat: pkg=%s minSDK=%d targetSDK=%d abis=%v findings=%d libs=%d",
			cabReport.Package, cabReport.MinSDK, cabReport.TargetSDK, cabReport.ABIs, len(cabReport.Findings), len(cabReport.Libraries))
	}

	// 3. Real launch -> wait first-frame & control.port -> ping/activity/shot -> StopInstance
	pm := NewProcessManager()
	defer pm.ShutdownAll()

	opts := DefaultLaunchOptions()
	opts.APK = testAPK
	opts.WindowMode = "headless"
	opts.AdbMode = "auto"
	opts.ControlMode = "auto"
	opts.DataSlots = "e2etest"
	opts.Owner = "apksim-gui-e2e"

	exited := make(chan error, 1)
	var logs []string
	mp, err := pm.Start(env, opts, func(line string) {
		if len(logs) < 20 {
			logs = append(logs, line)
		}
	}, func(pid int, waitErr error) {
		exited <- waitErr
	})
	if err != nil {
		t.Fatalf("ProcessManager.Start failed: %v", err)
	}
	t.Logf("started pid=%d", mp.PID)

	var inst *Instance
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		for _, it := range ListInstances(env) {
			if it.PID == mp.PID && it.ControlPort > 0 && it.FirstFrame {
				c := it
				inst = &c
				break
			}
		}
		if inst != nil {
			break
		}
		select {
		case werr := <-exited:
			t.Fatalf("apksim exited early (%v); logs=%v", werr, logs)
		default:
		}
		time.Sleep(500 * time.Millisecond)
	}
	if inst == nil {
		t.Fatalf("timed out waiting for first-frame and control port; logs=%v", logs)
	}
	t.Logf("instance ready: pid=%d ctrl=%d adb=%d serial=%s device=%s owner=%s firstFrame=%v",
		inst.PID, inst.ControlPort, inst.AdbPort, inst.AdbSerial, inst.Device, inst.Owner, inst.FirstFrame)

	pingReply, err := SendControl(inst.ControlPort, "ping", 5*time.Second)
	if err != nil {
		t.Fatalf("control ping failed: %v", err)
	}
	t.Logf("control ping -> %s", pingReply)

	actReply, err := SendControl(inst.ControlPort, "activity", 5*time.Second)
	if err != nil {
		t.Fatalf("control activity failed: %v", err)
	}
	t.Logf("control activity -> %s", actReply)

	shotPath := ControlShotPath(env, inst.PID)
	defer os.Remove(shotPath)
	shotReply, err := ControlShot(inst.ControlPort, shotPath)
	if err != nil {
		t.Fatalf("control shot failed: %v", err)
	}
	fi, err := os.Stat(shotPath)
	if err != nil || fi.Size() == 0 {
		t.Fatalf("shot file missing or empty (%s): %v", shotPath, err)
	}
	t.Logf("control shot -> %s (%d bytes)", shotReply, fi.Size())

	stopMsg, err := StopInstance(env, *inst)
	if err != nil {
		t.Fatalf("StopInstance failed: %v", err)
	}
	t.Logf("stop -> %s", stopMsg)

	select {
	case werr := <-exited:
		t.Logf("process exited cleanly: err=%v", werr)
	case <-time.After(15 * time.Second):
		t.Fatalf("process did not exit within 15s after StopInstance")
	}

	// Clean up temporary e2etest-* slot
	for _, sl := range ListSlots(env) {
		if sl.Package == report.Package && strings.HasPrefix(sl.Name, "e2etest-") {
			if err := DeleteSlot(sl); err != nil {
				t.Logf("warn: cleanup slot %s/%s failed: %v", sl.Package, sl.Name, err)
			} else {
				t.Logf("cleaned slot %s/%s", sl.Package, sl.Name)
			}
		}
	}
}

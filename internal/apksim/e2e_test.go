package apksim

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	testAPK := os.Getenv("APKSIM_E2E_APK")
	if testAPK == "" {
		version := strings.Fields(env.Version)
		if len(version) < 2 {
			t.Fatalf("unknown version %q; set APKSIM_E2E_APK", env.Version)
		}
		testAPK = filepath.Join(env.StateDir, "testapp-"+version[1]+".apk")
	}
	if _, err := os.Stat(testAPK); err != nil {
		t.Fatalf("example APK missing; set APKSIM_E2E_APK: %v", err)
	}
	t.Setenv("APKSIM_HOME", t.TempDir())
	t.Setenv("APKSIM_NO_TRAIN", "1")
	t.Setenv("APKSIM_STANDBY", "0")
	env = DiscoverEnv()
	t.Logf("isolated %s with %s", env.Version, filepath.Base(testAPK))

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

	pm := NewProcessManager()
	defer pm.ShutdownAll()

	opts := DefaultLaunchOptions()
	opts.APK = testAPK
	opts.WindowMode = "headless"
	opts.AdbMode = "off"
	opts.NoNetwork = true
	opts.ControlMode = "auto"
	opts.DataSlots = "e2etest"
	opts.Owner = "apksim-gui-e2e"

	exited := make(chan error, 1)
	var logs []string
	var mu sync.Mutex
	logSnapshot := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), logs...)
	}
	mp, err := pm.Start(env, opts, func(line string) {
		mu.Lock()
		defer mu.Unlock()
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
			t.Fatalf("apksim exited early (%v); logs=%v", werr, logSnapshot())
		default:
		}
		time.Sleep(500 * time.Millisecond)
	}
	if inst == nil {
		t.Fatalf("timed out waiting for first-frame and control port; logs=%v", logSnapshot())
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

	list, err := ListNativeSkins(t.Context(), env)
	if err != nil || len(list) == 0 {
		t.Fatalf("native skin list: %v (%d)", err, len(list))
	}
	var skin NativeSkin
	for _, item := range list {
		if item.Name == "galaxy-s25" {
			skin = item
			break
		}
	}
	if skin.Name == "" {
		t.Fatalf("installed original Galaxy S25 skin missing: %+v", list)
	}
	applySkin := func(name string) SkinLayout {
		t.Helper()
		if reply, err := SendControl(inst.ControlPort, "skin "+name, 8*time.Second); err != nil || strings.Contains(reply, "error") {
			t.Fatalf("skin %s: %s %v", name, reply, err)
		}
		raw, err := SendControl(inst.ControlPort, "skin", 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		layout, err := ParseSkinLayout(raw)
		if err != nil || layout.Name != name {
			t.Fatalf("skin readback %s: %v", raw, err)
		}
		t.Logf("actual skin: %s", raw)
		return layout
	}
	l := applySkin(skin.Name)
	exported, err := ExportNativeSkin(t.Context(), env, l.Name)
	if err != nil {
		t.Fatal(err)
	}
	v, err := exported.Visual(l)
	if err != nil || len(v.Frame) == 0 {
		t.Fatalf("native frame: %v", err)
	}
	skinShot := filepath.Join("/tmp", fmt.Sprintf("apksim-skin-e2e-%d.png", inst.PID))
	defer os.Remove(skinShot)
	if reply, err := SendControl(inst.ControlPort, "shot --skin "+skinShot, 8*time.Second); err != nil || strings.Contains(reply, "error") {
		t.Fatalf("native skin screenshot %s %v", reply, err)
	}
	f, err := os.Open(skinShot)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(f)
	f.Close()
	if err != nil || cfg.Width != l.OuterW || cfg.Height != l.OuterH {
		t.Fatalf("skin screenshot geometry %dx%d vs %dx%d: %v", cfg.Width, cfg.Height, l.OuterW, l.OuterH, err)
	}
	if reply, err := SendControl(inst.ControlPort, "rotate left", 8*time.Second); err != nil || strings.Contains(reply, "error") {
		t.Fatalf("rotate: %s %v", reply, err)
	}
	raw, err := SendControl(inst.ControlPort, "skin", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	turned, err := ParseSkinLayout(raw)
	if err != nil || turned.Quarter == l.Quarter {
		t.Fatalf("rotated skin: %s %v", raw, err)
	}
	if _, err := exported.Visual(turned); err != nil {
		t.Fatal(err)
	}
	fold := applySkin("galaxy-z-fold7")
	foldArchive, err := ExportNativeSkin(t.Context(), env, fold.Name)
	if err != nil {
		t.Fatal(err)
	}
	openFrame, err := foldArchive.Visual(fold)
	if err != nil {
		t.Fatal(err)
	}
	if reply, err := SendControl(inst.ControlPort, "fold closed", 8*time.Second); err != nil || strings.Contains(reply, "error") {
		t.Fatalf("fold: %s %v", reply, err)
	}
	raw, err = SendControl(inst.ControlPort, "skin", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	cover, err := ParseSkinLayout(raw)
	if err != nil {
		t.Fatal(err)
	}
	coverFrame, err := foldArchive.Visual(cover)
	if err != nil || string(coverFrame.Frame) == string(openFrame.Frame) {
		t.Fatalf("cover asset did not change: %v", err)
	}
	t.Logf("fold cover: %s", raw)
	if _, err := SendControl(inst.ControlPort, "skin off", 5*time.Second); err != nil {
		t.Fatal(err)
	}
	raw, err = SendControl(inst.ControlPort, "skin", 5*time.Second)
	off, parseErr := ParseSkinLayout(raw)
	if err != nil || parseErr != nil || off.Name != "off" {
		t.Fatalf("skin off: %s", raw)
	}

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

}

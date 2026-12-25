package apksim

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestBuildArgs(t *testing.T) {
	opts := DefaultLaunchOptions()
	opts.APK = "/tmp/demo.apk"
	opts.Activity = ".MainActivity"
	opts.Locale = "zh-CN"
	opts.Timezone = "Asia/Shanghai"
	opts.AdbMode = "5600"
	opts.ControlMode = "7400"
	opts.DataSlots = "slot2"
	opts.Fresh = true
	opts.DataFiles = []string{"files/a=text:1"}
	opts.Settings = []string{"global:foo=bar"}

	args, err := opts.BuildArgs()
	if err != nil {
		t.Fatalf("BuildArgs failed: %v", err)
	}

	assertContainsPair(t, args, "--adb", "5600")
	assertContainsPair(t, args, "--control", "7400")
	assertContainsPair(t, args, "--data-slots", "slot2")
	assertContainsPair(t, args, "--window", "canvas")
	assertContainsPair(t, args, "--data-file", "files/a=text:1")
	assertContainsPair(t, args, "--setting", "global:foo=bar")
	assertContainsPair(t, args, "--activity", ".MainActivity")
	if !contains(args, "--fresh") {
		t.Fatalf("expected --fresh in args: %v", args)
	}
	if args[len(args)-1] != "/tmp/demo.apk" {
		t.Fatalf("APK path must be last arg: %v", args)
	}

	env := withTMPDIR([]string{"PATH=/usr/bin", "TMPDIR=/Users/foo/.config/alma/scratch"})
	expectedTMP := 0
	for _, kv := range env {
		if kv == "TMPDIR=/tmp" {
			expectedTMP++
		} else if strings.HasPrefix(kv, "TMPDIR=") {
			t.Fatalf("unexpected TMPDIR left: %s", kv)
		}
	}
	if expectedTMP != 1 {
		t.Fatalf("expected exactly one TMPDIR=/tmp, got %d in %v", expectedTMP, env)
	}
}

func TestControlLoopbackAndShotRestriction(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		line, err := bufio.NewReader(conn).ReadString('\n')
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(conn, "ok:%s", line)
	}()

	port := ln.Addr().(*net.TCPAddr).Port
	reply, err := SendControl(port, "ping", 2*time.Second)
	if err != nil {
		t.Fatalf("SendControl: %v", err)
	}
	if reply != "ok:ping" {
		t.Fatalf("got %q, want ok:ping", reply)
	}
	if _, err := ControlShot(port, "/Users/test/out.png"); err == nil {
		t.Fatalf("expected error for shot path outside /tmp/")
	}
}

func TestSlotsListLockAndDelete(t *testing.T) {
	root := t.TempDir()
	env := EnvInfo{StateDir: root}

	slotDir := filepath.Join(root, "cache", "data", "com.example.app", "cabinet2-0")
	devDir := filepath.Join(root, "cache", "data", "com.example.app", "cabinet2-0.device")
	dsDir := filepath.Join(slotDir, "files", "datastore")
	if err := os.MkdirAll(dsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(devDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pbPath := filepath.Join(dsDir, "user_info.preferences_pb")
	if err := os.WriteFile(pbPath, []byte("pbdata"), 0o600); err != nil {
		t.Fatal(err)
	}

	slots := ListSlots(env)
	if len(slots) != 1 {
		t.Fatalf("expected 1 slot, got %d", len(slots))
	}
	if !reflect.DeepEqual(slots[0].PreferencesPBs, []string{"files/datastore/user_info.preferences_pb"}) {
		t.Fatalf("unexpected PreferencesPBs: %v", slots[0].PreferencesPBs)
	}
	if slots[0].InUse {
		t.Fatalf("slot should not be locked")
	}

	lockFile, err := os.OpenFile(filepath.Join(slotDir, ".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lockFile.Close()
		t.Fatal(err)
	}
	if !IsSlotLocked(slotDir) {
		lockFile.Close()
		t.Fatalf("expected slot to be reported locked")
	}
	if err := DeleteSlot(slots[0]); err == nil {
		lockFile.Close()
		t.Fatalf("expected DeleteSlot to fail while locked")
	}
	_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
	lockFile.Close()

	if err := DeleteSlot(slots[0]); err != nil {
		t.Fatalf("DeleteSlot failed after unlock: %v", err)
	}
	if _, err := os.Stat(slotDir); !os.IsNotExist(err) {
		t.Fatalf("slot dir still exists after delete")
	}
	if _, err := os.Stat(devDir); !os.IsNotExist(err) {
		t.Fatalf("device dir still exists after delete")
	}
}

func TestListInstancesReadsTmpDir(t *testing.T) {
	root := t.TempDir()
	pidDir := filepath.Join(root, "tmp", fmt.Sprintf("%d", os.Getpid()))
	if err := os.MkdirAll(pidDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(pidDir, "control.port"), []byte("7400\n"), 0o600)
	_ = os.WriteFile(filepath.Join(pidDir, "adb.port"), []byte("5555\n"), 0o600)
	_ = os.WriteFile(filepath.Join(pidDir, "first-frame"), nil, 0o600)
	_ = os.WriteFile(filepath.Join(pidDir, "launch.info"), []byte("apk=/tmp/app.apk\ndevice=1080x1920@1.5\nowner=Local\n"), 0o600)

	list := ListInstances(EnvInfo{StateDir: root})
	if len(list) != 1 {
		t.Fatalf("expected 1 instance, got %d", len(list))
	}
	got := list[0]
	if got.ControlPort != 7400 || got.AdbPort != 5555 || got.AdbSerial != "emulator-5554" || !got.FirstFrame || got.APKName != "app.apk" {
		t.Fatalf("unexpected instance: %+v", got)
	}
}

func TestParseAndCollectProcessMetrics(t *testing.T) {
	sample := "  1234   12.5 524288\n5678 0.3 102400\nbad line\n999 x 123\n"
	parsed := ParseProcessMetrics(sample)
	if len(parsed) != 2 {
		t.Fatalf("expected 2 parsed rows, got %d: %+v", len(parsed), parsed)
	}
	if parsed[1234].CPUPercent != 12.5 || parsed[1234].MemoryMiB != 512.0 {
		t.Fatalf("unexpected metrics for 1234: %+v", parsed[1234])
	}
	if parsed[5678].CPUPercent != 0.3 || parsed[5678].MemoryMiB != 100.0 {
		t.Fatalf("unexpected metrics for 5678: %+v", parsed[5678])
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	selfPID := os.Getpid()
	live := collectProcessMetrics(ctx, []int{selfPID})
	m, ok := live[selfPID]
	if !ok {
		t.Fatalf("expected metrics for current pid %d, got %+v", selfPID, live)
	}
	if m.MemoryMiB <= 0 {
		t.Fatalf("expected positive memory usage, got %+v", m)
	}
}

func contains(items []string, target string) bool {
	for _, s := range items {
		if s == target {
			return true
		}
	}
	return false
}

func assertContainsPair(t *testing.T, items []string, key, val string) {
	t.Helper()
	for i := 0; i < len(items)-1; i++ {
		if items[i] == key && items[i+1] == val {
			return
		}
	}
	t.Fatalf("expected pair (%q, %q) in %v", key, val, items)
}

func TestBuildArgsDroidsim(t *testing.T) {
	opts := DefaultLaunchOptions()
	opts.Engine = EngineDroidsim
	opts.APK = "/tmp/demo.apk"
	opts.Activity = ".MainActivity"
	opts.Device = "tablet"
	opts.WindowMode = "headless"
	opts.ControlMode = "7400"
	opts.Fresh = true
	opts.DebugPort = "5005"
	opts.AnrTimeout = "10"
	opts.TimeoutSec = "60"

	args, err := opts.BuildArgs()
	if err != nil {
		t.Fatalf("droidsim BuildArgs failed: %v", err)
	}
	assertContainsPair(t, args, "--engine", "droidsim")
	assertContainsPair(t, args, "--activity", ".MainActivity")
	assertContainsPair(t, args, "--device", "tablet")
	assertContainsPair(t, args, "--control", "7400")
	assertContainsPair(t, args, "--debug", "5005")
	assertContainsPair(t, args, "--anr-timeout", "10")
	assertContainsPair(t, args, "--timeout", "60")
	if !contains(args, "--headless") || !contains(args, "--fresh") {
		t.Fatalf("expected --headless and --fresh in droidsim args: %v", args)
	}
	if contains(args, "--adb") {
		t.Fatalf("did not expect --adb in droidsim args: %v", args)
	}
	if args[len(args)-1] != "/tmp/demo.apk" {
		t.Fatalf("APK path must be last arg: %v", args)
	}

	bad := DefaultLaunchOptions()
	bad.Engine = EngineDroidsim
	bad.APK = "/tmp/demo.apk"
	bad.NoNetwork = true
	if _, err := bad.BuildArgs(); err == nil {
		t.Fatal("expected error when --no-network is set with droidsim engine")
	}

	badSlot := DefaultLaunchOptions()
	badSlot.Engine = EngineDroidsim
	badSlot.APK = "/tmp/demo.apk"
	badSlot.DataSlots = "dev1"
	if _, err := badSlot.BuildArgs(); err == nil {
		t.Fatal("expected error when --data-slots is set with droidsim engine")
	}

	badDev := DefaultLaunchOptions()
	badDev.Engine = EngineDroidsim
	badDev.APK = "/tmp/demo.apk"
	badDev.Device = "360x640@3"
	if _, err := badDev.BuildArgs(); err == nil {
		t.Fatal("expected error when custom WxH device is set with droidsim engine")
	}
}

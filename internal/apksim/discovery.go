package apksim

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type EnvInfo struct {
	ApksimPath      string
	ApksimDir       string
	ScriptsDir      string
	AdbPath         string
	AndroidCLIPath  string
	HasDroidsimPack bool
	StateDir        string
	Version         string
	HasAOTCache     bool
}

type Instance struct {
	PID         int
	Package     string
	APK         string
	APKName     string
	Slot        string
	Device      string
	Owner       string
	ControlPort int
	AdbPort     int
	AdbSerial   string
	DeviceID    string
	Uptime      string
	FirstFrame  bool
	KnownGaps   string
	Status      string
	Managed     bool
	CPUPercent  float64
	MemoryMiB   float64
	HasMetrics  bool
}

type ProcessMetrics struct {
	CPUPercent float64
	MemoryMiB  float64
}

func DiscoverEnv() EnvInfo {
	home, _ := os.UserHomeDir()
	stateDir := os.Getenv("APKSIM_HOME")
	if stateDir == "" {
		stateDir = filepath.Join(home, "Library", "Application Support", "apksim")
	}

	apksimPath, _ := exec.LookPath("apksim")
	if apksimPath == "" {
		for _, candidate := range []string{"/opt/homebrew/bin/apksim", "/usr/local/bin/apksim"} {
			if _, err := os.Stat(candidate); err == nil {
				apksimPath = candidate
				break
			}
		}
	}

	var apksimDir, scriptsDir string
	if apksimPath != "" {
		if resolved, err := filepath.EvalSymlinks(apksimPath); err == nil {
			apksimDir = filepath.Dir(resolved)
			cand := filepath.Join(apksimDir, "scripts")
			if fi, err := os.Stat(cand); err == nil && fi.IsDir() {
				scriptsDir = cand
			}
		}
	}

	adbPath, _ := exec.LookPath("adb")
	if adbPath == "" {
		cand := filepath.Join(home, "Library", "Android", "sdk", "platform-tools", "adb")
		if _, err := os.Stat(cand); err == nil {
			adbPath = cand
		}
	}

	androidCLIPath, _ := exec.LookPath("android")
	if androidCLIPath == "" {
		for _, cand := range []string{
			filepath.Join(home, ".local", "bin", "android"),
			"/opt/homebrew/bin/android",
			"/usr/local/bin/android",
		} {
			if _, err := os.Stat(cand); err == nil {
				androidCLIPath = cand
				break
			}
		}
	}
	hasDroidsimPack := false
	if fi, err := os.Stat(filepath.Join(home, ".apksim")); err == nil && fi.IsDir() {
		hasDroidsimPack = true
	}

	info := EnvInfo{
		ApksimPath:      apksimPath,
		ApksimDir:       apksimDir,
		ScriptsDir:      scriptsDir,
		AdbPath:         adbPath,
		AndroidCLIPath:  androidCLIPath,
		HasDroidsimPack: hasDroidsimPack,
		StateDir:        stateDir,
	}
	if _, err := os.Stat(filepath.Join(stateDir, "app.aot")); err == nil {
		info.HasAOTCache = true
	}
	if apksimPath != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, apksimPath, "--version")
		cmd.Env = withTMPDIR(os.Environ())
		if out, err := cmd.Output(); err == nil {
			info.Version = strings.TrimSpace(string(out))
		}
	}
	return info
}

func missingApksimErr() error {
	if runtime.GOOS == "js" {
		return fmt.Errorf("当前为 web 浏览器预览模式（js/wasm），无法调用本机 apksim；请改用 nsgo dev -target macos 运行")
	}
	return fmt.Errorf("未找到 apksim 可执行文件（请确认已安装且位于 PATH 或 /opt/homebrew/bin/apksim）")
}

func withTMPDIR(env []string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if strings.HasPrefix(kv, "TMPDIR=") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "TMPDIR=/tmp")
}

type StartupObservation struct {
	FirstFrame bool
	AdbPort int
	ControlPort int
}

func AnnouncedRuntimePID(env EnvInfo, line, apk string, startedAt time.Time) int {
	if !strings.HasPrefix(line, "[apksim] data slot ") {
		return 0
	}
	i := strings.LastIndex(line, " pid ")
	if i < len("[apksim] data slot ") {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(line[i+5:]))
	if err != nil || pid <= 0 || !processAlive(pid) {
		return 0
	}
	slotPath := strings.TrimPrefix(line[:i], "[apksim] data slot ")
	dataRoot := filepath.Join(env.StateDir, "cache", "data")
	rel, err := filepath.Rel(dataRoot, slotPath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return 0
	}
	if !(SlotInfo{Path: slotPath}).HeldBy(pid) {
		return 0
	}
	infoPath := filepath.Join(env.StateDir, "tmp", strconv.Itoa(pid), "launch.info")
	info, err := os.Lstat(infoPath)
	if err != nil || !info.Mode().IsRegular() || info.ModTime().Before(startedAt) {
		return 0
	}
	want, err := filepath.Abs(apk)
	if err != nil {
		return 0
	}
	got, err := filepath.Abs(readKVFile(infoPath)["apk"])
	if err != nil || filepath.Clean(got) != filepath.Clean(want) {
		return 0
	}
	return pid
}

func ReadStartupObservation(env EnvInfo, pid int, startedAt time.Time) StartupObservation {
	dir := filepath.Join(env.StateDir, "tmp", strconv.Itoa(pid))
	fresh := func(name string) bool {
		fi, err := os.Stat(filepath.Join(dir, name))
		return err == nil && !fi.ModTime().Before(startedAt)
	}
	port := func(name string) int {
		if !fresh(name) {
			return 0
		}
		return readPortFile(filepath.Join(dir, name))
	}
	return StartupObservation{
		FirstFrame: fresh("first-frame"),
		AdbPort: port("adb.port"),
		ControlPort: port("control.port"),
	}
}

func ListInstances(env EnvInfo) []Instance {
	return ListInstancesWithMetrics(env, false)
}

func ListInstancesWithMetrics(env EnvInfo, collectMetrics bool) []Instance {
	tmpDir := filepath.Join(env.StateDir, "tmp")
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		return nil
	}

	ownerMap := map[int]string{}
	if env.ScriptsDir != "" {
		for _, item := range queryCtlList(env.ScriptsDir) {
			if item.Owner != "" {
				ownerMap[item.PID] = item.Owner
			}
		}
	}

	var list []Instance
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		if !processAlive(pid) {
			continue
		}

		dir := filepath.Join(tmpDir, entry.Name())
		ctrlPort := readPortFile(filepath.Join(dir, "control.port"))
		adbPort := readPortFile(filepath.Join(dir, "adb.port"))
		if ctrlPort == 0 && adbPort == 0 {
			continue
		}

		kv := readKVFile(filepath.Join(dir, "launch.info"))
		apk := kv["apk"]
		device := kv["device"]
		if device == "" {
			device = "phone"
		}
		owner := kv["owner"]
		if owner == "" {
			owner = ownerMap[pid]
		}

		_, ffErr := os.Stat(filepath.Join(dir, "first-frame"))
		firstFrame := ffErr == nil

		gapsBytes, _ := os.ReadFile(filepath.Join(dir, "known-gaps"))
		knownGaps := strings.TrimSpace(string(gapsBytes))

		serial := ""
		if adbPort > 0 {
			if adbPort >= 5555 && adbPort <= 5585 && adbPort%2 == 1 {
				serial = "emulator-" + strconv.Itoa(adbPort-1)
			} else {
				serial = "localhost:" + strconv.Itoa(adbPort)
			}
		}

		status := "启动中"
		if firstFrame {
			status = "运行中"
		}

		list = append(list, Instance{
			PID:         pid,
			APK:         apk,
			APKName:     filepath.Base(apk),
			Device:      device,
			Owner:       owner,
			ControlPort: ctrlPort,
			AdbPort:     adbPort,
			AdbSerial:   serial,
			Uptime:      processUptime(pid),
			FirstFrame:  firstFrame,
			KnownGaps:   knownGaps,
			Status:      status,
		})
	}

	sort.Slice(list, func(i, j int) bool { return list[i].PID < list[j].PID })
	if collectMetrics && len(list) > 0 {
		pids := make([]int, len(list))
		for i := range list {
			pids[i] = list[i].PID
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		metrics := collectProcessMetrics(ctx, pids)
		cancel()
		for i := range list {
			if m, ok := metrics[list[i].PID]; ok {
				list[i].CPUPercent = m.CPUPercent
				list[i].MemoryMiB = m.MemoryMiB
				list[i].HasMetrics = true
			}
		}
	}
	return list
}

func ParseProcessMetrics(output string) map[int]ProcessMetrics {
	out := map[int]ProcessMetrics{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 0 {
			continue
		}
		cpu, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			continue
		}
		rssKiB, err := strconv.ParseFloat(fields[2], 64)
		if err != nil {
			continue
		}
		out[pid] = ProcessMetrics{
			CPUPercent: cpu,
			MemoryMiB:  rssKiB / 1024.0,
		}
	}
	return out
}

func collectProcessMetrics(ctx context.Context, pids []int) map[int]ProcessMetrics {
	if len(pids) == 0 {
		return nil
	}
	pidStrs := make([]string, 0, len(pids))
	for _, pid := range pids {
		if pid > 0 {
			pidStrs = append(pidStrs, strconv.Itoa(pid))
		}
	}
	if len(pidStrs) == 0 {
		return nil
	}
	cmd := exec.CommandContext(ctx, "ps", "-o", "pid=,pcpu=,rss=", "-p", strings.Join(pidStrs, ","))
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return ParseProcessMetrics(string(out))
}

func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func readPortFile(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	p, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || p <= 0 || p > 65535 {
		return 0
	}
	return p
}

func readKVFile(path string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		k, v, ok := strings.Cut(line, "=")
		if ok {
			out[k] = v
		}
	}
	return out
}

func processUptime(pid int) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-o", "etime=", "-p", strconv.Itoa(pid))
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

type ctlListItem struct {
	PID   int
	Port  int
	Owner string
}

func queryCtlList(scriptsDir string) []ctlListItem {
	ctl := filepath.Join(scriptsDir, "ctl.py")
	if _, err := os.Stat(ctl); err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", ctl, "list")
	cmd.Env = withTMPDIR(os.Environ())
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var items []ctlListItem
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		port, _ := strconv.Atoi(fields[2])
		owner := ""
		if idx := strings.Index(line, "["); idx >= 0 {
			if end := strings.Index(line[idx:], "]"); end > 1 {
				owner = line[idx+1 : idx+end]
			}
		}
		items = append(items, ctlListItem{PID: pid, Port: port, Owner: owner})
	}
	return items
}

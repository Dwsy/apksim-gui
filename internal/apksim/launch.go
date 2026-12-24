package apksim

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
)

type LaunchOptions struct {
	APK          string
	Activity     string
	Device       string
	Fold         string
	FontScale    string
	WindowMode   string
	FloatOnTop   bool
	Appearance   string
	Locale       string
	Timezone     string
	AdbMode      string
	ControlMode  string
	DataSlots    string
	Fresh        bool
	Serial       string
	Owner        string
	NetworkProfile  string
	NoNetwork       bool
	NoSandbox       bool
	NoRelaunch      bool
	DebugPort       string
	UIInspect       string
	RecChannels     string
	AnrTimeout      string
	TimeoutSec      string
	MoveSharedData  bool
	SkipLibraries   []string
	DataFiles    []string
	SdcardFiles  []string
	Settings     []string
	Broadcasts   []string
	EnableLogcat bool
}

func DefaultLaunchOptions() LaunchOptions {
	return LaunchOptions{
		Device:      "phone",
		WindowMode:  "canvas",
		AdbMode:     "emulator",
		ControlMode: "auto",
		Owner:       "apksim-gui",
	}
}

func (o LaunchOptions) BuildArgs() ([]string, error) {
	apk := strings.TrimSpace(o.APK)
	if apk == "" {
		return nil, fmt.Errorf("请先选择 APK 文件或 splits 目录")
	}

	var args []string
	if o.Activity != "" {
		args = append(args, "--activity", strings.TrimSpace(o.Activity))
	}
	if o.Device != "" {
		args = append(args, "--device", strings.TrimSpace(o.Device))
	}
	if o.Fold != "" {
		args = append(args, "--fold", strings.TrimSpace(o.Fold))
	}
	if o.FontScale != "" {
		args = append(args, "--font-scale", strings.TrimSpace(o.FontScale))
	}
	switch strings.TrimSpace(o.WindowMode) {
	case "headless":
		args = append(args, "--headless")
	case "", "canvas":
		args = append(args, "--window", "canvas")
	default:
		args = append(args, "--window", strings.TrimSpace(o.WindowMode))
	}
	if o.FloatOnTop {
		args = append(args, "--float-on-top")
	}
	if o.Appearance != "" && o.Appearance != "system" {
		args = append(args, "--appearance", strings.TrimSpace(o.Appearance))
	}
	if o.Locale != "" {
		args = append(args, "--locale", strings.TrimSpace(o.Locale))
	}
	if o.Timezone != "" {
		args = append(args, "--timezone", strings.TrimSpace(o.Timezone))
	}
	if o.AdbMode != "" && o.AdbMode != "off" {
		args = append(args, "--adb", strings.TrimSpace(o.AdbMode))
	}
	if o.ControlMode != "" && o.ControlMode != "off" {
		args = append(args, "--control", strings.TrimSpace(o.ControlMode))
	}
	if o.DataSlots != "" {
		prefix := strings.TrimSpace(o.DataSlots)
		if !IsValidSlotPrefix(prefix) {
			return nil, fmt.Errorf("数据槽前缀 %q 无效：apksim --data-slots 仅接受 [a-z][a-z0-9]{0,15}（不含连字符或大写字母）", prefix)
		}
		args = append(args, "--data-slots", prefix)
	}
	if o.Fresh {
		args = append(args, "--fresh")
	}
	if o.Serial != "" {
		args = append(args, "--serial", strings.TrimSpace(o.Serial))
	}
	if o.NetworkProfile != "" && o.NetworkProfile != "normal" {
		args = append(args, "--network-profile", strings.TrimSpace(o.NetworkProfile))
	}
	if o.NoNetwork {
		args = append(args, "--no-network")
	}
	if o.NoSandbox {
		args = append(args, "--no-sandbox")
	}
	if o.NoRelaunch {
		args = append(args, "--no-relaunch-on-exit")
	}
	if o.DebugPort != "" {
		args = append(args, "--debug", strings.TrimSpace(o.DebugPort))
	}
	if o.UIInspect != "" {
		args = append(args, "--ui-inspect", strings.TrimSpace(o.UIInspect))
	}
	if o.RecChannels != "" {
		args = append(args, "--rec", strings.TrimSpace(o.RecChannels))
	}
	if o.AnrTimeout != "" {
		args = append(args, "--anr-timeout", strings.TrimSpace(o.AnrTimeout))
	}
	if o.TimeoutSec != "" {
		args = append(args, "--timeout", strings.TrimSpace(o.TimeoutSec))
	}
	if o.MoveSharedData {
		args = append(args, "--move-shared-data")
	}
	for _, v := range o.SkipLibraries {
		if t := strings.TrimSpace(v); t != "" {
			args = append(args, "--skip-library", t)
		}
	}
	for _, v := range o.DataFiles {
		if t := strings.TrimSpace(v); t != "" {
			args = append(args, "--data-file", t)
		}
	}
	for _, v := range o.SdcardFiles {
		if t := strings.TrimSpace(v); t != "" {
			args = append(args, "--sdcard-file", t)
		}
	}
	for _, v := range o.Settings {
		if t := strings.TrimSpace(v); t != "" {
			args = append(args, "--setting", t)
		}
	}
	for _, v := range o.Broadcasts {
		if t := strings.TrimSpace(v); t != "" {
			args = append(args, "--broadcast", t)
		}
	}
	args = append(args, apk)
	return args, nil
}

type ManagedProcess struct {
	PID     int
	Options LaunchOptions
	cmd     *exec.Cmd
}

type ProcessManager struct {
	mu    sync.Mutex
	procs map[int]*ManagedProcess
}

func NewProcessManager() *ProcessManager {
	return &ProcessManager{procs: map[int]*ManagedProcess{}}
}

func (m *ProcessManager) Start(env EnvInfo, opts LaunchOptions, onLog func(line string), onExit func(pid int, err error)) (*ManagedProcess, error) {
	if env.ApksimPath == "" {
		return nil, missingApksimErr()
	}
	args, err := opts.BuildArgs()
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(env.ApksimPath, args...)
	// Alma 环境下不显式覆盖 TMPDIR 会触发 RobolectricTestRunner 找不到类的启动崩溃。
	procEnv := withTMPDIR(os.Environ())
	if opts.Owner != "" {
		procEnv = append(procEnv, "APKSIM_OWNER="+opts.Owner)
	}
	if opts.EnableLogcat {
		procEnv = append(procEnv, "APKSIM_LOGCAT=1")
	}
	cmd.Env = procEnv

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动 apksim 失败: %w", err)
	}

	mp := &ManagedProcess{
		PID:     cmd.Process.Pid,
		Options: opts,
		cmd:     cmd,
	}
	m.mu.Lock()
	m.procs[mp.PID] = mp
	m.mu.Unlock()

	stream := func(r io.Reader) {
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			if onLog != nil {
				onLog(sc.Text())
			}
		}
	}
	go stream(stdout)
	go stream(stderr)

	go func() {
		waitErr := cmd.Wait()
		m.mu.Lock()
		delete(m.procs, mp.PID)
		m.mu.Unlock()
		if onExit != nil {
			onExit(mp.PID, waitErr)
		}
	}()
	return mp, nil
}

func (m *ProcessManager) ManagedPIDs() map[int]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[int]bool, len(m.procs))
	for pid := range m.procs {
		out[pid] = true
	}
	return out
}

func (m *ProcessManager) ShutdownAll() {
	m.mu.Lock()
	procs := make([]*ManagedProcess, 0, len(m.procs))
	for _, mp := range m.procs {
		procs = append(procs, mp)
	}
	m.mu.Unlock()

	for _, mp := range procs {
		if mp.cmd != nil && mp.cmd.Process != nil {
			_ = mp.cmd.Process.Signal(syscall.SIGTERM)
		}
	}
}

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

const (
	EngineApksim   = "apksim"
	EngineDroidsim = "droidsim"
)

func NormalizeEngine(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), EngineDroidsim) {
		return EngineDroidsim
	}
	return EngineApksim
}

type LaunchOptions struct {
	Engine       string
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
		Engine:      EngineApksim,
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

	if NormalizeEngine(o.Engine) == EngineDroidsim {
		return o.buildDroidsimArgs(apk)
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

var droidsimSupportedDevices = map[string]bool{
	"phone":       true,
	"phone-small": true,
	"foldable":    true,
	"tablet":      true,
	"tv":          true,
	"watch":       true,
	"wear":        true,
	"auto":        true,
}

func (o LaunchOptions) buildDroidsimArgs(apk string) ([]string, error) {
	var unsupported []string
	checkStr := func(val, flag string) {
		if strings.TrimSpace(val) != "" {
			unsupported = append(unsupported, flag)
		}
	}
	checkBool := func(val bool, flag string) {
		if val {
			unsupported = append(unsupported, flag)
		}
	}
	checkStr(o.Fold, "--fold")
	checkStr(o.FontScale, "--font-scale")
	checkBool(o.FloatOnTop, "--float-on-top")
	if a := strings.TrimSpace(o.Appearance); a != "" && a != "system" {
		unsupported = append(unsupported, "--appearance")
	}
	checkStr(o.Locale, "--locale")
	checkStr(o.Timezone, "--timezone")
	checkStr(o.DataSlots, "--data-slots")
	checkStr(o.Serial, "--serial")
	if np := strings.TrimSpace(o.NetworkProfile); np != "" && np != "normal" {
		unsupported = append(unsupported, "--network-profile")
	}
	checkBool(o.NoNetwork, "--no-network")
	checkBool(o.NoSandbox, "--no-sandbox")
	checkBool(o.NoRelaunch, "--no-relaunch-on-exit")
	checkStr(o.UIInspect, "--ui-inspect")
	checkStr(o.RecChannels, "--rec")
	checkBool(o.MoveSharedData, "--move-shared-data")
	if len(o.SkipLibraries) > 0 {
		unsupported = append(unsupported, "--skip-library")
	}
	if len(o.DataFiles) > 0 {
		unsupported = append(unsupported, "--data-file")
	}
	if len(o.SdcardFiles) > 0 {
		unsupported = append(unsupported, "--sdcard-file")
	}
	if len(o.Settings) > 0 {
		unsupported = append(unsupported, "--setting")
	}
	if len(o.Broadcasts) > 0 {
		unsupported = append(unsupported, "--broadcast")
	}
	if len(unsupported) > 0 {
		return nil, fmt.Errorf("droidsim engine does not support: %s", strings.Join(unsupported, ", "))
	}

	args := []string{"--engine", EngineDroidsim}
	if strings.TrimSpace(o.WindowMode) == "headless" {
		args = append(args, "--headless")
	}
	if strings.TrimSpace(o.Activity) != "" {
		args = append(args, "--activity", strings.TrimSpace(o.Activity))
	}
	if dev := strings.TrimSpace(o.Device); dev != "" {
		if !droidsimSupportedDevices[strings.ToLower(dev)] {
			return nil, fmt.Errorf("droidsim device %q unsupported (use phone, phone-small, foldable, tablet, tv, watch, wear, or auto)", dev)
		}
		args = append(args, "--device", strings.ToLower(dev))
	}
	if ctrl := strings.TrimSpace(o.ControlMode); ctrl != "" && ctrl != "off" {
		args = append(args, "--control", ctrl)
	}
	if o.Fresh {
		args = append(args, "--fresh")
	}
	if strings.TrimSpace(o.DebugPort) != "" {
		args = append(args, "--debug", strings.TrimSpace(o.DebugPort))
	}
	if strings.TrimSpace(o.AnrTimeout) != "" {
		args = append(args, "--anr-timeout", strings.TrimSpace(o.AnrTimeout))
	}
	if strings.TrimSpace(o.TimeoutSec) != "" {
		args = append(args, "--timeout", strings.TrimSpace(o.TimeoutSec))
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

func (m *ProcessManager) Owns(mp *ManagedProcess) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.procs[mp.PID] == mp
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

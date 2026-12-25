package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dengwenyu/apksim-gui/internal/apksim"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	navApps      = "apps"
	navInstances = "instances"
	navMirror    = "mirror"
	navSlots     = "slots"
	navSettings  = "settings"
)

type noticeMsg struct {
	Kind   ui.ToastType
	Title  string
	Detail string
}

type pipelineStep struct {
	Title  string
	Detail string
	Error  string
	State  uint8 // 0=ready, 1=running, 2=done, 3=failed, 4=skipped
}

const (
	stepReady   uint8 = 0
	stepRunning uint8 = 1
	stepDone    uint8 = 2
	stepFailed  uint8 = 3
	stepSkipped uint8 = 4
)

type confirmAction struct {
	Title       string
	Description string
	ActionLabel string
	Danger      bool
	Run         func()
}

type dbSelectedCell struct {
	RowIndex int
	ColumnIndex int
	Column   string
	Value    string
	IsNull   bool
	RowJSON  string
}

// sliceSignal 封装非 comparable 切片的响应式读写，通过单调递增版本号触发依赖重算。
type sliceSignal[T any] struct {
	mu    sync.Mutex
	items []T
	ver   *core.Signal[int]
}

func newSliceSignal[T any](cx *core.Scope, initial []T) *sliceSignal[T] {
	return &sliceSignal[T]{items: initial, ver: core.NewSignal(cx, 0)}
}

func (s *sliceSignal[T]) Get() []T {
	_ = s.ver.Get()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.items
}

func (s *sliceSignal[T]) GetUntracked() []T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.items
}

func (s *sliceSignal[T]) Set(items []T) {
	s.mu.Lock()
	s.items = items
	s.mu.Unlock()
	s.ver.Update(func(n int) int { return n + 1 })
}

type appState struct {
	cx    *core.Scope
	env   apksim.EnvInfo
	procs *apksim.ProcessManager
	serve *apksim.ServeManager

	section         *core.Signal[string]
	instanceTab     *core.Signal[string]
	sectionOn       atomic.Value
	instanceTabOn   atomic.Value
	instanceListWidth *core.Signal[core.Points]
	perfMonitor     *core.Signal[bool]
	perfMonitorOn   atomic.Bool
	instanceNotes    map[string]string
	instanceNotesVer *core.Signal[int]
	noteDialogKey    *core.Signal[string]
	noteDialogLabel  *core.Signal[string]
	noteDialogText   *core.Signal[string]
	launchSheetOpen *core.Signal[bool]
	appearance      *core.Signal[core.Appearance]
	uiLocale        *core.Signal[string]
	search          *core.Signal[string]

	instances    *sliceSignal[apksim.Instance]
	selectedPID  *core.Signal[int]
	instanceHistory    *sliceSignal[historyInstance]
	instanceFilter     *core.Signal[string]
	selectedHistoryKey *core.Signal[string]
	seenInstMu         sync.Mutex
	lastSeenInsts      map[int]apksim.Instance
	apps         *sliceSignal[apksim.AppEntry]
	appSearch    *core.Signal[string]
	appsLoading  *core.Signal[bool]
	selectedAppKey  *core.Signal[string]
	multiSlotPrefix *core.Signal[string]
	multiFresh      *core.Signal[bool]
	slots        *sliceSignal[apksim.SlotInfo]
	selectedSlot *core.Signal[string]
	slotSearch      *core.Signal[string]
	slotFilter      *core.Signal[string]
	selectedSlotPkg *core.Signal[string]

	openMenuCount    int
	pendingInstances []apksim.Instance
	noticeSeq        uint64

	// Database inspector (read-only sqlite3)
	slotsTab      *core.Signal[string]
	databases     *sliceSignal[apksim.DatabaseInfo]
	dbSearch      *core.Signal[string]
	selectedDB    *core.Signal[string]
	dbTables      *sliceSignal[string]
	selectedTable *core.Signal[string]
	dbSQL         *core.Signal[string]
	dbResult      *core.Signal[*apksim.DBQueryResult]
	dbError       *core.Signal[string]
	liveActionsOpen *core.Signal[bool]
	dbReading     *core.Signal[bool]
	dbContext     context.Context
	cancelDB      context.CancelFunc
	cancelQuery   context.CancelFunc
	dbSelectedCell *core.Signal[*dbSelectedCell]
	dbColWidths    map[string]core.Points
	dbColWidthsVer *core.Signal[int]

	// Launch form signals
	launchTab    *core.Signal[string]
	presets      *sliceSignal[apksim.LaunchPreset]
	presetName   *core.Signal[string]
	apkPath        *core.Signal[string]
	activity       *core.Signal[string]
	device         *core.Signal[string]
	fold           *core.Signal[string]
	fontScale      *core.Signal[string]
	engine         *core.Signal[string]
	windowMode     *core.Signal[string]
	floatOnTop     *core.Signal[bool]
	launchAppear   *core.Signal[string]
	locale         *core.Signal[string]
	timezone       *core.Signal[string]
	adbMode        *core.Signal[string]
	controlMode    *core.Signal[string]
	dataSlots      *core.Signal[string]
	fresh          *core.Signal[bool]
	serial         *core.Signal[string]
	enableLogcat   *core.Signal[bool]
	networkProfile *core.Signal[string]
	noNetwork      *core.Signal[bool]
	noSandbox      *core.Signal[bool]
	noRelaunch     *core.Signal[bool]
	debugPort      *core.Signal[string]
	uiInspect      *core.Signal[string]
	recChannels    *core.Signal[string]
	anrTimeout     *core.Signal[string]
	timeoutSec     *core.Signal[string]
	moveSharedData *core.Signal[bool]
	skipLibraries  *sliceSignal[string]
	newSkipLibrary *core.Signal[string]

	dataFiles   *sliceSignal[string]
	sdcardFiles *sliceSignal[string]
	settings    *sliceSignal[string]
	broadcasts  *sliceSignal[string]

	newDataFile   *core.Signal[string]
	newSdcardFile *core.Signal[string]
	newSetting    *core.Signal[string]
	newBroadcast  *core.Signal[string]

	compatReport  *core.Signal[*apksim.CompatReport]
	compatLoading *core.Signal[bool]
	compatError   *core.Signal[string]

	pipeline *sliceSignal[pipelineStep]

	// Control panel
	controlCmd    *core.Signal[string]
	controlOutput *core.Signal[string]
	shotPath      *core.Signal[string]

	// apksim serve & ADB workbench
	servePort        *core.Signal[string]
	serveCodec       *core.Signal[string]
	serveBitrate     *core.Signal[string]
	serveQuality     *core.Signal[string]
	serveAllowLogcat *core.Signal[bool]
	serveRunning     *core.Signal[bool]
	serveURL         *core.Signal[string]
	serveLogs        *sliceSignal[string]
	adbText          *core.Signal[string]
	adbURL           *core.Signal[string]
	adbLocalFile     *core.Signal[string]
	adbShellCmd      *core.Signal[string]
	adbOutput        *core.Signal[string]

	// Logcat
	logEntries      *sliceSignal[apksim.LogEntry]
	logSelected     map[int]bool
	logAnchor       int
	logSelVer       *core.Signal[int]
	lastModATime    time.Time
	logFilter       *core.Signal[string]
	logSourceFilter *core.Signal[string]
	logLevelFilter  *core.Signal[string]
	logViewMode     *core.Signal[string]
	logAutoCollect  *core.Signal[bool]
	logRunning      *core.Signal[bool]
	logCancel       context.CancelFunc
	logActivePID    int

	// Notifications and confirmations
	dragActive *core.Signal[bool]
	notice     *core.Signal[*noticeMsg]
	confirm    *core.Signal[*confirmAction]

	logMu sync.Mutex
}

const appearanceStorageKey = "appearance"
const presetsStorageKey = "launch_presets"
const serveConfigStorageKey = "serve_config"
const instanceListWidthStorageKey = "instance_list_width"
const perfMonitorStorageKey = "perf_monitor_enabled"
const instanceHistoryStorageKey = "instance_history"
const instanceNotesStorageKey = "instance_notes"
const maxInstanceHistory = 30

type historyInstance struct {
	PID         int    `json:"pid"`
	Package     string `json:"package"`
	APK         string `json:"apk"`
	APKName     string `json:"apkName"`
	Slot        string `json:"slot"`
	Device      string `json:"device"`
	AdbSerial   string `json:"adbSerial"`
	ControlPort int    `json:"controlPort"`
	Uptime      string `json:"uptime"`
	StoppedAt   string `json:"stoppedAt"`
}

func (h historyInstance) key() string {
	return fmt.Sprintf("%d:%s", h.PID, h.StoppedAt)
}

const (
	defaultInstanceListWidth core.Points = 292
	minInstanceListWidth     core.Points = 240
	maxInstanceListWidth     core.Points = 480
)

type savedServeConfig struct {
	Port        string `json:"port"`
	Codec       string `json:"codec"`
	Bitrate     string `json:"bitrate"`
	Quality     string `json:"quality"`
	AllowLogcat bool   `json:"allowLogcat"`
}

func newAppState(cx *core.Scope) *appState {
	env := apksim.DiscoverEnv()
	savedAppear := core.AppearanceSystem
	if raw, ok := cx.Storage().GetItem(appearanceStorageKey); ok {
		switch raw {
		case "light":
			savedAppear = core.AppearanceLight
		case "dark":
			savedAppear = core.AppearanceDark
		}
	}
	cx.SetAppearance(savedAppear)

	savedLocale := detectSystemLocale()
	if raw, ok := cx.Storage().GetItem(localeStorageKey); ok && strings.TrimSpace(raw) != "" {
		savedLocale = normalizeLocale(raw)
	}

	savedListWidth := defaultInstanceListWidth
	if raw, ok := cx.Storage().GetItem(instanceListWidthStorageKey); ok {
		if v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil {
			savedListWidth = clampInstanceListWidth(core.Points(v))
		}
	}

	savedPerfMonitor := false
	if raw, ok := cx.Storage().GetItem(perfMonitorStorageKey); ok {
		savedPerfMonitor = strings.TrimSpace(raw) == "true"
	}

	var savedHistory []historyInstance
	if raw, ok := cx.Storage().GetItem(instanceHistoryStorageKey); ok {
		_ = json.Unmarshal([]byte(raw), &savedHistory)
	}
	savedHistory = dedupeHistory(savedHistory)

	savedNotes := map[string]string{}
	if raw, ok := cx.Storage().GetItem(instanceNotesStorageKey); ok {
		_ = json.Unmarshal([]byte(raw), &savedNotes)
	}

	var savedPresets []apksim.LaunchPreset
	if raw, ok := cx.Storage().GetItem(presetsStorageKey); ok {
		if decoded, err := apksim.UnmarshalPresets(raw); err == nil {
			savedPresets = decoded
		}
	}

	serveCfg := savedServeConfig{
		Port:        "8765",
		Codec:       "auto",
		AllowLogcat: true,
	}
	if raw, ok := cx.Storage().GetItem(serveConfigStorageKey); ok {
		var decoded savedServeConfig
		if err := json.Unmarshal([]byte(raw), &decoded); err == nil {
			if strings.TrimSpace(decoded.Port) != "" {
				serveCfg.Port = strings.TrimSpace(decoded.Port)
			}
			switch strings.TrimSpace(decoded.Codec) {
			case "auto", "h264", "vp9", "jpeg":
				serveCfg.Codec = strings.TrimSpace(decoded.Codec)
			}
			serveCfg.Bitrate = strings.TrimSpace(decoded.Bitrate)
			serveCfg.Quality = strings.TrimSpace(decoded.Quality)
			serveCfg.AllowLogcat = decoded.AllowLogcat
		}
	}

	defaults := apksim.DefaultLaunchOptions()
	s := &appState{
		cx:            cx,
		env:           env,
		procs:         apksim.NewProcessManager(),
		serve:         apksim.NewServeManager(),
		section:         core.NewSignal(cx, navApps),
		instanceTab:       core.NewSignal(cx, "live"),
		instanceListWidth: core.NewSignal(cx, savedListWidth),
		perfMonitor:       core.NewSignal(cx, savedPerfMonitor),
		instanceNotes:     savedNotes,
		instanceNotesVer:  core.NewSignal(cx, 0),
		noteDialogKey:     core.NewSignal(cx, ""),
		noteDialogLabel:   core.NewSignal(cx, ""),
		noteDialogText:    core.NewSignal(cx, ""),
		launchSheetOpen: core.NewSignal(cx, false),
		appearance:      core.NewSignal(cx, savedAppear),
		uiLocale:        core.NewSignal(cx, savedLocale),
		search:          core.NewSignal(cx, ""),
		instances:     newSliceSignal(cx, []apksim.Instance{}),
		selectedPID:   core.NewSignal(cx, 0),
		instanceHistory:    newSliceSignal(cx, savedHistory),
		instanceFilter:     core.NewSignal(cx, "all"),
		selectedHistoryKey: core.NewSignal(cx, ""),
		lastSeenInsts:      map[int]apksim.Instance{},
		apps:          newSliceSignal(cx, []apksim.AppEntry{}),
		appSearch:     core.NewSignal(cx, ""),
		appsLoading:   core.NewSignal(cx, false),
		selectedAppKey:  core.NewSignal(cx, ""),
		multiSlotPrefix: core.NewSignal(cx, ""),
		multiFresh:      core.NewSignal(cx, false),
		slots:         newSliceSignal(cx, []apksim.SlotInfo{}),
		selectedSlot:  core.NewSignal(cx, ""),
		slotSearch:      core.NewSignal(cx, ""),
		slotFilter:      core.NewSignal(cx, "all"),
		selectedSlotPkg: core.NewSignal(cx, ""),
		slotsTab:      core.NewSignal(cx, "db"),
		databases:     newSliceSignal(cx, []apksim.DatabaseInfo{}),
		dbSearch:      core.NewSignal(cx, ""),
		selectedDB:    core.NewSignal(cx, ""),
		dbTables:      newSliceSignal(cx, []string{}),
		selectedTable: core.NewSignal(cx, ""),
		dbSQL:         core.NewSignal(cx, ""),
		dbResult:      core.NewSignal[*apksim.DBQueryResult](cx, nil),
		dbError:       core.NewSignal(cx, ""),
		liveActionsOpen: core.NewSignal(cx,true),
		dbReading:     core.NewSignal(cx, false),
		dbSelectedCell: core.NewSignal[*dbSelectedCell](cx, nil),
		dbColWidths:    map[string]core.Points{},
		dbColWidthsVer: core.NewSignal(cx, 0),
		launchTab:     core.NewSignal(cx, "general"),
		presets:       newSliceSignal(cx, savedPresets),
		presetName:    core.NewSignal(cx, ""),
		apkPath:        core.NewSignal(cx, ""),
		activity:       core.NewSignal(cx, ""),
		device:         core.NewSignal(cx, defaults.Device),
		fold:           core.NewSignal(cx, ""),
		fontScale:      core.NewSignal(cx, ""),
		engine:         core.NewSignal(cx, defaults.Engine),
		windowMode:     core.NewSignal(cx, defaults.WindowMode),
		floatOnTop:     core.NewSignal(cx, false),
		launchAppear:   core.NewSignal(cx, "system"),
		locale:         core.NewSignal(cx, ""),
		timezone:       core.NewSignal(cx, ""),
		adbMode:        core.NewSignal(cx, defaults.AdbMode),
		controlMode:    core.NewSignal(cx, defaults.ControlMode),
		dataSlots:      core.NewSignal(cx, ""),
		fresh:          core.NewSignal(cx, false),
		serial:         core.NewSignal(cx, ""),
		enableLogcat:   core.NewSignal(cx, false),
		networkProfile: core.NewSignal(cx, "normal"),
		noNetwork:      core.NewSignal(cx, false),
		noSandbox:      core.NewSignal(cx, false),
		noRelaunch:     core.NewSignal(cx, false),
		debugPort:      core.NewSignal(cx, ""),
		uiInspect:      core.NewSignal(cx, ""),
		recChannels:    core.NewSignal(cx, ""),
		anrTimeout:     core.NewSignal(cx, ""),
		timeoutSec:     core.NewSignal(cx, ""),
		moveSharedData: core.NewSignal(cx, false),
		skipLibraries:  newSliceSignal(cx, []string{}),
		newSkipLibrary: core.NewSignal(cx, ""),
		dataFiles:     newSliceSignal(cx, []string{}),
		sdcardFiles:   newSliceSignal(cx, []string{}),
		settings:      newSliceSignal(cx, []string{}),
		broadcasts:    newSliceSignal(cx, []string{}),
		newDataFile:   core.NewSignal(cx, ""),
		newSdcardFile: core.NewSignal(cx, ""),
		newSetting:    core.NewSignal(cx, ""),
		newBroadcast:  core.NewSignal(cx, ""),
		compatReport:  core.NewSignal[*apksim.CompatReport](cx, nil),
		compatLoading: core.NewSignal(cx, false),
		compatError:   core.NewSignal(cx, ""),
		pipeline:      newSliceSignal(cx, defaultPipeline()),
		controlCmd:    core.NewSignal(cx, "ping"),
		controlOutput: core.NewSignal(cx, ""),
		shotPath:      core.NewSignal(cx, ""),
		servePort:        core.NewSignal(cx, serveCfg.Port),
		serveCodec:       core.NewSignal(cx, serveCfg.Codec),
		serveBitrate:     core.NewSignal(cx, serveCfg.Bitrate),
		serveQuality:     core.NewSignal(cx, serveCfg.Quality),
		serveAllowLogcat: core.NewSignal(cx, serveCfg.AllowLogcat),
		serveRunning:     core.NewSignal(cx, false),
		serveURL:         core.NewSignal(cx, ""),
		serveLogs:        newSliceSignal(cx, []string{}),
		adbText:          core.NewSignal(cx, ""),
		adbURL:           core.NewSignal(cx, ""),
		adbLocalFile:     core.NewSignal(cx, ""),
		adbShellCmd:      core.NewSignal(cx, "getprop ro.build.version.release"),
		adbOutput:        core.NewSignal(cx, ""),
		logEntries:      newSliceSignal(cx, []apksim.LogEntry{}),
		logSelected:     map[int]bool{},
		logAnchor:       -1,
		logSelVer:       core.NewSignal(cx, 0),
		logFilter:       core.NewSignal(cx, ""),
		logSourceFilter: core.NewSignal(cx, "all"),
		logLevelFilter:  core.NewSignal(cx, "all"),
		logViewMode:     core.NewSignal(cx, "text"),
		logAutoCollect:  core.NewSignal(cx, true),
		logRunning:      core.NewSignal(cx, false),
		dragActive:    core.NewSignal(cx, false),
		notice:        core.NewSignal[*noticeMsg](cx, nil),
		confirm:       core.NewSignal[*confirmAction](cx, nil),
	}
	s.perfMonitorOn.Store(savedPerfMonitor)
	s.sectionOn.Store(navApps)
	s.instanceTabOn.Store("live")

	pollCtx, pollCancel := context.WithCancel(context.Background())
	cx.Cleanup(func() {
		pollCancel()
		if s.cancelDB != nil {
			s.cancelDB()
		}
		s.stopLogcat()
		s.serve.Stop()
		s.procs.ShutdownAll()
	})

	s.refresh()
	go s.autoRefreshInstances(pollCtx)
	return s
}

func defaultPipeline() []pipelineStep {
	return []pipelineStep{
		{Title: "compat 预检", Detail: "静态检查 ABI、16KB 页与缺失符号", State: stepReady},
		{Title: "分配数据槽", Detail: "default / instance-N / NAME-N", State: stepReady},
		{Title: "启动进程", Detail: "自动注入 TMPDIR=/tmp", State: stepReady},
		{Title: "首帧就绪", Detail: "等待 tmp/<PID>/first-frame", State: stepReady},
		{Title: "adb / control 就绪", Detail: "读取调试端口与控制口", State: stepReady},
	}
}

func (s *appState) setAppearance(a core.Appearance) {
	s.appearance.Set(a)
	s.cx.SetAppearance(a)
	val := "system"
	switch a {
	case core.AppearanceLight:
		val = "light"
	case core.AppearanceDark:
		val = "dark"
	}
	_ = s.cx.Storage().SetItem(appearanceStorageKey, val)
}

func clampInstanceListWidth(w core.Points) core.Points {
	if w < minInstanceListWidth {
		return minInstanceListWidth
	}
	if w > maxInstanceListWidth {
		return maxInstanceListWidth
	}
	return w
}

func (s *appState) setInstanceListWidth(w core.Points) {
	clamped := clampInstanceListWidth(w)
	s.instanceListWidth.Set(clamped)
	_ = s.cx.Storage().SetItem(instanceListWidthStorageKey, strconv.FormatFloat(float64(clamped), 'f', 0, 64))
}

func (s *appState) setPerfMonitor(enabled bool) {
	s.perfMonitor.Set(enabled)
	s.perfMonitorOn.Store(enabled)
	val := "false"
	if enabled {
		val = "true"
	}
	_ = s.cx.Storage().SetItem(perfMonitorStorageKey, val)
	if enabled && s.shouldCollectMetrics() {
		s.refresh()
	}
}

func (s *appState) setSection(id string) {
	s.section.Set(id)
	s.sectionOn.Store(id)
	if s.shouldCollectMetrics() {
		s.refresh()
	}
}

func (s *appState) setInstanceTab(tab string) {
	s.instanceTab.Set(tab)
	s.instanceTabOn.Store(tab)
	if s.shouldCollectMetrics() {
		s.refresh()
	}
}

func (s *appState) shouldCollectMetrics() bool {
	if !s.perfMonitorOn.Load() {
		return false
	}
	sec, _ := s.sectionOn.Load().(string)
	tab, _ := s.instanceTabOn.Load().(string)
	return sec == navInstances && tab == "overview"
}

func instanceNoteKey(pkg, apkName, slot string) string {
	id := strings.TrimSpace(pkg)
	if id == "" {
		id = strings.TrimSpace(apkName)
	}
	sl := strings.TrimSpace(slot)
	if sl == "" {
		sl = "default"
	}
	return id + ":" + sl
}

type instanceNoteEntry struct {
	Key  string
	Note string
}

func (s *appState) getInstanceNote(pkg, apkName, slot string) string {
	_ = s.instanceNotesVer.Get()
	return s.instanceNotes[instanceNoteKey(pkg, apkName, slot)]
}

func (s *appState) sortedInstanceNotes() []instanceNoteEntry {
	_ = s.instanceNotesVer.Get()
	out := make([]instanceNoteEntry, 0, len(s.instanceNotes))
	for k, v := range s.instanceNotes {
		if strings.TrimSpace(v) == "" {
			continue
		}
		out = append(out, instanceNoteEntry{Key: k, Note: v})
	}
	// Simple insertion sort to keep deterministic order without extra imports.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Key < out[j-1].Key; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func (s *appState) persistInstanceNotes() {
	if raw, err := json.Marshal(s.instanceNotes); err == nil {
		_ = s.cx.Storage().SetItem(instanceNotesStorageKey, string(raw))
	}
	s.instanceNotesVer.Update(func(n int) int { return n + 1 })
}

func (s *appState) openNoteEditor(key, label string) {
	s.noteDialogKey.Set(key)
	s.noteDialogLabel.Set(label)
	s.noteDialogText.Set(s.instanceNotes[key])
}

func (s *appState) saveNoteDialog() {
	key := s.noteDialogKey.GetUntracked()
	if key == "" {
		return
	}
	text := strings.TrimSpace(s.noteDialogText.GetUntracked())
	if text == "" {
		delete(s.instanceNotes, key)
	} else {
		s.instanceNotes[key] = text
	}
	s.persistInstanceNotes()
	s.noteDialogKey.Set("")
	s.showNotice(ui.ToastSuccess, s.t("已保存实例备注"), key)
}

func (s *appState) deleteInstanceNote(key string) {
	if _, ok := s.instanceNotes[key]; !ok {
		return
	}
	delete(s.instanceNotes, key)
	s.persistInstanceNotes()
	s.showNotice(ui.ToastSuccess, s.t("已删除实例备注"), key)
}

func (s *appState) showNotice(kind ui.ToastType, title, detail string) {
	s.noticeSeq++
	seq := s.noticeSeq
	s.notice.Set(&noticeMsg{Kind: kind, Title: title, Detail: detail})
	delay := 2800 * time.Millisecond
	if kind == ui.ToastWarning || kind == ui.ToastError {
		delay = 5 * time.Second
	}
	time.AfterFunc(delay, func() {
		s.cx.Post(func() {
			if s.noticeSeq == seq {
				s.notice.Set(nil)
			}
		})
	})
}

func dedupeHistory(list []historyInstance) []historyInstance {
	if len(list) <= 1 {
		return list
	}
	seen := make(map[string]bool, len(list))
	out := make([]historyInstance, 0, len(list))
	for _, h := range list {
		k := instanceNoteKey(h.Package, h.APKName, h.Slot)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, h)
	}
	return out
}

func (s *appState) persistHistory(list []historyInstance) {
	list = dedupeHistory(list)
	if len(list) > maxInstanceHistory {
		list = list[:maxInstanceHistory]
	}
	if raw, err := json.Marshal(list); err == nil {
		_ = s.cx.Storage().SetItem(instanceHistoryStorageKey, string(raw))
	}
	s.instanceHistory.Set(list)
}

func (s *appState) recordStoppedInstances(current []apksim.Instance) {
	curMap := make(map[int]apksim.Instance, len(current))
	for _, it := range current {
		curMap[it.PID] = it
	}
	var stopped []historyInstance
	nowStr := time.Now().Format("01-02 15:04")
	s.seenInstMu.Lock()
	for pid, prev := range s.lastSeenInsts {
		if _, alive := curMap[pid]; !alive {
			stopped = append(stopped, historyInstance{
				PID:         prev.PID,
				Package:     prev.Package,
				APK:         prev.APK,
				APKName:     prev.APKName,
				Slot:        prev.Slot,
				Device:      prev.Device,
				AdbSerial:   prev.AdbSerial,
				ControlPort: prev.ControlPort,
				Uptime:      prev.Uptime,
				StoppedAt:   nowStr,
			})
		}
	}
	s.lastSeenInsts = curMap
	s.seenInstMu.Unlock()
	if len(stopped) == 0 {
		return
	}
	existing := s.instanceHistory.GetUntracked()
	next := make([]historyInstance, 0, len(stopped)+len(existing))
	next = append(next, stopped...)
	next = append(next, existing...)
	s.persistHistory(next)
}

func (s *appState) filteredHistory() []historyInstance {
	q := strings.ToLower(strings.TrimSpace(s.search.Get()))
	all := s.instanceHistory.Get()
	if q == "" {
		return all
	}
	var out []historyInstance
	for _, h := range all {
		hay := strings.ToLower(fmt.Sprintf("%d %s %s %s %s %s", h.PID, h.APKName, h.Package, h.Slot, h.Device, h.AdbSerial))
		if strings.Contains(hay, q) {
			out = append(out, h)
		}
	}
	return out
}

func (s *appState) selectedHistory() *historyInstance {
	key := s.selectedHistoryKey.Get()
	if key == "" {
		return nil
	}
	for _, h := range s.instanceHistory.Get() {
		if h.key() == key {
			c := h
			return &c
		}
	}
	return nil
}

func (s *appState) selectedHistoryUntracked() *historyInstance {
	key := s.selectedHistoryKey.GetUntracked()
	if key == "" {
		return nil
	}
	for _, h := range s.instanceHistory.GetUntracked() {
		if h.key() == key {
			c := h
			return &c
		}
	}
	return nil
}

func (s *appState) selectHistoryItem(h historyInstance) {
	s.selectedPID.Set(0)
	s.selectedHistoryKey.Set(h.key())
}

func (s *appState) removeHistoryItem(key string) {
	cur := s.instanceHistory.GetUntracked()
	next := make([]historyInstance, 0, len(cur))
	for _, h := range cur {
		if h.key() != key {
			next = append(next, h)
		}
	}
	if s.selectedHistoryKey.GetUntracked() == key {
		s.selectedHistoryKey.Set("")
	}
	s.persistHistory(next)
}

func (s *appState) clearHistory() {
	s.selectedHistoryKey.Set("")
	s.persistHistory([]historyInstance{})
}

func (s *appState) prepareHistoryLaunchFormWithSlot(h historyInstance, slotPrefix string, overrideSlot bool) bool {
	s.resetLaunchForm()
	apk := h.APK
	if apk == "" {
		if found := s.findAppEntry(h.Package, h.APK, h.APKName); found != nil {
			apk = found.APKPath
		}
	}
	if apk != "" {
		s.apkPath.Set(apk)
	}
	if h.Device != "" {
		s.device.Set(h.Device)
	}
	if overrideSlot {
		trimmed := strings.TrimSpace(slotPrefix)
		if trimmed == "" || apksim.IsValidSlotPrefix(trimmed) {
			s.dataSlots.Set(trimmed)
		}
	} else if h.Slot != "" {
		prefix := apksim.SlotPrefix(h.Slot)
		if apksim.IsValidSlotPrefix(prefix) {
			s.dataSlots.Set(prefix)
		}
	}
	return apk != ""
}

func (s *appState) prepareHistoryLaunchForm(h historyInstance) bool {
	return s.prepareHistoryLaunchFormWithSlot(h, "", false)
}

func (s *appState) relaunchHistoryItem(h historyInstance) {
	if !s.prepareHistoryLaunchForm(h) {
		s.showNotice(ui.ToastWarning, s.t("缺少 APK 路径"), s.t("未能自动匹配该历史实例的 APK，请手动选择后再启动。"))
		s.openLaunchSheet("general")
		return
	}
	s.startOne(s.currentLaunchOptions())
}

func (s *appState) relaunchHistoryItemWithSlot(h historyInstance, slotPrefix string) {
	if !s.prepareHistoryLaunchFormWithSlot(h, slotPrefix, true) {
		s.showNotice(ui.ToastWarning, s.t("缺少 APK 路径"), s.t("未能自动匹配该历史实例的 APK，请手动选择后再启动。"))
		s.openLaunchSheet("general")
		return
	}
	s.startOne(s.currentLaunchOptions())
}

func (s *appState) editHistoryLaunchParams(h historyInstance) {
	s.prepareHistoryLaunchForm(h)
	s.openLaunchSheet("general")
}

func (s *appState) persistPresets(list []apksim.LaunchPreset) {
	raw, err := apksim.MarshalPresets(list)
	if err != nil {
		s.showNotice(ui.ToastError, s.t("保存预设失败"), err.Error())
		return
	}
	if err := s.cx.Storage().SetItem(presetsStorageKey, raw); err != nil {
		s.showNotice(ui.ToastError, s.t("写入预设存储失败"), err.Error())
		return
	}
	s.presets.Set(list)
	s.refreshApps()
}

func (s *appState) quickSavePreset() {
	opts := s.currentLaunchOptions()
	apk := strings.TrimSpace(opts.APK)
	if apk == "" {
		s.showNotice(ui.ToastWarning, s.t("缺少 APK 路径"), s.t("请先填写 APK / splits 目录路径再保存。"))
		return
	}
	name := strings.TrimSpace(s.presetName.GetUntracked())
	if name == "" {
		for _, p := range s.presets.GetUntracked() {
			if filepath.Clean(strings.TrimSpace(p.Options.APK)) == filepath.Clean(apk) {
				name = p.Name
				break
			}
		}
	}
	next, saved := apksim.UpsertPreset(s.presets.GetUntracked(), name, opts, time.Now())
	s.persistPresets(next)
	s.showNotice(ui.ToastSuccess, s.t("已保存启动配置"), saved.Name)
}

func (s *appState) applyPreset(p apksim.LaunchPreset) {
	s.applyPresetSilent(p)
	s.showNotice(ui.ToastInfo, s.t("已载入预设"), p.Name)
}

func (s *appState) resetLaunchForm() {
	d := apksim.DefaultLaunchOptions()
	s.presetName.Set("")
	s.apkPath.Set("")
	s.activity.Set("")
	s.device.Set(d.Device)
	s.fold.Set("")
	s.fontScale.Set("")
	s.engine.Set(d.Engine)
	s.windowMode.Set(d.WindowMode)
	s.floatOnTop.Set(false)
	s.launchAppear.Set("system")
	s.locale.Set("")
	s.timezone.Set("")
	s.adbMode.Set(d.AdbMode)
	s.controlMode.Set(d.ControlMode)
	s.dataSlots.Set("")
	s.fresh.Set(false)
	s.serial.Set("")
	s.enableLogcat.Set(false)
	s.networkProfile.Set("normal")
	s.noNetwork.Set(false)
	s.noSandbox.Set(false)
	s.noRelaunch.Set(false)
	s.debugPort.Set("")
	s.uiInspect.Set("")
	s.recChannels.Set("")
	s.anrTimeout.Set("")
	s.timeoutSec.Set("")
	s.moveSharedData.Set(false)
	s.skipLibraries.Set([]string{})
	s.newSkipLibrary.Set("")
	s.dataFiles.Set([]string{})
	s.sdcardFiles.Set([]string{})
	s.settings.Set([]string{})
	s.broadcasts.Set([]string{})
	s.newDataFile.Set("")
	s.newSdcardFile.Set("")
	s.newSetting.Set("")
	s.newBroadcast.Set("")
	s.compatReport.Set(nil)
	s.compatLoading.Set(false)
	s.compatError.Set("")
}

func (s *appState) applyPresetSilent(p apksim.LaunchPreset) {
	o := p.Options
	appear := o.Appearance
	if appear == "" {
		appear = "system"
	}
	s.apkPath.Set(o.APK)
	s.activity.Set(o.Activity)
	s.device.Set(o.Device)
	s.fold.Set(o.Fold)
	s.fontScale.Set(o.FontScale)
	s.engine.Set(apksim.NormalizeEngine(o.Engine))
	s.windowMode.Set(o.WindowMode)
	s.floatOnTop.Set(o.FloatOnTop)
	s.launchAppear.Set(appear)
	s.locale.Set(o.Locale)
	s.timezone.Set(o.Timezone)
	s.adbMode.Set(o.AdbMode)
	s.controlMode.Set(o.ControlMode)
	s.dataSlots.Set(o.DataSlots)
	s.fresh.Set(o.Fresh)
	s.serial.Set(o.Serial)
	s.enableLogcat.Set(o.EnableLogcat)
	netProf := o.NetworkProfile
	if netProf == "" {
		netProf = "normal"
	}
	s.networkProfile.Set(netProf)
	s.noNetwork.Set(o.NoNetwork)
	s.noSandbox.Set(o.NoSandbox)
	s.noRelaunch.Set(o.NoRelaunch)
	s.debugPort.Set(o.DebugPort)
	s.uiInspect.Set(o.UIInspect)
	s.recChannels.Set(o.RecChannels)
	s.anrTimeout.Set(o.AnrTimeout)
	s.timeoutSec.Set(o.TimeoutSec)
	s.moveSharedData.Set(o.MoveSharedData)
	s.skipLibraries.Set(append([]string{}, o.SkipLibraries...))
	s.dataFiles.Set(append([]string{}, o.DataFiles...))
	s.sdcardFiles.Set(append([]string{}, o.SdcardFiles...))
	s.settings.Set(append([]string{}, o.Settings...))
	s.broadcasts.Set(append([]string{}, o.Broadcasts...))
	s.newSkipLibrary.Set("")
	s.newDataFile.Set("")
	s.newSdcardFile.Set("")
	s.newSetting.Set("")
	s.newBroadcast.Set("")
	s.compatReport.Set(nil)
	s.compatLoading.Set(false)
	s.compatError.Set("")
}

func (s *appState) launchPreset(p apksim.LaunchPreset) {
	s.applyPreset(p)
	s.launchWithConfirm(p.Options)
}

func (s *appState) requestDeletePreset(p apksim.LaunchPreset) {
	s.confirm.Set(&confirmAction{
		Title:       s.t("确认删除启动预设"),
		Description: fmt.Sprintf(s.t("将删除预设「%s」（不影响任何数据槽或 APK 文件）。"), p.Name),
		ActionLabel: s.t("删除预设"),
		Danger:      true,
		Run: func() {
			next := apksim.DeletePreset(s.presets.GetUntracked(), p.ID)
			s.persistPresets(next)
			s.showNotice(ui.ToastSuccess, s.t("已删除预设"), p.Name)
		},
	})
}

func (s *appState) openLaunchSheet(tab string) {
	if tab != "" {
		s.launchTab.Set(tab)
	}
	s.launchSheetOpen.Set(true)
}

func (s *appState) handleFileDrop(uris []string) {
	s.dragActive.Set(false)
	path, err := apksim.ResolveDroppedAPK(uris)
	if err != nil {
		s.showNotice(ui.ToastWarning, s.t("无法识别拖拽文件"), err.Error())
		return
	}
	s.resetLaunchForm()
	s.apkPath.Set(path)
	s.openLaunchSheet("compat")
	s.runCompat()
}

func (s *appState) trackMenuOpen(open bool, _ base.Reason) {
	if open {
		s.openMenuCount++
		return
	}
	if s.openMenuCount > 0 {
		s.openMenuCount--
	}
	if s.openMenuCount == 0 && s.pendingInstances != nil {
		insts := s.pendingInstances
		s.pendingInstances = nil
		s.applyAutoRefreshedInstances(insts)
	}
}

func (s *appState) applyAutoRefreshedInstances(insts []apksim.Instance) {
	s.recordStoppedInstances(insts)
	prev := s.instances.GetUntracked()
	if instancesSignature(prev) == instancesSignature(insts) {
		return
	}
	structChanged := instancesStructureSignature(prev) != instancesStructureSignature(insts)
	s.instances.Set(insts)
	if structChanged {
		s.refreshAppsFrom(insts, s.slots.GetUntracked())
	}
	if sel := s.selectedPID.GetUntracked(); sel != 0 {
		found := false
		for _, it := range insts {
			if it.PID == sel {
				found = true
				break
			}
		}
		if !found {
			s.selectedPID.Set(0)
		}
	}
	if s.selectedPID.GetUntracked() == 0 && len(insts) > 0 && s.selectedHistoryKey.GetUntracked() == "" {
		s.selectedPID.Set(insts[0].PID)
	}
	s.ensureLogcatForSelected()
}

func (s *appState) autoRefreshInstances(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			insts := apksim.ListInstancesWithMetrics(s.env, s.shouldCollectMetrics())
			managed := s.procs.ManagedPIDs()
			for i := range insts {
				insts[i].Managed = managed[insts[i].PID]
			}
			s.cx.Post(func() {
				if s.openMenuCount > 0 {
					s.pendingInstances = insts
					return
				}
				s.applyAutoRefreshedInstances(insts)
			})
		}
	}
}

func instancesSignature(list []apksim.Instance) string {
	var b strings.Builder
	for _, it := range list {
		fmt.Fprintf(&b, "%d:%s:%t:%d:%d:%s:%t:%.1f:%.0f|", it.PID, it.Status, it.FirstFrame, it.AdbPort, it.ControlPort, it.Uptime, it.HasMetrics, it.CPUPercent, it.MemoryMiB)
	}
	return b.String()
}

func instancesStructureSignature(list []apksim.Instance) string {
	var b strings.Builder
	for _, it := range list {
		fmt.Fprintf(&b, "%d:%s:%s:%s:%s:%t:%d:%d|", it.PID, it.Package, it.APKName, it.Slot, it.Status, it.FirstFrame, it.AdbPort, it.ControlPort)
	}
	return b.String()
}

func (s *appState) refresh() {
	collectMetrics := s.shouldCollectMetrics()
	go func() {
		insts := apksim.ListInstancesWithMetrics(s.env, collectMetrics)
		slots := apksim.ListSlots(s.env)
		dbs := apksim.ListDatabases(s.env)
		managed := s.procs.ManagedPIDs()
		for i := range insts {
			insts[i].Managed = managed[insts[i].PID]
		}
		s.cx.Post(func() {
			s.recordStoppedInstances(insts)
			s.instances.Set(insts)
			s.slots.Set(slots)
			s.databases.Set(dbs)
			if selDB := s.selectedDB.GetUntracked(); selDB != "" {
				found := false
				for _, d := range dbs {
					if d.Path == selDB {
						found = true
						break
					}
				}
				if !found {
					s.selectDatabase("")
				}
			}
			s.refreshAppsFrom(insts, slots)
			if sel := s.selectedPID.GetUntracked(); sel != 0 {
				found := false
				for _, it := range insts {
					if it.PID == sel {
						found = true
						break
					}
				}
				if !found {
					s.selectedPID.Set(0)
				}
			}
			if s.selectedPID.GetUntracked() == 0 && len(insts) > 0 {
				s.selectedPID.Set(insts[0].PID)
			}
			s.ensureLogcatForSelected()
		})
	}()
}

func (s *appState) refreshApps() {
	s.refreshAppsFrom(s.instances.GetUntracked(), s.slots.GetUntracked())
}

func (s *appState) refreshAppsFrom(insts []apksim.Instance, slots []apksim.SlotInfo) {
	presets := append([]apksim.LaunchPreset{}, s.presets.GetUntracked()...)
	s.appsLoading.Set(true)
	go func() {
		list := apksim.CollectApps(s.env, presets, insts, slots)
		s.cx.Post(func() {
			s.apps.Set(list)
			s.appsLoading.Set(false)
			if key := s.selectedAppKey.GetUntracked(); key != "" {
				found := false
				for _, it := range list {
					if it.APKPath == key {
						found = true
						break
					}
				}
				if !found {
					s.selectedAppKey.Set("")
				}
			}
			if s.selectedAppKey.GetUntracked() == "" && len(list) > 0 {
				s.selectedAppKey.Set(list[0].APKPath)
			}
		})
	}()
}

func (s *appState) filteredApps() []apksim.AppEntry {
	q := strings.ToLower(strings.TrimSpace(s.appSearch.Get()))
	all := s.apps.Get()
	if q == "" {
		return all
	}
	var out []apksim.AppEntry
	for _, it := range all {
		hay := strings.ToLower(it.Label + " " + it.Package + " " + it.APKPath + " " + it.PresetName)
		if strings.Contains(hay, q) {
			out = append(out, it)
		}
	}
	return out
}

func (s *appState) findPresetByID(id string) (apksim.LaunchPreset, bool) {
	for _, p := range s.presets.GetUntracked() {
		if p.ID == id {
			return p, true
		}
	}
	return apksim.LaunchPreset{}, false
}

func (s *appState) configureAppEntry(app apksim.AppEntry) {
	if app.PresetID != "" {
		if p, ok := s.findPresetByID(app.PresetID); ok {
			s.applyPresetSilent(p)
			s.presetName.Set(p.Name)
			s.openLaunchSheet("general")
			return
		}
	}
	s.resetLaunchForm()
	s.apkPath.Set(app.APKPath)
	if app.LaunchActivity != "" {
		s.activity.Set(app.LaunchActivity)
	}
	s.openLaunchSheet("general")
}

func (s *appState) selectedApp() *apksim.AppEntry {
	key := s.selectedAppKey.Get()
	if key == "" {
		return nil
	}
	for _, it := range s.apps.Get() {
		if it.APKPath == key {
			c := it
			return &c
		}
	}
	return nil
}

func (s *appState) instancesForApp(app apksim.AppEntry) []apksim.Instance {
	appClean := filepath.Clean(strings.TrimSpace(app.APKPath))
	var out []apksim.Instance
	for _, inst := range s.instances.Get() {
		if app.Package != "" && inst.Package != "" && inst.Package == app.Package {
			out = append(out, inst)
			continue
		}
		if appClean != "." && appClean != "" && filepath.Clean(strings.TrimSpace(inst.APK)) == appClean {
			out = append(out, inst)
		}
	}
	return out
}

func (s *appState) slotsForApp(app apksim.AppEntry) []apksim.SlotInfo {
	if app.Package == "" {
		return nil
	}
	var out []apksim.SlotInfo
	for _, sl := range s.slots.Get() {
		if sl.Package == app.Package {
			out = append(out, sl)
		}
	}
	return out
}

func (s *appState) buildAppLaunchOptions(app apksim.AppEntry) apksim.LaunchOptions {
	if app.PresetID != "" {
		if p, ok := s.findPresetByID(app.PresetID); ok {
			return p.Options
		}
	}
	opts := apksim.DefaultLaunchOptions()
	opts.APK = app.APKPath
	opts.Activity = app.LaunchActivity
	return opts
}

func (s *appState) launchNewAppInstance(app apksim.AppEntry, slotPrefix string, fresh bool) {
	opts := s.buildAppLaunchOptions(app)
	trimmed := strings.TrimSpace(slotPrefix)
	if trimmed != "" {
		if !apksim.IsValidSlotPrefix(trimmed) {
			s.showNotice(ui.ToastWarning, s.t("数据槽前缀无效"), s.t("请使用小写字母开头、仅含 [a-z0-9] 且长度 1-16 的名称（例如 dev1），不要包含连字符。"))
			return
		}
		opts.DataSlots = trimmed
	}
	opts.Fresh = fresh
	s.apkPath.Set(opts.APK)
	s.activity.Set(opts.Activity)
	s.dataSlots.Set(opts.DataSlots)
	s.fresh.Set(opts.Fresh)
	s.launchWithConfirm(opts)
}

func (s *appState) launchAppInSlot(app apksim.AppEntry, slot apksim.SlotInfo) {
	opts := s.buildAppLaunchOptions(app)
	prefix := apksim.SlotPrefix(slot.Name)
	opts.DataSlots = prefix
	opts.Fresh = false
	s.apkPath.Set(opts.APK)
	s.activity.Set(opts.Activity)
	s.dataSlots.Set(opts.DataSlots)
	s.fresh.Set(false)
	if prefix == "" && slot.Name != "" && slot.Name != "default" && !strings.HasPrefix(slot.Name, "instance-") {
		s.showNotice(ui.ToastInfo, s.t("使用默认槽池启动"), fmt.Sprintf(s.t("槽名 %s 不符合 --data-slots 前缀规则，已改用默认槽池。"), slot.Name))
	}
	s.launchWithConfirm(opts)
}

func (s *appState) requestStopAllForApp(app apksim.AppEntry, insts []apksim.Instance) {
	if len(insts) == 0 {
		return
	}
	s.confirm.Set(&confirmAction{
		Title:       fmt.Sprintf(s.t("确认停止 %s 的全部 %d 个实例"), app.Label, len(insts)),
		Description: s.t("将逐个通过 adb emu kill 或控制口 quit 安全退出（不会调用裸 pkill java），未落盘状态可能丢失。"),
		ActionLabel: s.t("停止全部"),
		Danger:      true,
		Run: func() {
			go func() {
				stopped := 0
				var firstErr error
				for _, inst := range insts {
					if _, err := apksim.StopInstance(s.env, inst); err != nil {
						if firstErr == nil {
							firstErr = err
						}
					} else {
						stopped++
					}
				}
				s.cx.Post(func() {
					if firstErr != nil {
						s.showNotice(ui.ToastWarning, fmt.Sprintf(s.t("已停止 %d/%d 个实例"), stopped, len(insts)), firstErr.Error())
					} else {
						s.showNotice(ui.ToastSuccess, s.t("已发送全部停止指令"), fmt.Sprintf(s.t("%s（共 %d 个实例）"), app.Label, stopped))
					}
					time.AfterFunc(800*time.Millisecond, s.refresh)
				})
			}()
		},
	})
}

func (s *appState) launchAppEntry(app apksim.AppEntry) {
	if app.PresetID != "" {
		if p, ok := s.findPresetByID(app.PresetID); ok {
			s.launchPreset(p)
			return
		}
	}
	opts := apksim.DefaultLaunchOptions()
	opts.APK = app.APKPath
	opts.Activity = app.LaunchActivity
	s.apkPath.Set(opts.APK)
	s.activity.Set(opts.Activity)
	s.launchWithConfirm(opts)
}

func (s *appState) findAppEntry(pkg, apkPath, apkName string) *apksim.AppEntry {
	apps := s.apps.GetUntracked()
	for i := range apps {
		a := &apps[i]
		if apkPath != "" && a.APKPath == apkPath {
			return a
		}
	}
	if pkg != "" {
		for i := range apps {
			a := &apps[i]
			if a.Package != "" && a.Package == pkg {
				return a
			}
		}
	}
	if apkName != "" {
		for i := range apps {
			a := &apps[i]
			if filepath.Base(a.APKPath) == apkName {
				return a
			}
		}
	}
	return nil
}

func (s *appState) selectedInstance() *apksim.Instance {
	pid := s.selectedPID.Get()
	for _, it := range s.instances.Get() {
		if it.PID == pid {
			c := it
			return &c
		}
	}
	return nil
}

func (s *appState) selectedInstanceUntracked() *apksim.Instance {
	pid := s.selectedPID.GetUntracked()
	for _, it := range s.instances.GetUntracked() {
		if it.PID == pid {
			c := it
			return &c
		}
	}
	return nil
}

func (s *appState) filteredInstances() []apksim.Instance {
	q := strings.ToLower(strings.TrimSpace(s.search.Get()))
	all := s.instances.Get()
	if q == "" {
		return all
	}
	var out []apksim.Instance
	for _, it := range all {
		hay := strings.ToLower(fmt.Sprintf("%d %s %s %s %s %s", it.PID, it.APKName, it.Package, it.Slot, it.Owner, it.AdbSerial))
		if strings.Contains(hay, q) {
			out = append(out, it)
		}
	}
	return out
}

func (s *appState) currentLaunchOptions() apksim.LaunchOptions {
	return apksim.LaunchOptions{
		APK:            s.apkPath.GetUntracked(),
		Activity:       s.activity.GetUntracked(),
		Device:         s.device.GetUntracked(),
		Fold:           s.fold.GetUntracked(),
		FontScale:      s.fontScale.GetUntracked(),
		Engine:         apksim.NormalizeEngine(s.engine.GetUntracked()),
		WindowMode:     s.windowMode.GetUntracked(),
		FloatOnTop:     s.floatOnTop.GetUntracked(),
		Appearance:     s.launchAppear.GetUntracked(),
		Locale:         s.locale.GetUntracked(),
		Timezone:       s.timezone.GetUntracked(),
		AdbMode:        s.adbMode.GetUntracked(),
		ControlMode:    s.controlMode.GetUntracked(),
		DataSlots:      s.dataSlots.GetUntracked(),
		Fresh:          s.fresh.GetUntracked(),
		Serial:         s.serial.GetUntracked(),
		EnableLogcat:   s.enableLogcat.GetUntracked(),
		NetworkProfile: s.networkProfile.GetUntracked(),
		NoNetwork:      s.noNetwork.GetUntracked(),
		NoSandbox:      s.noSandbox.GetUntracked(),
		NoRelaunch:     s.noRelaunch.GetUntracked(),
		DebugPort:      s.debugPort.GetUntracked(),
		UIInspect:      s.uiInspect.GetUntracked(),
		RecChannels:    s.recChannels.GetUntracked(),
		AnrTimeout:     s.anrTimeout.GetUntracked(),
		TimeoutSec:     s.timeoutSec.GetUntracked(),
		MoveSharedData: s.moveSharedData.GetUntracked(),
		SkipLibraries:  append([]string{}, s.skipLibraries.GetUntracked()...),
		DataFiles:      append([]string{}, s.dataFiles.GetUntracked()...),
		SdcardFiles:    append([]string{}, s.sdcardFiles.GetUntracked()...),
		Settings:       append([]string{}, s.settings.GetUntracked()...),
		Broadcasts:     append([]string{}, s.broadcasts.GetUntracked()...),
	}
}

func (s *appState) runCompat() {
	apk := strings.TrimSpace(s.apkPath.GetUntracked())
	if apk == "" {
		s.showNotice(ui.ToastWarning, s.t("缺少 APK 路径"), s.t("请先填写 APK / .apks / .xapk / splits 目录路径。"))
		return
	}
	s.compatLoading.Set(true)
	s.compatError.Set("")
	s.updatePipeline(0, stepRunning, s.t("正在执行 compat --json"), "")
	go func() {
		report, err := apksim.RunCompat(context.Background(), s.env, apk)
		s.cx.Post(func() {
			s.compatLoading.Set(false)
			if err != nil {
				s.compatError.Set(err.Error())
				s.updatePipeline(0, stepFailed, s.t("静态预检出错"), err.Error())
				s.showNotice(ui.ToastError, s.t("compat 预检失败"), err.Error())
				return
			}
			s.compatReport.Set(report)
			s.updatePipeline(0, stepDone, fmt.Sprintf("%s · min API %d / target %d", report.Package, report.MinSDK, report.TargetSDK), "")
		})
	}()
}

func (s *appState) updatePipeline(idx int, state uint8, detail, errMsg string) {
	steps := append([]pipelineStep{}, s.pipeline.GetUntracked()...)
	if idx < 0 || idx >= len(steps) {
		return
	}
	steps[idx].State = state
	if detail != "" {
		steps[idx].Detail = detail
	}
	steps[idx].Error = errMsg
	s.pipeline.Set(steps)
}

func (s *appState) launchWithConfirm(opts apksim.LaunchOptions) {
	if strings.TrimSpace(opts.APK) == "" {
		s.showNotice(ui.ToastWarning, s.t("缺少 APK 路径"), s.t("请先填写 APK 路径再启动。"))
		return
	}
	if opts.Fresh {
		slotDesc := "default / instance-N"
		if opts.DataSlots != "" {
			slotDesc = opts.DataSlots + "-N"
		}
		s.confirm.Set(&confirmAction{
			Title:       s.t("确认带 --fresh 启动"),
			Description: fmt.Sprintf(s.t("将清空本次分配的数据槽（%s）内的 app 数据、/sdcard 和 Settings；其它槽不受影响。"), slotDesc),
			ActionLabel: s.t("清空并启动"),
			Danger:      true,
			Run:         func() { s.startOne(opts) },
		})
		return
	}
	s.startOne(opts)
}

func (s *appState) startOne(opts apksim.LaunchOptions) {
	s.pipeline.Set(defaultPipeline())
	slotName := "auto (default/instance-N)"
	if opts.DataSlots != "" {
		slotName = opts.DataSlots + "-N"
	}
	s.updatePipeline(1, stepDone, s.t("目标数据槽: ")+slotName, "")
	s.updatePipeline(2, stepRunning, s.t("正在启动 apksim 子进程"), "")

	mp, err := s.procs.Start(s.env, opts, func(line string) {
		s.appendLogSource(apksim.LogSourceProcess, line)
	}, func(pid int, waitErr error) {
		s.cx.Post(func() {
			if waitErr != nil {
				s.showNotice(ui.ToastWarning, fmt.Sprintf(s.t("实例 %d 已退出"), pid), waitErr.Error())
			}
			s.refresh()
		})
	})
	if err != nil {
		s.updatePipeline(2, stepFailed, s.t("启动失败"), err.Error())
		s.showNotice(ui.ToastError, s.t("启动失败"), err.Error())
		return
	}

	s.updatePipeline(2, stepDone, fmt.Sprintf(s.t("PID %d 已启动"), mp.PID), "")
	s.updatePipeline(3, stepRunning, s.t("等待首帧标记文件"), "")
	s.updatePipeline(4, stepRunning, s.t("等待端口写入"), "")
	s.launchSheetOpen.Set(false)
	s.setSection(navInstances)
	s.setInstanceTab("logs")

	go s.pollStartup(mp.PID)
}

func (s *appState) pollStartup(pid int) {
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		insts := apksim.ListInstances(s.env)
		var matched *apksim.Instance
		for i := range insts {
			if insts[i].PID == pid {
				matched = &insts[i]
				break
			}
		}
		if matched != nil {
			m := *matched
			s.cx.Post(func() {
				s.selectedPID.Set(m.PID)
				if m.FirstFrame {
					s.updatePipeline(3, stepDone, s.t("首帧已就绪"), "")
				}
				if m.AdbPort > 0 || m.ControlPort > 0 {
					s.updatePipeline(4, stepDone, fmt.Sprintf("adb:%d control:%d", m.AdbPort, m.ControlPort), "")
				}
				s.refresh()
			})
			if m.FirstFrame && (m.AdbPort > 0 || m.ControlPort > 0) {
				return
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	s.cx.Post(func() {
		s.updatePipeline(3, stepFailed, s.t("首帧等待超时"), s.t("请检查 logcat 或 --timeout / 兼容性报告"))
		steps := s.pipeline.GetUntracked()
		if len(steps) > 4 && steps[4].State == stepRunning {
			s.updatePipeline(4, stepSkipped, s.t("已跳过（首帧超时）"), "")
		}
		s.refresh()
	})
}

func (s *appState) requestStop(inst apksim.Instance) {
	method := s.t("控制口 quit")
	if strings.HasPrefix(inst.AdbSerial, "emulator-") {
		method = fmt.Sprintf("adb -s %s emu kill", inst.AdbSerial)
	}
	s.confirm.Set(&confirmAction{
		Title:       fmt.Sprintf(s.t("确认停止实例 PID %d"), inst.PID),
		Description: fmt.Sprintf(s.t("将通过 %s 安全退出 %s（不会调用裸 pkill java），该实例未落盘状态可能丢失。"), method, inst.APKName),
		ActionLabel: s.t("停止实例"),
		Danger:      true,
		Run: func() {
			go func() {
				msg, err := apksim.StopInstance(s.env, inst)
				s.cx.Post(func() {
					if err != nil {
						s.showNotice(ui.ToastError, s.t("停止失败"), err.Error())
						return
					}
					s.showNotice(ui.ToastSuccess, s.t("已发送停止指令"), msg)
					time.AfterFunc(800*time.Millisecond, s.refresh)
				})
			}()
		},
	})
}

func (s *appState) requestDeleteSlot(slot apksim.SlotInfo) {
	s.confirm.Set(&confirmAction{
		Title:       fmt.Sprintf(s.t("确认删除数据槽 %s/%s"), slot.Package, slot.Name),
		Description: s.t("将永久删除该槽目录及其配套 .device 目录（/sdcard 与 Settings）。此操作不可恢复，其它槽不受影响。"),
		ActionLabel: s.t("删除数据槽"),
		Danger:      true,
		Run: func() {
			if err := apksim.DeleteSlot(slot); err != nil {
				s.showNotice(ui.ToastError, s.t("删除失败"), err.Error())
				return
			}
			s.showNotice(ui.ToastSuccess, s.t("已删除数据槽"), slot.Path)
			s.refresh()
		},
	})
}

func (s *appState) sendControlCommand(cmd string) {
	inst := s.selectedInstance()
	if inst == nil || inst.ControlPort == 0 {
		s.showNotice(ui.ToastWarning, s.t("无可用控制口"), s.t("请先选中一个启用了 --control 的运行中实例。"))
		return
	}
	s.controlCmd.Set(cmd)
	go func() {
		reply, err := apksim.SendControl(inst.ControlPort, cmd, 15*time.Second)
		s.cx.Post(func() {
			if err != nil {
				msg := "error: " + err.Error()
				s.controlOutput.Set(msg)
				s.appendLogSource(apksim.LogSourceControl, msg)
				return
			}
			s.controlOutput.Set(fmt.Sprintf("> %s\n%s", cmd, reply))
			s.appendLogSource(apksim.LogSourceControl, fmt.Sprintf("> %s => %s", cmd, strings.ReplaceAll(strings.TrimSpace(reply), "\n", " | ")))
			if cmd == "quit" {
				time.AfterFunc(600*time.Millisecond, s.refresh)
			}
		})
	}()
}

func (s *appState) takeShot() {
	inst := s.selectedInstance()
	if inst == nil || inst.ControlPort == 0 {
		s.showNotice(ui.ToastWarning, s.t("无可用控制口"), s.t("请先选中一个启用了 --control 的运行中实例。"))
		return
	}
	target := apksim.ControlShotPath(s.env, inst.PID)
	go func() {
		reply, err := apksim.ControlShot(inst.ControlPort, target)
		if err != nil {
			s.cx.Post(func() {
				s.controlOutput.Set("error: " + err.Error())
				s.showNotice(ui.ToastError, s.t("截屏失败"), err.Error())
			})
			return
		}
		info, statErr := os.Stat(target)
		s.cx.Post(func() {
			s.controlOutput.Set(fmt.Sprintf("> shot %s\n%s", target, reply))
			if statErr != nil || info.Size() == 0 {
				s.shotPath.Set("")
				s.showNotice(ui.ToastWarning, s.t("截屏文件无效"), s.t("未生成非空截图文件。"))
				return
			}
			s.shotPath.Set(target)
		})
	}()
}

func (s *appState) appendLogSource(source, line string) {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	entry := apksim.ParseLogLine(source, line, time.Now())
	s.cx.Post(func() {
		entries := s.logEntries.GetUntracked()
		entries = append(entries, entry)
		if len(entries) > 1500 {
			entries = entries[len(entries)-1500:]
		}
		s.logEntries.Set(entries)
	})
}

func (s *appState) selectInstancePID(pid int) {
	s.selectedHistoryKey.Set("")
	if s.selectedPID.GetUntracked() == pid {
		return
	}
	s.selectedPID.Set(pid)
	if s.logAutoCollect.GetUntracked() {
		s.ensureLogcatForSelected()
	}
}

func (s *appState) ensureLogcatForSelected() {
	if !s.logAutoCollect.GetUntracked() {
		return
	}
	inst := s.selectedInstance()
	if inst == nil || inst.AdbSerial == "" {
		if s.logRunning.GetUntracked() {
			s.stopLogcat()
		}
		return
	}
	if s.logRunning.GetUntracked() && s.logActivePID == inst.PID {
		return
	}
	s.stopLogcat()
	s.startLogcatFor(*inst)
}

func (s *appState) startLogcatFor(inst apksim.Instance) {
	s.clearLogSelection()
	if inst.AdbSerial == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.logCancel = cancel
	s.logActivePID = inst.PID
	s.logRunning.Set(true)
	s.logEntries.Set([]apksim.LogEntry{})
	go func() {
		err := apksim.StreamLogcat(ctx, s.env, inst.AdbSerial, func(line string) {
			s.appendLogSource(apksim.LogSourceLogcat, line)
		})
		s.cx.Post(func() {
			if s.logActivePID == inst.PID {
				s.logRunning.Set(false)
			}
			if err != nil && ctx.Err() == nil {
				s.showNotice(ui.ToastWarning, s.t("logcat 已断开"), err.Error())
			}
		})
	}()
}

func (s *appState) clearLogSelection() {
	if len(s.logSelected) == 0 && s.logAnchor == -1 {
		return
	}
	s.logSelected = map[int]bool{}
	s.logAnchor = -1
	s.logSelVer.Set(s.logSelVer.GetUntracked() + 1)
}

func (s *appState) toggleLogRowSelection(idx int, mods core.Modifiers) {
	if s.logSelected == nil {
		s.logSelected = map[int]bool{}
	}
	if mods.Shift && s.logAnchor >= 0 {
		lo, hi := s.logAnchor, idx
		if lo > hi {
			lo, hi = hi, lo
		}
		if !(mods.Control || mods.Platform) {
			s.logSelected = map[int]bool{}
		}
		for i := lo; i <= hi; i++ {
			s.logSelected[i] = true
		}
	} else if mods.Control || mods.Platform {
		if s.logSelected[idx] {
			delete(s.logSelected, idx)
		} else {
			s.logSelected[idx] = true
		}
		s.logAnchor = idx
	} else {
		if len(s.logSelected) == 1 && s.logSelected[idx] {
			s.logSelected = map[int]bool{}
			s.logAnchor = -1
		} else {
			s.logSelected = map[int]bool{idx: true}
			s.logAnchor = idx
		}
	}
	s.logSelVer.Set(s.logSelVer.GetUntracked() + 1)
}

func (s *appState) isLogRowSelected(idx int) bool {
	_ = s.logSelVer.Get()
	return s.logSelected[idx]
}

func (s *appState) logSelectedCount() int {
	_ = s.logSelVer.Get()
	return len(s.logSelected)
}

func (s *appState) filteredLogCountUntracked() int {
	filter := strings.ToLower(strings.TrimSpace(s.logFilter.GetUntracked()))
	srcFilter := s.logSourceFilter.GetUntracked()
	lvFilter := s.logLevelFilter.GetUntracked()
	raw := s.logEntries.GetUntracked()
	n := 0
	for _, e := range raw {
		if srcFilter != "all" && e.Source != srcFilter {
			continue
		}
		if lvFilter != "all" && e.Level != lvFilter {
			continue
		}
		if filter != "" && !strings.Contains(strings.ToLower(e.Raw), filter) {
			continue
		}
		n++
	}
	return n
}

func (s *appState) selectAllLogs() {
	n := s.filteredLogCountUntracked()
	if n == 0 {
		return
	}
	next := make(map[int]bool, n)
	for i := 0; i < n; i++ {
		next[i] = true
	}
	s.logSelected = next
	s.logAnchor = 0
	s.logSelVer.Set(s.logSelVer.GetUntracked() + 1)
}

func (s *appState) handleLogModA() {
	sec, _ := s.sectionOn.Load().(string)
	tab, _ := s.instanceTabOn.Load().(string)
	if sec != navInstances || tab != "logs" {
		return
	}
	now := time.Now()
	if !s.lastModATime.IsZero() && now.Sub(s.lastModATime) <= 650*time.Millisecond {
		s.lastModATime = time.Time{}
		s.selectAllLogs()
		return
	}
	s.lastModATime = now
}

func (s *appState) toggleLogcat() {
	if s.logRunning.GetUntracked() {
		s.logAutoCollect.Set(false)
		s.stopLogcat()
		return
	}
	inst := s.selectedInstance()
	if inst == nil || inst.AdbSerial == "" {
		s.showNotice(ui.ToastWarning, s.t("无可用 adb serial"), s.t("请先选中启用了 --adb 的实例。"))
		return
	}
	s.logAutoCollect.Set(true)
	s.startLogcatFor(*inst)
}

func (s *appState) stopLogcat() {
	if s.logCancel != nil {
		s.logCancel()
		s.logCancel = nil
	}
	s.logActivePID = 0
	s.logRunning.Set(false)
}

func (s *appState) startServe() {
	port, err := strconv.Atoi(strings.TrimSpace(s.servePort.GetUntracked()))
	if err != nil || port <= 0 || port > 65535 {
		s.showNotice(ui.ToastWarning, s.t("端口无效"), s.t("请输入 1-65535 之间的监听端口。"))
		return
	}
	_ = s.persistServeConfig(false)
	opts := apksim.DefaultServeOptions()
	opts.Port = port
	opts.Codec = s.serveCodec.GetUntracked()
	opts.AllowLogcat = s.serveAllowLogcat.GetUntracked()
	if br, err := strconv.Atoi(strings.TrimSpace(s.serveBitrate.GetUntracked())); err == nil && br > 0 {
		opts.Bitrate = br
	}
	if q, err := strconv.Atoi(strings.TrimSpace(s.serveQuality.GetUntracked())); err == nil && q > 0 {
		opts.Quality = q
	}
	seen := map[string]bool{}
	addApp := func(p string) {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			opts.Apps = append(opts.Apps, p)
		}
	}
	for _, a := range s.apps.GetUntracked() {
		addApp(a.APKPath)
	}
	addApp(s.apkPath.GetUntracked())

	s.serveLogs.Set([]string{})
	u, err := s.serve.Start(s.env, opts, func(line string) {
		s.cx.Post(func() {
			logs := s.serveLogs.GetUntracked()
			logs = append(logs, line)
			if len(logs) > 200 {
				logs = logs[len(logs)-200:]
			}
			s.serveLogs.Set(logs)
		})
	}, func(exitErr error) {
		s.cx.Post(func() {
			s.serveRunning.Set(false)
			s.serveURL.Set("")
			if exitErr != nil {
				s.showNotice(ui.ToastWarning, s.t("apksim serve 已退出"), exitErr.Error())
			}
		})
	})
	if err != nil {
		s.showNotice(ui.ToastError, s.t("启动 apksim serve 失败"), err.Error())
		return
	}
	s.serveRunning.Set(true)
	s.serveURL.Set(u)
	s.showNotice(ui.ToastSuccess, s.t("apksim serve 已启动"), u)
}

func (s *appState) stopServe() {
	s.serve.Stop()
	s.serveRunning.Set(false)
	s.serveURL.Set("")
	s.showNotice(ui.ToastInfo, s.t("已停止 apksim serve"), "")
}

func (s *appState) saveServeConfig() {
	portText := strings.TrimSpace(s.servePort.GetUntracked())
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		s.showNotice(ui.ToastWarning, s.t("端口无效"), s.t("请输入 1-65535 之间的监听端口。"))
		return
	}
	if brText := strings.TrimSpace(s.serveBitrate.GetUntracked()); brText != "" {
		if br, err := strconv.Atoi(brText); err != nil || br <= 0 {
			s.showNotice(ui.ToastWarning, s.t("码率无效"), s.t("请输入大于 0 的整数 KBPS，或留空使用默认值。"))
			return
		}
	}
	if qText := strings.TrimSpace(s.serveQuality.GetUntracked()); qText != "" {
		if q, err := strconv.Atoi(qText); err != nil || q <= 0 {
			s.showNotice(ui.ToastWarning, s.t("画质无效"), s.t("请输入大于 0 的整数，或留空使用默认值。"))
			return
		}
	}
	if err := s.persistServeConfig(true); err != nil {
		s.showNotice(ui.ToastError, s.t("保存配置失败"), err.Error())
	}
}

func (s *appState) persistServeConfig(notify bool) error {
	cfg := savedServeConfig{
		Port:        strings.TrimSpace(s.servePort.GetUntracked()),
		Codec:       strings.TrimSpace(s.serveCodec.GetUntracked()),
		Bitrate:     strings.TrimSpace(s.serveBitrate.GetUntracked()),
		Quality:     strings.TrimSpace(s.serveQuality.GetUntracked()),
		AllowLogcat: s.serveAllowLogcat.GetUntracked(),
	}
	if cfg.Codec == "" {
		cfg.Codec = "auto"
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := s.cx.Storage().SetItem(serveConfigStorageKey, string(raw)); err != nil {
		return err
	}
	if notify {
		s.showNotice(ui.ToastSuccess, s.t("已保存流媒体配置"), fmt.Sprintf(s.t("端口 %s · %s"), cfg.Port, cfg.Codec))
	}
	return nil
}

func (s *appState) openServeURL() {
	u := strings.TrimSpace(s.serveURL.GetUntracked())
	if u == "" {
		return
	}
	if err := apksim.OpenBrowserURL(u); err != nil {
		s.showNotice(ui.ToastError, s.t("打开画面失败"), err.Error())
	}
}

func (s *appState) selectDatabase(path string) {
	if s.cancelDB != nil {
		s.cancelDB()
	}
	s.dbContext, s.cancelDB, s.cancelQuery = nil, nil, nil
	s.selectedDB.Set(path)
	s.dbTables.Set(nil)
	s.selectedTable.Set("")
	s.dbSQL.Set("")
	s.dbResult.Set(nil)
	s.dbError.Set("")
	s.dbReading.Set(false)
	s.dbSelectedCell.Set(nil)
	if path == "" {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.dbContext, s.cancelDB = ctx, cancel
	go func() {
		tables, err := apksim.ListTables(ctx, path)
		s.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				if s.cancelQuery == nil {
					s.dbError.Set(err.Error())
				}
				return
			}
			s.dbTables.Set(tables)
			if len(tables) > 0 && s.cancelQuery == nil && s.dbSQL.GetUntracked() == "" {
				s.selectDBTable(tables[0])
			}
		})
	}()
}

func (s *appState) resolveInstancePackage(pkg, apkPath, apkName string) string {
	if p := strings.TrimSpace(pkg); p != "" {
		return p
	}
	apkPath = strings.TrimSpace(apkPath)
	apkName = strings.TrimSpace(apkName)
	var matched string
	for _, app := range s.apps.GetUntracked() {
		if app.Package == "" {
			continue
		}
		if apkPath != "" {
			if app.APKPath != apkPath {
				continue
			}
		} else if apkName == "" || !strings.EqualFold(filepath.Base(app.APKPath), apkName) {
			continue
		}
		if matched != "" && matched != app.Package {
			return ""
		}
		matched = app.Package
	}
	return matched
}

func (s *appState) openDatabaseForPackage(pkg, slot string) {
	s.showTargetDatabase(strings.TrimSpace(pkg), strings.TrimSpace(slot), "", slot == "")
}

func (s *appState) openDatabaseForInstance(inst apksim.Instance) {
	pkg := s.resolveInstancePackage(inst.Package, inst.APK, inst.APKName)
	slot := inst.Slot
	if slot == "" {
		var match *apksim.SlotInfo
		for _, candidate := range s.slots.GetUntracked() {
			if pkg != "" && candidate.Package != pkg {
				continue
			}
			if !candidate.HeldBy(inst.PID) {
				continue
			}
			if match != nil {
				match = nil
				break
			}
			match = &candidate
		}
		if match != nil {
			pkg, slot = match.Package, match.Name
		}
	}
	s.showTargetDatabase(pkg, slot, inst.APKName, false)
}

func (s *appState) openDatabaseForTarget(pkg, slot, apkPath, apkName string) {
	s.showTargetDatabase(s.resolveInstancePackage(pkg, apkPath, apkName), strings.TrimSpace(slot), apkName, false)
}

func (s *appState) showTargetDatabase(pkg, slot, apkName string, appWide bool) {
	path := ""
	if pkg != "" {
		for _, db := range s.databases.GetUntracked() {
			if db.Package != pkg {
				continue
			}
			if db.Slot == slot || (appWide && db.Slot == "default") {
				path = db.Path
				break
			}
			if appWide && path == "" {
				path = db.Path
			}
		}
	}
	s.dbSearch.Set("")
	s.selectDatabase(path)
	if path == "" {
		s.dbSearch.Set(pkg)
		target := pkg
		if target == "" {
			target = strings.TrimSpace(apkName)
		}
		if target == "" {
			target = s.t("当前应用")
		}
		if slot != "" {
			target += " / " + slot
		}
		s.showNotice(ui.ToastInfo, s.t("未找到对应数据库"), target)
	}
	s.slotsTab.Set("db")
	s.setSection(navSlots)
}

func (s *appState) selectDBTable(table string) {
	path := s.selectedDB.GetUntracked()
	if path == "" || strings.TrimSpace(table) == "" {
		return
	}
	s.selectedTable.Set(table)
	s.dbSQL.Set(fmt.Sprintf(`SELECT * FROM "%s" LIMIT 50;`, strings.ReplaceAll(table, `"`, `""`)))
	s.readDBResult(func(ctx context.Context) (*apksim.DBQueryResult, error) {
		return apksim.QueryTableRows(ctx, path, table, 50)
	})
}

func (s *appState) runDBSQL() {
	path, query := s.selectedDB.GetUntracked(), strings.TrimSpace(s.dbSQL.GetUntracked())
	if path == "" {
		s.showNotice(ui.ToastWarning, s.t("未选择数据库"), s.t("请先选择一个 SQLite 数据库文件。"))
		return
	}
	if query == "" {
		s.showNotice(ui.ToastWarning, s.t("SQL 为空"), s.t("请输入只读 SELECT 查询。"))
		return
	}
	s.selectedTable.Set("")
	s.readDBResult(func(ctx context.Context) (*apksim.DBQueryResult, error) {
		return apksim.RunReadOnlySQL(ctx, path, query)
	})
}

func (s *appState) readDBResult(read func(context.Context) (*apksim.DBQueryResult, error)) {
	if s.cancelQuery != nil {
		s.cancelQuery()
	}
	ctx, cancel := context.WithCancel(s.dbContext)
	s.cancelQuery = cancel
	s.dbSelectedCell.Set(nil)
	s.dbResult.Set(nil)
	s.dbError.Set("")
	s.dbReading.Set(true)
	go func() {
		res, err := read(ctx)
		s.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			s.dbReading.Set(false)
			if err != nil {
				s.dbError.Set(s.t(err.Error()))
				return
			}
			s.dbResult.Set(res)
		})
	}()
}

func (s *appState) getDBColWidth(col string, fallback core.Points) core.Points {
	_ = s.dbColWidthsVer.Get()
	if w, ok := s.dbColWidths[col]; ok && w >= 72 {
		return w
	}
	return fallback
}

func (s *appState) setDBColWidth(col string, w core.Points) {
	if w < 72 {
		w = 72
	}
	if w > 720 {
		w = 720
	}
	if cur, ok := s.dbColWidths[col]; ok && cur == w {
		return
	}
	s.dbColWidths[col] = w
	s.dbColWidthsVer.Update(func(n int) int { return n + 1 })
}

func (s *appState) runAdbAction(title string, fn func(serial string) (string, error)) {
	inst := s.selectedInstance()
	if inst == nil || inst.AdbSerial == "" {
		s.showNotice(ui.ToastWarning, s.t("无可用 adb serial"), s.t("请先选中启用了 --adb 的运行中实例。"))
		return
	}
	serial := inst.AdbSerial
	go func() {
		out, err := fn(serial)
		s.cx.Post(func() {
			if err != nil {
				s.adbOutput.Set(s.t("错误: ") + err.Error())
				s.showNotice(ui.ToastError, title+s.t(" 失败"), err.Error())
				return
			}
			if out == "" {
				out = "ok"
			}
			s.adbOutput.Set(fmt.Sprintf("[%s] %s\n%s", time.Now().Format("15:04:05"), title, out))
			s.showNotice(ui.ToastSuccess, title, out)
		})
	}()
}

func (s *appState) runAdbKey(label string, keyCode int) {
	s.runAdbAction(s.t("按键 ")+label, func(serial string) (string, error) {
		return apksim.AdbKeyEvent(s.env, serial, keyCode)
	})
}

func (s *appState) runAdbInputText() {
	text := s.adbText.GetUntracked()
	s.runAdbAction(s.t("输入文本"), func(serial string) (string, error) {
		return apksim.AdbInputText(s.env, serial, text)
	})
}

func (s *appState) runAdbOpenURL() {
	rawURL := s.adbURL.GetUntracked()
	s.runAdbAction(s.t("打开链接"), func(serial string) (string, error) {
		return apksim.AdbOpenURL(s.env, serial, rawURL)
	})
}

func (s *appState) runAdbForceStop() {
	inst := s.selectedInstance()
	if inst == nil {
		s.showNotice(ui.ToastWarning, s.t("未选中实例"), s.t("请先选择一个运行中实例。"))
		return
	}
	pkg := inst.Package
	s.runAdbAction(s.t("强停应用"), func(serial string) (string, error) {
		return apksim.AdbForceStop(s.env, serial, pkg)
	})
}

func (s *appState) requestAdbClearData() {
	inst := s.selectedInstance()
	if inst == nil || inst.Package == "" {
		s.showNotice(ui.ToastWarning, s.t("无法清空数据"), s.t("请先选中包含包名的运行中实例。"))
		return
	}
	pkg := inst.Package
	serial := inst.AdbSerial
	s.confirm.Set(&confirmAction{
		Title:       s.t("确认清空应用数据"),
		Description: fmt.Sprintf(s.t("将对 %s（%s）执行 pm clear，该实例内的应用缓存与登录态将被清空且不可恢复。"), pkg, serial),
		ActionLabel: s.t("清空数据"),
		Danger:      true,
		Run: func() {
			s.runAdbAction(s.t("清空应用数据"), func(ser string) (string, error) {
				return apksim.AdbClearData(s.env, ser, pkg)
			})
		},
	})
}

func (s *appState) runAdbPushFile() {
	local := s.adbLocalFile.GetUntracked()
	s.runAdbAction(s.t("推送到 /sdcard/"), func(serial string) (string, error) {
		return apksim.AdbPushFile(s.env, serial, local, "/sdcard/")
	})
}

func (s *appState) runAdbShellPreset(label string, args ...string) {
	s.runAdbAction("Shell · "+label, func(serial string) (string, error) {
		return apksim.AdbShellArgs(s.env, serial, args...)
	})
}

func (s *appState) runAdbShellCustom() {
	raw := strings.TrimSpace(s.adbShellCmd.GetUntracked())
	args := strings.Fields(raw)
	if len(args) == 0 {
		s.showNotice(ui.ToastWarning, s.t("命令为空"), s.t("请输入 shell 子命令，例如 getprop ro.build.version.release。"))
		return
	}
	s.runAdbAction("Shell", func(serial string) (string, error) {
		return apksim.AdbShellArgs(s.env, serial, args...)
	})
}

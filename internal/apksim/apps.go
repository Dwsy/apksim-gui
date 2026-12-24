package apksim

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

type AppEntry struct {
	APKPath        string
	Package        string
	Label          string
	VersionName    string
	VersionCode    string
	LaunchActivity string
	IconBytes      []byte
	IconSource     string
	PresetID       string
	PresetName     string
	RunningCount   int
	SlotCount      int
	Source         string
}

var (
	rePkgField      = regexp.MustCompile(`name='([^']+)'`)
	reVerNameField  = regexp.MustCompile(`versionName='([^']*)'`)
	reVerCodeField  = regexp.MustCompile(`versionCode='([^']*)'`)
	reQuotedValue   = regexp.MustCompile(`:'([^']*)'`)
	reIconDensity   = regexp.MustCompile(`^application-icon-(\d+):'([^']+)'`)
	reActivityField = regexp.MustCompile(`name='([^']+)'`)
)

const maxIconReadBytes = 2 * 1024 * 1024

// CollectApps 汇总预设、运行中实例与状态目录内缓存的 APK，自动提取应用名、版本与图标。
func CollectApps(env EnvInfo, presets []LaunchPreset, instances []Instance, slots []SlotInfo) []AppEntry {
	byPath := map[string]*AppEntry{}
	order := []string{}
	addOrGet := func(apkPath, source string) *AppEntry {
		clean := filepath.Clean(strings.TrimSpace(apkPath))
		if clean == "." || clean == "" {
			return nil
		}
		if e, ok := byPath[clean]; ok {
			return e
		}
		e := &AppEntry{APKPath: clean, Source: source}
		byPath[clean] = e
		order = append(order, clean)
		return e
	}

	for _, p := range presets {
		e := addOrGet(p.Options.APK, "预设")
		if e == nil {
			continue
		}
		if e.PresetID == "" {
			e.PresetID = p.ID
			e.PresetName = p.Name
		}
	}

	for _, inst := range instances {
		e := addOrGet(inst.APK, "运行中")
		if e == nil {
			continue
		}
		e.RunningCount++
		if e.Package == "" && inst.Package != "" {
			e.Package = inst.Package
		}
	}

	if runtime.GOOS != "js" && env.StateDir != "" {
		if entries, err := os.ReadDir(env.StateDir); err == nil {
			for _, d := range entries {
				if !d.IsDir() && strings.EqualFold(filepath.Ext(d.Name()), ".apk") {
					addOrGet(filepath.Join(env.StateDir, d.Name()), "缓存")
				}
			}
		}
	}

	slotCounts := map[string]int{}
	for _, sl := range slots {
		slotCounts[sl.Package]++
	}

	aapt2 := findAapt2()
	out := make([]AppEntry, 0, len(order))
	for _, key := range order {
		entry := *byPath[key]
		if runtime.GOOS != "js" {
			meta := InspectAPKWithTool(entry.APKPath, aapt2)
			if meta.Package != "" {
				entry.Package = meta.Package
			}
			if meta.Label != "" {
				entry.Label = meta.Label
			}
			if meta.VersionName != "" {
				entry.VersionName = meta.VersionName
			}
			if meta.VersionCode != "" {
				entry.VersionCode = meta.VersionCode
			}
			if meta.LaunchActivity != "" {
				entry.LaunchActivity = meta.LaunchActivity
			}
			if len(meta.IconBytes) > 0 {
				entry.IconBytes = meta.IconBytes
				entry.IconSource = meta.IconSource
			}
		}
		if entry.Label == "" {
			if entry.PresetName != "" {
				entry.Label = entry.PresetName
			} else {
				entry.Label = filepath.Base(entry.APKPath)
			}
		}
		if entry.Package != "" {
			entry.SlotCount = slotCounts[entry.Package]
		}
		out = append(out, entry)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].RunningCount != out[j].RunningCount {
			return out[i].RunningCount > out[j].RunningCount
		}
		if (out[i].PresetID != "") != (out[j].PresetID != "") {
			return out[i].PresetID != ""
		}
		return strings.ToLower(out[i].Label) < strings.ToLower(out[j].Label)
	})
	return out
}

// InspectAPK 提取单个 APK 或 splits 目录的应用名、包名、版本、入口 Activity 及图标字节。
func InspectAPK(target string) AppEntry {
	return InspectAPKWithTool(target, findAapt2())
}

func InspectAPKWithTool(target, aapt2Path string) AppEntry {
	entry := AppEntry{APKPath: target}
	baseAPK := resolveBaseAPKPath(target)
	if baseAPK == "" {
		return entry
	}

	var preferredIcon string
	if aapt2Path != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, aapt2Path, "dump", "badging", baseAPK)
		cmd.Env = withTMPDIR(os.Environ())
		if out, err := cmd.Output(); err == nil {
			preferredIcon = parseAapt2Badging(string(out), &entry)
		}
	}

	if data, src := extractIconFromZip(baseAPK, preferredIcon); len(data) > 0 {
		entry.IconBytes = data
		entry.IconSource = src
	}
	return entry
}

func parseAapt2Badging(output string, entry *AppEntry) string {
	var bestIcon string
	bestDensity := -1
	var zhLabel string
	for _, rawLine := range strings.Split(output, "\n") {
		line := strings.TrimSpace(rawLine)
		switch {
		case strings.HasPrefix(line, "package:"):
			if m := rePkgField.FindStringSubmatch(line); len(m) == 2 {
				entry.Package = m[1]
			}
			if m := reVerNameField.FindStringSubmatch(line); len(m) == 2 {
				entry.VersionName = m[1]
			}
			if m := reVerCodeField.FindStringSubmatch(line); len(m) == 2 {
				entry.VersionCode = m[1]
			}
		case strings.HasPrefix(line, "application-label:"):
			if m := reQuotedValue.FindStringSubmatch(line); len(m) == 2 && m[1] != "" {
				entry.Label = m[1]
			}
		case strings.HasPrefix(line, "application-label-zh-CN:") || strings.HasPrefix(line, "application-label-zh:"):
			if m := reQuotedValue.FindStringSubmatch(line); len(m) == 2 && m[1] != "" {
				zhLabel = m[1]
			}
		case strings.HasPrefix(line, "launchable-activity:"):
			if m := reActivityField.FindStringSubmatch(line); len(m) == 2 {
				entry.LaunchActivity = m[1]
			}
		case strings.HasPrefix(line, "application-icon-"):
			m := reIconDensity.FindStringSubmatch(line)
			if len(m) != 3 {
				continue
			}
			iconPath := m[2]
			if !isRasterIconExt(iconPath) {
				continue
			}
			d, _ := strconv.Atoi(m[1])
			if d == 65535 || d == 65534 {
				d = 480
			}
			if d > bestDensity {
				bestDensity = d
				bestIcon = iconPath
			}
		}
	}
	if zhLabel != "" && entry.Label == "" {
		entry.Label = zhLabel
	}
	return bestIcon
}

func extractIconFromZip(apkPath, preferred string) ([]byte, string) {
	zr, err := zip.OpenReader(apkPath)
	if err != nil {
		return nil, ""
	}
	defer zr.Close()

	if preferred != "" && isRasterIconExt(preferred) {
		for _, f := range zr.File {
			if f.Name == preferred {
				if b := readZipEntryBounded(f, maxIconReadBytes); len(b) > 0 {
					return b, f.Name
				}
			}
		}
	}

	var bestFile *zip.File
	bestScore := -1
	for _, f := range zr.File {
		score := scoreIconCandidate(f.Name)
		if score < 0 {
			continue
		}
		if score > bestScore || (score == bestScore && bestFile != nil && f.UncompressedSize64 > bestFile.UncompressedSize64) {
			bestScore = score
			bestFile = f
		}
	}
	if bestFile == nil {
		return nil, ""
	}
	b := readZipEntryBounded(bestFile, maxIconReadBytes)
	if len(b) == 0 {
		return nil, ""
	}
	return b, bestFile.Name
}

func scoreIconCandidate(name string) int {
	lower := strings.ToLower(name)
	if !strings.HasPrefix(lower, "res/") || !isRasterIconExt(lower) {
		return -1
	}
	base := filepath.Base(lower)
	isLauncher := strings.Contains(base, "ic_launcher") || strings.Contains(base, "app_icon")
	isGenericIcon := base == "icon.png" || base == "icon.webp" || strings.HasPrefix(base, "ic_app")
	if !isLauncher && !isGenericIcon {
		return -1
	}
	if strings.Contains(base, "foreground") || strings.Contains(base, "background") || strings.Contains(base, "monochrome") {
		return -1
	}

	score := 0
	if strings.Contains(lower, "mipmap") {
		score += 40
	} else if strings.Contains(lower, "drawable") {
		score += 20
	}
	if isLauncher {
		score += 30
	}
	if !strings.Contains(base, "round") {
		score += 5
	}
	switch {
	case strings.Contains(lower, "xxxhdpi"):
		score += 60
	case strings.Contains(lower, "xxhdpi"):
		score += 50
	case strings.Contains(lower, "xhdpi"):
		score += 40
	case strings.Contains(lower, "hdpi"):
		score += 30
	case strings.Contains(lower, "mdpi"):
		score += 20
	}
	return score
}

func isRasterIconExt(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	return ext == ".png" || ext == ".webp" || ext == ".jpg" || ext == ".jpeg"
}

func readZipEntryBounded(f *zip.File, limit int64) []byte {
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, limit))
	if err != nil {
		return nil
	}
	return b
}

func resolveBaseAPKPath(target string) string {
	fi, err := os.Stat(target)
	if err != nil {
		return ""
	}
	if !fi.IsDir() {
		ext := strings.ToLower(filepath.Ext(target))
		if ext == ".apk" {
			return target
		}
		return ""
	}
	base := filepath.Join(target, "base.apk")
	if bfi, err := os.Stat(base); err == nil && !bfi.IsDir() {
		return base
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".apk") {
			return filepath.Join(target, e.Name())
		}
	}
	return ""
}

func findAapt2() string {
	if runtime.GOOS == "js" {
		return ""
	}
	if p, err := exec.LookPath("aapt2"); err == nil {
		return p
	}
	home, err := os.UserHomeDir()
	if err == nil {
		btDir := filepath.Join(home, "Library", "Android", "sdk", "build-tools")
		if entries, err := os.ReadDir(btDir); err == nil {
			sort.Slice(entries, func(i, j int) bool { return entries[i].Name() > entries[j].Name() })
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				for _, bin := range []string{"aapt2", "aapt"} {
					cand := filepath.Join(btDir, e.Name(), bin)
					if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
						return cand
					}
				}
			}
		}
	}
	if p, err := exec.LookPath("aapt"); err == nil {
		return p
	}
	return ""
}

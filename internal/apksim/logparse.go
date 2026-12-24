package apksim

import (
	"regexp"
	"strings"
	"time"
)

const (
	LogSourceLogcat  = "logcat"
	LogSourceProcess = "process"
	LogSourceControl = "control"
)

type LogEntry struct {
	Source  string
	Level   string // V, D, I, W, E
	Time    string
	PID     string
	Tag     string
	Message string
	Raw     string
}

var (
	// time (-v time): 12-24 11:14:07.403 D/TheRouter::RouteMap(20663): "params": {}
	reLogcatTime = regexp.MustCompile(`^\d{2}-\d{2}\s+(\d{2}:\d{2}:\d{2}\.\d{3})\s+([VDIWEFA])/(.*?)\(\s*(\d+)\s*\)\s*:\s*(.*)$`)
	// threadtime: 12-24 10:28:12.345 75738 75738 E AndroidRuntime: FATAL EXCEPTION: main
	reLogcatThreadtime = regexp.MustCompile(`^\d{2}-\d{2}\s+(\d{2}:\d{2}:\d{2}\.\d{3})\s+(\d+)\s+\d+\s+([VDIWEFA])\s+(.*?)\s*:\s*(.*)$`)
	// brief: E/AndroidRuntime(75738): FATAL EXCEPTION: main  or  D/TheRouter::RouteMap: msg
	reLogcatBrief = regexp.MustCompile(`^([VDIWEFA])/(.*?)(?:\(\s*(\d+)\s*\))?\s*:\s*(.*)$`)
)

func ParseLogLine(source, raw string, now time.Time) LogEntry {
	trimmed := strings.TrimRight(raw, "\r\n")
	entry := LogEntry{
		Source:  source,
		Level:   "I",
		Time:    now.Format("15:04:05.000"),
		Message: trimmed,
		Raw:     trimmed,
	}

	if m := reLogcatTime.FindStringSubmatch(trimmed); len(m) == 6 {
		entry.Source = LogSourceLogcat
		entry.Time = m[1]
		entry.Level = normalizeLevel(m[2])
		entry.Tag = strings.TrimSpace(m[3])
		entry.PID = m[4]
		entry.Message = m[5]
		return entry
	}

	if m := reLogcatThreadtime.FindStringSubmatch(trimmed); len(m) == 6 {
		entry.Source = LogSourceLogcat
		entry.Time = m[1]
		entry.PID = m[2]
		entry.Level = normalizeLevel(m[3])
		entry.Tag = strings.TrimSpace(m[4])
		entry.Message = m[5]
		return entry
	}

	if m := reLogcatBrief.FindStringSubmatch(trimmed); len(m) == 5 {
		entry.Source = LogSourceLogcat
		entry.Level = normalizeLevel(m[1])
		entry.Tag = strings.TrimSpace(m[2])
		entry.PID = m[3]
		entry.Message = m[4]
		return entry
	}

	if source == LogSourceControl {
		entry.Tag = "control"
		if strings.HasPrefix(strings.ToLower(trimmed), "error:") {
			entry.Level = "E"
		}
		return entry
	}

	// 进程 stdout/stderr 按内容关键字推断级别
	entry.Tag = "apksim"
	lower := strings.ToLower(trimmed)
	switch {
	case strings.Contains(lower, "fatal exception") ||
		strings.Contains(lower, "error") ||
		strings.Contains(lower, "exception:") ||
		strings.Contains(lower, "unsatisfiedlinkerror") ||
		strings.Contains(lower, "could not find"):
		entry.Level = "E"
	case strings.Contains(lower, "warn") || strings.Contains(lower, "likely blocker"):
		entry.Level = "W"
	case strings.Contains(lower, "debug"):
		entry.Level = "D"
	}
	return entry
}

func normalizeLevel(lv string) string {
	if lv == "F" || lv == "A" {
		return "E"
	}
	return lv
}

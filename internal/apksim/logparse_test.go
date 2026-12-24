package apksim

import (
	"testing"
	"time"
)

func TestParseLogLine(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 30, 0, 0, time.UTC)

	e0 := ParseLogLine(LogSourceLogcat, `12-24 11:14:07.403 D/TheRouter::RouteMap(20663): "params": {}`, now)
	if e0.Source != LogSourceLogcat || e0.Level != "D" || e0.Time != "11:14:07.403" || e0.PID != "20663" || e0.Tag != "TheRouter::RouteMap" || e0.Message != `"params": {}` {
		t.Fatalf("unexpected logcat -v time parse: %+v", e0)
	}

	e1 := ParseLogLine(LogSourceLogcat, "12-24 10:28:12.345 75738 75738 E AndroidRuntime: FATAL EXCEPTION: main", now)
	if e1.Source != LogSourceLogcat || e1.Level != "E" || e1.Tag != "AndroidRuntime" || e1.PID != "75738" || e1.Time != "10:28:12.345" {
		t.Fatalf("unexpected threadtime parse: %+v", e1)
	}

	e2 := ParseLogLine(LogSourceProcess, "E/AndroidRuntime(75738): Could not find 'libflutter.so'", now)
	if e2.Source != LogSourceLogcat || e2.Level != "E" || e2.Tag != "AndroidRuntime" || e2.PID != "75738" {
		t.Fatalf("unexpected brief parse: %+v", e2)
	}

	e3 := ParseLogLine(LogSourceProcess, "WARN: 16KB page shared data detected", now)
	if e3.Source != LogSourceProcess || e3.Level != "W" || e3.Tag != "apksim" {
		t.Fatalf("unexpected process warn parse: %+v", e3)
	}

	e4 := ParseLogLine(LogSourceControl, "error: connection refused", now)
	if e4.Source != LogSourceControl || e4.Level != "E" || e4.Tag != "control" {
		t.Fatalf("unexpected control parse: %+v", e4)
	}
}

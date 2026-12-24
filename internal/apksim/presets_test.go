package apksim

import (
	"testing"
	"time"
)

func TestPresetsCRUDAndRoundTrip(t *testing.T) {
	t0 := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	opts := DefaultLaunchOptions()
	opts.APK = "/tmp/demo.apk"
	opts.DataSlots = "slot2"
	opts.DataFiles = []string{"files/config.json=text:ok"}

	list, saved := UpsertPreset(nil, "测试预设", opts, t0)
	if len(list) != 1 || saved.Name != "测试预设" {
		t.Fatalf("unexpected upsert result: len=%d saved=%+v", len(list), saved)
	}

	// 同名覆盖应复用 ID 且不产生重复项
	opts.Device = "tablet"
	list2, updated := UpsertPreset(list, "测试预设", opts, t0.Add(time.Minute))
	if len(list2) != 1 || updated.ID != saved.ID || list2[0].Options.Device != "tablet" {
		t.Fatalf("expected overwrite by name, got %+v", list2)
	}

	// 默认名称取 APK 文件名
	opts2 := DefaultLaunchOptions()
	opts2.APK = "/tmp/second.apk"
	list3, autoNamed := UpsertPreset(list2, "", opts2, t0.Add(2*time.Minute))
	if len(list3) != 2 || autoNamed.Name != "second.apk" {
		t.Fatalf("expected default apk basename, got %+v", autoNamed)
	}

	raw, err := MarshalPresets(list3)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := UnmarshalPresets(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded) != 2 || decoded[0].Name != "second.apk" || decoded[1].Options.DataFiles[0] != "files/config.json=text:ok" {
		t.Fatalf("round-trip mismatch: %+v", decoded)
	}

	afterDel := DeletePreset(decoded, saved.ID)
	if len(afterDel) != 1 || afterDel[0].ID != autoNamed.ID {
		t.Fatalf("unexpected after delete: %+v", afterDel)
	}
}

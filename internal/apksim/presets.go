package apksim

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

type LaunchPreset struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Options   LaunchOptions `json:"options"`
	UpdatedAt time.Time     `json:"updatedAt"`
}

func MarshalPresets(list []LaunchPreset) (string, error) {
	if list == nil {
		list = []LaunchPreset{}
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "", fmt.Errorf("序列化启动预设失败: %w", err)
	}
	return string(b), nil
}

func UnmarshalPresets(raw string) ([]LaunchPreset, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []LaunchPreset{}, nil
	}
	var list []LaunchPreset
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil, fmt.Errorf("解析启动预设失败: %w", err)
	}
	return list, nil
}

// UpsertPreset 按名称（忽略首尾空格与大小写）覆盖或新增预设，保留最新更新置顶。
func UpsertPreset(list []LaunchPreset, name string, opts LaunchOptions, now time.Time) ([]LaunchPreset, LaunchPreset) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = filepath.Base(strings.TrimSpace(opts.APK))
	}
	opts.APK = strings.TrimSpace(opts.APK)
	opts.DataFiles = cloneStrings(opts.DataFiles)
	opts.SdcardFiles = cloneStrings(opts.SdcardFiles)
	opts.Settings = cloneStrings(opts.Settings)
	opts.Broadcasts = cloneStrings(opts.Broadcasts)

	id := fmt.Sprintf("preset-%d", now.UnixNano())
	for _, it := range list {
		if strings.EqualFold(strings.TrimSpace(it.Name), name) {
			id = it.ID
			break
		}
	}

	saved := LaunchPreset{
		ID:        id,
		Name:      name,
		Options:   opts,
		UpdatedAt: now,
	}
	out := make([]LaunchPreset, 0, len(list)+1)
	out = append(out, saved)
	for _, it := range list {
		if it.ID == id {
			continue
		}
		out = append(out, it)
	}
	return out, saved
}

func DeletePreset(list []LaunchPreset, id string) []LaunchPreset {
	out := make([]LaunchPreset, 0, len(list))
	for _, it := range list {
		if it.ID == id {
			continue
		}
		out = append(out, it)
	}
	return out
}

func cloneStrings(src []string) []string {
	if len(src) == 0 {
		return nil
	}
	dst := make([]string, len(src))
	copy(dst, src)
	return dst
}

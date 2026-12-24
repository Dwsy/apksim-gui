package apksim

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

var supportedAPKExts = map[string]bool{
	".apk":  true,
	".apks": true,
	".xapk": true,
	".apkm": true,
}

// ResolveDroppedAPK 从 OnFileDrop 收到的 URI 列表中提取首个受支持的 APK 包或 splits 目录。
func ResolveDroppedAPK(uris []string) (string, error) {
	if len(uris) == 0 {
		return "", fmt.Errorf("未收到任何文件")
	}

	var firstErr error
	for _, raw := range uris {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		p, err := pathFromDroppedURI(raw)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := validateAPKTarget(p); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		return p, nil
	}
	if firstErr != nil {
		return "", firstErr
	}
	return "", fmt.Errorf("未找到受支持的 .apk / .apks / .xapk / .apkm 文件或 splits 目录")
}

func pathFromDroppedURI(raw string) (string, error) {
	if strings.HasPrefix(raw, "blob:") {
		return "", fmt.Errorf("浏览器预览模式无法读取本地路径，请使用 macOS 原生窗口拖拽启动")
	}
	if strings.HasPrefix(raw, "file://") {
		u, err := url.Parse(raw)
		if err != nil {
			return "", fmt.Errorf("无法解析拖拽路径: %w", err)
		}
		if u.Host != "" && u.Host != "localhost" {
			return "", fmt.Errorf("不支持远程文件 URI: %s", raw)
		}
		if u.Path == "" {
			return "", fmt.Errorf("空的 file URI: %s", raw)
		}
		return filepath.Clean(u.Path), nil
	}
	if filepath.IsAbs(raw) {
		return filepath.Clean(raw), nil
	}
	return "", fmt.Errorf("不支持的拖拽 URI: %s", raw)
}

func validateAPKTarget(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("无法访问路径 %s: %w", path, err)
	}
	if fi.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			return fmt.Errorf("无法读取目录 %s: %w", path, err)
		}
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".apk") {
				return nil
			}
		}
		return fmt.Errorf("目录 %s 中未包含 .apk 文件", filepath.Base(path))
	}
	ext := strings.ToLower(filepath.Ext(path))
	if !supportedAPKExts[ext] {
		return fmt.Errorf("不支持的文件类型 %q（仅支持 .apk / .apks / .xapk / .apkm 或 splits 目录）", ext)
	}
	return nil
}

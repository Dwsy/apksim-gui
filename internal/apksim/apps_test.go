package apksim

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractIconAndCollectApps(t *testing.T) {
	dir := t.TempDir()
	apkPath := filepath.Join(dir, "sample.apk")

	fakePNG := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 1, 2, 3, 4}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range map[string][]byte{
		"res/mipmap-mdpi-v4/ic_launcher.png":    {1, 2, 3},
		"res/mipmap-xxxhdpi-v4/ic_launcher.png": fakePNG,
		"res/mipmap-anydpi-v26/ic_launcher.xml": []byte("<adaptive-icon/>"),
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(apkPath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	meta := InspectAPKWithTool(apkPath, "")
	if !bytes.Equal(meta.IconBytes, fakePNG) {
		t.Fatalf("expected xxxhdpi icon bytes, got %q (src=%s)", meta.IconBytes, meta.IconSource)
	}
	if meta.IconSource != "res/mipmap-xxxhdpi-v4/ic_launcher.png" {
		t.Fatalf("unexpected icon source: %s", meta.IconSource)
	}

	apps := CollectApps(
		EnvInfo{StateDir: dir},
		[]LaunchPreset{{ID: "p1", Name: "演示应用", Options: LaunchOptions{APK: apkPath}}},
		[]Instance{{PID: 100, APK: apkPath, Package: "com.demo.app"}},
		[]SlotInfo{{Package: "com.demo.app", Name: "default"}},
	)
	if len(apps) != 1 {
		t.Fatalf("expected deduplicated 1 app, got %d", len(apps))
	}
	if apps[0].RunningCount != 1 || apps[0].SlotCount != 1 || apps[0].PresetID != "p1" {
		t.Fatalf("unexpected merged app entry: %+v", apps[0])
	}
}

func TestParseAapt2Badging(t *testing.T) {
	sample := `
package: name='com.eilocker.locker' versionCode='12' versionName='1.1.2'
application-label:'Smart Locker'
application-icon-160:'res/mipmap-mdpi-v4/ic_launcher.png'
application-icon-640:'res/mipmap-xxxhdpi-v4/ic_launcher_luggage.webp'
application-icon-65535:'res/mipmap-anydpi-v26/ic_launcher.xml'
launchable-activity: name='com.eilocker.locker.ui.LauncherActivity' label='' icon=''
`
	var entry AppEntry
	icon := parseAapt2Badging(sample, &entry)
	if entry.Package != "com.eilocker.locker" || entry.VersionName != "1.1.2" || entry.Label != "Smart Locker" {
		t.Fatalf("unexpected parsed metadata: %+v", entry)
	}
	if entry.LaunchActivity != "com.eilocker.locker.ui.LauncherActivity" {
		t.Fatalf("unexpected activity: %s", entry.LaunchActivity)
	}
	if icon != "res/mipmap-xxxhdpi-v4/ic_launcher_luggage.webp" {
		t.Fatalf("expected highest raster icon, got %s", icon)
	}
}

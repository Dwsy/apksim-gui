package apksim

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveDroppedAPK(t *testing.T) {
	dir := t.TempDir()

	apk := filepath.Join(dir, "测试 app.apk")
	if err := os.WriteFile(apk, []byte("apk"), 0o600); err != nil {
		t.Fatal(err)
	}
	apkURI := (&url.URL{Scheme: "file", Path: apk}).String()

	got, err := ResolveDroppedAPK([]string{apkURI})
	if err != nil {
		t.Fatalf("expected apk uri to resolve, got err: %v", err)
	}
	if got != apk {
		t.Fatalf("got %q, want %q", got, apk)
	}

	splitsDir := filepath.Join(dir, "splits")
	if err := os.Mkdir(splitsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(splitsDir, "base.apk"), []byte("apk"), 0o600); err != nil {
		t.Fatal(err)
	}
	splitsURI := (&url.URL{Scheme: "file", Path: splitsDir}).String()
	got, err = ResolveDroppedAPK([]string{splitsURI})
	if err != nil {
		t.Fatalf("expected splits dir to resolve, got err: %v", err)
	}
	if got != splitsDir {
		t.Fatalf("got %q, want %q", got, splitsDir)
	}

	emptyDir := filepath.Join(dir, "empty")
	if err := os.Mkdir(emptyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveDroppedAPK([]string{(&url.URL{Scheme: "file", Path: emptyDir}).String()}); err == nil {
		t.Fatal("expected empty dir to fail")
	}

	txt := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(txt, []byte("txt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveDroppedAPK([]string{(&url.URL{Scheme: "file", Path: txt}).String()}); err == nil {
		t.Fatal("expected .txt to fail")
	}

	if _, err := ResolveDroppedAPK([]string{"blob:http://localhost/abc#app.apk"}); err == nil || !strings.Contains(err.Error(), "浏览器预览模式") {
		t.Fatalf("expected web blob error, got %v", err)
	}
}

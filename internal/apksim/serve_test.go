package apksim

import (
	"reflect"
	"testing"
)

func TestServeBuildArgs(t *testing.T) {
	opts := DefaultServeOptions()
	opts.Port = 9001
	opts.Codec = "h264"
	opts.Bitrate = 4000
	opts.Quality = 80
	opts.Apps = []string{"/tmp/a.apk", "/tmp/b.apk"}

	args, err := opts.BuildArgs()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{
		"serve",
		"--bind", "127.0.0.1",
		"--port", "9001",
		"--codec", "h264",
		"--bitrate", "4000",
		"--quality", "80",
		"--allow-logcat",
		"--apps", "/tmp/a.apk",
		"--apps", "/tmp/b.apk",
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("got %v, want %v", args, want)
	}
	if got := opts.URL(); got != "http://127.0.0.1:9001" {
		t.Fatalf("unexpected url: %q", got)
	}
}

func TestServeBuildArgsRejectsInvalid(t *testing.T) {
	opts := DefaultServeOptions()
	opts.Port = 0
	if _, err := opts.BuildArgs(); err == nil {
		t.Fatalf("expected error for port 0")
	}
	opts.Port = 8765
	opts.Codec = "avi"
	if _, err := opts.BuildArgs(); err == nil {
		t.Fatalf("expected error for unsupported codec")
	}
}

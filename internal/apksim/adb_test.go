package apksim

import "testing"

func TestParseAdbDevices(t *testing.T) {
	raw := `List of devices attached
* daemon not running; starting now at tcp:5037
emulator-5554	device product:apksim model:Pixel_9 device:emu64
localhost:5600	offline
`
	devs := parseAdbDevices(raw)
	if len(devs) != 2 {
		t.Fatalf("expected 2 devices, got %d", len(devs))
	}
	if devs[0].Serial != "emulator-5554" || devs[0].State != "device" || devs[0].Model != "Pixel_9" || devs[0].Product != "apksim" {
		t.Fatalf("unexpected first device: %+v", devs[0])
	}
	if devs[1].Serial != "localhost:5600" || devs[1].State != "offline" {
		t.Fatalf("unexpected second device: %+v", devs[1])
	}
}

func TestEscapeAdbText(t *testing.T) {
	if got := escapeAdbText("hello world test"); got != "hello%sworld%stest" {
		t.Fatalf("unexpected escaped text: %q", got)
	}
}

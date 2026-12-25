//go:build darwin && arm64

package surfaceview

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

//go:embed lib/macos-arm64/libapksim-live.dylib
var binary []byte

var (
	loadOnce       sync.Once
	loadErr        error
	createView     func() uintptr
	setTarget      func(uintptr, int32, int32, int32)
	closeView      func(uintptr)
	setSkin        func(uintptr, string)
	setObserver    func(uintptr, uintptr)
	nativeContexts sync.Map
	nativeObserver uintptr
	sendAction     func(uintptr, string)
)

func Options() []nsgo.Option {
	return []nsgo.Option{nsgo.Component("apksim-surface", newView)}
}

func Available() bool { return true }

func loadNative() {
	exe, err := os.Executable()
	if err == nil {
		name := filepath.Join(filepath.Dir(exe), "..", "Frameworks", "libapksim-live.dylib")
		if _, err = os.Stat(name); err == nil {
			var h uintptr
			h, loadErr = purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_LOCAL)
			if loadErr == nil {
				bind(h)
			}
			return
		}
	}
	f, err := os.CreateTemp("", "apksim-live-*.dylib")
	if err != nil {
		loadErr = err
		return
	}
	defer os.Remove(f.Name())
	_, err = f.Write(binary)
	closeErr := f.Close()
	if err != nil {
		loadErr = err
		return
	}
	if closeErr != nil {
		loadErr = closeErr
		return
	}
	h, err := purego.Dlopen(f.Name(), purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		loadErr = err
		return
	}
	bind(h)
}

func bind(h uintptr) {
	purego.RegisterLibFunc(&createView, h, "apk_live_new")
	purego.RegisterLibFunc(&setTarget, h, "apk_live_set")
	purego.RegisterLibFunc(&closeView, h, "apk_live_close")
	purego.RegisterLibFunc(&setSkin, h, "apk_live_skin")
	purego.RegisterLibFunc(&setObserver, h, "apk_live_observe")
	nativeObserver = purego.NewCallback(func(handle, kind, value uintptr) {
		if ctx, ok := nativeContexts.Load(handle); ok {
			ctx.(*core.NativeContext).Emit(nativeString(kind), nativeString(value))
		}
	})
	purego.RegisterLibFunc(&sendAction, h, "apk_live_action")
}

func nativeString(addr uintptr) string {
	if addr == 0 {
		return ""
	}
	p := unsafe.Pointer(addr)
	buf := make([]byte, 0, 128)
	for i := 0; i < 65536; i++ {
		b := *(*byte)(unsafe.Add(p, i))
		if b == 0 {
			break
		}
		buf = append(buf, b)
	}
	return string(buf)
}

type nativeView struct {
	handle uintptr
	cx     *core.NativeContext
	native bool
	target string
}

func newView(cx *core.NativeContext) core.NativeComponent {
	loadOnce.Do(loadNative)
	if loadErr != nil {
		n := objc.ID(objc.GetClass("NSView")).Send(objc.RegisterName("new"))
		cx.Emit("error", fmt.Sprintf("IOSurface: %v", loadErr))
		return &nativeView{handle: uintptr(n), cx: cx}
	}
	v := &nativeView{handle: createView(), cx: cx, native: true}
	nativeContexts.Store(v.handle, cx)
	setObserver(v.handle, nativeObserver)
	return v
}
func (v *nativeView) View() any { return v.handle }
func (v *nativeView) SetProp(name string, value any) {
	if !v.native {
		return
	}
	if name == "visual" {
		s, _ := value.(string)
		setSkin(v.handle, s)
		return
	}
	if name != "target" {
		return
	}
	target, _ := value.(string)
	if target == v.target {
		return
	}
	items := strings.Split(target, ":")
	if len(items) != 3 {
		return
	}
	pid, e1 := strconv.Atoi(items[0])
	port, e2 := strconv.Atoi(items[1])
	if e1 != nil || e2 != nil {
		return
	}
	language := int32(0)
	if items[2] == "zh-CN" {
		language = 1
	}
	v.target = target
	setTarget(v.handle, int32(pid), int32(port), language)
}
func (v *nativeView) Command(name string, args any) {
	if !v.native {
		return
	}
	if name == "action" {
		if cmd, ok := args.(string); ok && !strings.ContainsAny(cmd, "\r\n") {
			sendAction(v.handle, cmd)
		}
		return
	}
	if name == "reconnect" {
		target := v.target
		v.target = ""
		v.SetProp("target", target)
	}
}
func (v *nativeView) Close() {
	if v.native {
		setObserver(v.handle, 0)
		nativeContexts.Delete(v.handle)
		closeView(v.handle)
	} else if v.handle != 0 {
		objc.ID(v.handle).Send(objc.RegisterName("release"))
	}
	v.handle = 0
}

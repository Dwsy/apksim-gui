package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dengwenyu/apksim-gui/internal/apksim"
	"github.com/dengwenyu/apksim-gui/internal/surfaceview"
	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderLiveInstance(cx *core.Scope, s *appState, colors ui.Colors, inst apksim.Instance) core.Node {
	if !surfaceview.Available() {
		return workspaceui.EmptyState{Icon: lucide.Monitor, Title: s.t("实时画面"), Hint: s.t("本机 IOSurface 实时画面仅支持 Apple Silicon macOS。")}
	}
	ref := &core.Ref{}
	endpoint := core.NewMemo(cx, func() string {
		cur := s.selectedInstance()
		if cur == nil || cur.PID != inst.PID || cur.ControlPort == 0 {
			return ""
		}
		return fmt.Sprintf("%d:%d:%s", cur.PID, cur.ControlPort, s.uiLocale.Get())
	})
	errText := core.NewSignal(cx, "")
	telemetry := core.NewSignal(cx, liveTelemetry{})
	status := core.NewSignal(cx, s.t("等待实时画面"))
	skinInfo := core.NewSignal(cx, "")
	skinValue := core.NewSignal(cx, "")
	skinOptions := newSliceSignal(cx, []ui.Option[string]{})
	currentLayout := core.NewSignal(cx, apksim.SkinLayout{})
	visual := core.NewSignal(cx, "")
	actualPkg := core.NewSignal(cx, "")
	actualSlot := core.NewSignal(cx, "")
	ctx, cancel := context.WithCancel(context.Background())
	cx.Cleanup(cancel)
	archives := map[string]*apksim.NativeSkinArchive{}
	loading := map[string]bool{}
	skinKinds := map[string]string{}
	go func() {
		list, err := apksim.ListNativeSkins(ctx, s.env)
		cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				skinInfo.Set(err.Error())
				return
			}
			options := []ui.Option[string]{{Value: "off", Label: s.t("关闭原生皮肤")}}
			for _, skin := range list {
				skinKinds[skin.Name] = skin.Kind
				title := skin.Title
				if title == "" {
					title = skin.Name
				}
				options = append(options, ui.Option[string]{Value: skin.Name, Label: title})
			}
			skinOptions.Set(options)
		})
	}()
	renderSkin := func(layout apksim.SkinLayout, a *apksim.NativeSkinArchive) {
		if ctx.Err() != nil {
			return
		}
		v, err := a.Visual(layout)
		if err != nil {
			visual.Set("")
			skinInfo.Set(err.Error())
			return
		}
		encoded, err := json.Marshal(v)
		if err != nil {
			visual.Set("")
			skinInfo.Set(err.Error())
			return
		}
		visual.Set(string(encoded))
		skinInfo.Set("")
	}
	receiveSkin := func(reply string) {
		layout, err := apksim.ParseSkinLayout(reply)
		if err != nil {
			visual.Set("")
			skinInfo.Set(err.Error())
			return
		}
		if layout == currentLayout.GetUntracked() {
			if layout.Name == "off" || visual.GetUntracked() != "" {
				skinInfo.Set("")
			}
			return
		}
		currentLayout.Set(layout)
		skinValue.Set(layout.Name)
		visual.Set("")
		if layout.Name == "off" {
			skinInfo.Set("")
			return
		}
		if a := archives[layout.Name]; a != nil {
			renderSkin(layout, a)
			return
		}
		skinInfo.Set(s.t("正在读取原生皮肤资源"))
		if loading[layout.Name] {
			return
		}
		loading[layout.Name] = true
		go func(name string) {
			a, err := apksim.ExportNativeSkin(ctx, s.env, name)
			cx.Post(func() {
				if ctx.Err() != nil {
					return
				}
				delete(loading, name)
				if err != nil {
					if currentLayout.GetUntracked().Name == name {
						skinInfo.Set(err.Error())
					}
					return
				}
				archives[name] = a
				if l := currentLayout.GetUntracked(); l.Name == name {
					renderSkin(l, a)
				}
			})
		}(layout.Name)
	}
	action := func(cmd string) {
		if endpoint.GetUntracked() != "" {
			ref.Command("action", cmd)
		}
	}
	resolution := core.NewSignal(cx, "")
	typed := core.NewSignal(cx, "")
	return core.View{
		Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0), Gap: workspaceui.SpaceXS, Padding: core.All(workspaceui.SpaceS)},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS},
				Children: []core.Node{
					ui.Button{Text: s.t("重连画面"), Icon: lucide.RefreshCw, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { errText.Set(""); ref.Command("reconnect", nil) }},
					core.Text{Content: s.t("直接点击、拖动、滚轮及键盘"), Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FlexBasis: core.Pt(0)}), StyleFunc: ui.Colored(colors.Muted), MaxLines: 1},
					ui.Button{Text: s.t("常用操作"), Icon: lucide.PanelRight, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { s.liveActionsOpen.Set(!s.liveActionsOpen.GetUntracked()) }},
				},
			},
			core.Show{When: func() bool { return errText.Get() != "" }, Then: func(*core.Scope) core.Node { return workspaceui.Banner{Tone: workspaceui.Danger, Text: errText.Get()} }},
			core.View{
				Style: core.Style{Direction: core.Row, FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0), Gap: workspaceui.SpaceS},
				Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						target := endpoint.Get()
						if target == "" {
							return workspaceui.EmptyState{Icon: lucide.Monitor, Title: s.t("等待实例控制口就绪")}
						}
						return core.Native{
							Component: "apksim-surface", Ref: ref, TestID: "live-iosurface", Label: s.t("实时画面"),
							PropsFunc: func() map[string]any { return map[string]any{"target": target, "visual": visual.Get()} },
							Style:     core.Style{FlexGrow: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
							OnError:   func(err error) { errText.Set(err.Error()) },
							OnEvent: func(name string, data any) {
								payload := fmt.Sprint(data)
								switch name {
								case "error":
									errText.Set(payload)
								case "status":
									status.Set(payload)
								case "telemetry":
									var v liveTelemetry
									if json.Unmarshal([]byte(payload), &v) == nil {
										telemetry.Set(v)
									}
								case "skin":
									receiveSkin(payload)
								case "skinError":
									skinInfo.Set(payload)
								case "stats":
									if pkg, slot := liveDataIdentity(payload); pkg != "" {
										actualPkg.Set(pkg)
										actualSlot.Set(slot)
									}
								}
							},
						}
					}),
					core.Show{When: s.liveActionsOpen.Get, Then: func(cx *core.Scope) core.Node {
						return core.Scroll{Style: core.Style{Width: core.Pt(240), FlexShrink: core.NoShrink, MinHeight: core.Pt(0)}, Children: []core.Node{
							core.View{Style: core.Style{Gap: workspaceui.SpaceS, Padding: core.All(workspaceui.SpaceXS)}, Children: []core.Node{
								core.Text{Content: s.t("实时信息"), Style: ui.TypeHeading},
								core.Dynamic(func(cx *core.Scope) core.Node {
									v := telemetry.Get()
									display := "—"
									if v.Width > 0 {
										display = fmt.Sprintf("%d × %d px", v.Width, v.Height)
									}
									return core.View{Style: core.Style{Gap: 3, Padding: core.All(workspaceui.SpaceS), CornerRadius: ui.RadiusCard, BorderWidth: 1}, StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Border(), Background: colors.Raised()} }, Children: []core.Node{
										core.Text{Content: "IOSurface", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
										core.Text{Content: display, Style: ui.TypeHeading},
										core.Text{Content: fmt.Sprintf("%.1f FPS  ·  %.2f ms", v.FPS, v.Ms), Style: ui.TypeBody, Selectable: core.SelectableOn},
										core.Text{Content: status.Get(), MaxLines: 2, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
									}}
								}),

								hDivider(colors),
								core.Dynamic(func(cx *core.Scope) core.Node {
									it := s.selectedInstance()
									if it == nil || it.PID != inst.PID {
										return nil
									}
									pkg := actualPkg.Get()
									if pkg == "" {
										pkg = s.resolveInstancePackage(it.Package, it.APK, it.APKName)
									}
									slot := actualSlot.Get()
									if slot == "" {
										slot = it.Slot
									}
									return liveOverview(cx, s, colors, *it, pkg, slot)
								}),
								hDivider(colors),
								core.Text{Content: s.t("常用操作"), Style: ui.TypeHeading},
								core.Text{Content: s.t("apksim 原生皮肤"), Style: ui.TypeCaption},
								ui.Select[string]{Label: s.t("apksim 原生皮肤"), Placeholder: s.t("读取当前皮肤"), Value: skinValue.Get, OptionsFunc: skinOptions.Get, OnChange: func(name string) {
									if name != "" {
										skinInfo.Set(s.t("正在切换原生皮肤"))
										action("skin " + name)
										resolution.Set("")
									}
								}, Style: core.Style{MinWidth: core.Pt(200)}},
								core.Text{Content: s.t("切换真实设备；尺寸不匹配时皮肤自动关闭。"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
								core.Show{When: func() bool { _ = skinOptions.Get(); return skinKinds[skinValue.Get()] == "foldable" }, Then: func(*core.Scope) core.Node {
									return ui.Button{Text: s.t("折叠 / 展开"), Icon: lucide.Smartphone, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { action("fold toggle") }}
								}},
								core.Show{When: func() bool { return skinInfo.Get() != "" }, Then: func(*core.Scope) core.Node {
									return core.Text{Content: skinInfo.Get(), MaxLines: 4, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}
								}},
								hDivider(colors),
								core.Text{Content: s.t("Android 分辨率"), Style: ui.TypeCaption},
								ui.Select[string]{Label: s.t("Android 分辨率"), Placeholder: s.t("当前设备尺寸"), Value: resolution.Get, OnChange: func(v string) {
									resolution.Set(v)
									if v != "" {
										action("device " + v)
									}
								}, Options: []ui.Option[string]{
									{Value: "phone", Label: s.t("手机 · 默认")},
									{Value: "360x640@2", Label: "720 × 1280 · 2×"},
									{Value: "540x960@2", Label: "1080 × 1920 · 2×"},
									{Value: "960x540@2", Label: "1920 × 1080 · 2×"},
									{Value: "tablet", Label: s.t("平板 · 默认")},
								}, Style: core.Style{MinWidth: core.Pt(200)}},
								core.Text{Content: s.t("实时调整 Android 尺寸和密度。"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},

								hDivider(colors),
								core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 4}, Children: []core.Node{
									ui.Button{Text: s.t("返回"), Icon: lucide.ArrowLeft, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { action("back") }},
									ui.Button{Text: s.t("回到主屏"), Icon: lucide.House, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { action("home") }},
									ui.Button{Text: s.t("恢复应用"), Icon: lucide.Play, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { action("resume") }},
									ui.Button{Text: s.t("向左旋转"), Icon: lucide.RotateCcw, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { resolution.Set(""); action("rotate left") }},
									ui.Button{Text: s.t("向右旋转"), Icon: lucide.RotateCw, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { resolution.Set(""); action("rotate right") }},
									ui.Button{Text: s.t("截屏 /tmp"), Icon: lucide.Camera, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() {
										prefix := "shot "
										if k := skinValue.GetUntracked(); k != "" && k != "off" {
											prefix = "shot --skin "
										}
										action(prefix + filepath.Join("/tmp", fmt.Sprintf("apksim-%d-%d.png", inst.PID, time.Now().UnixMilli())))
									}},
								}},
								hDivider(colors),
								core.Input{Label: s.t("输入文字"), Placeholder: s.t("输入文字"), Value: typed.Get, OnChange: typed.Set, Style: core.Style{Height: core.Pt(28)}},
								ui.Button{Text: s.t("发送文字"), Size: ui.SizeSmall, Variant: ui.ButtonPrimary, OnPress: func() {
									v := typed.GetUntracked()
									if v != "" {
										action("type64 " + base64.StdEncoding.EncodeToString([]byte(v)))
										typed.Set("")
									}
								}},
							}},
						}}
					}},
				},
			},
		},
	}
}

type liveTelemetry struct {
	Width, Height int
	FPS, Ms       float64
	Frames, Drops int64
}

func liveDataIdentity(stats string) (string, string) {
	_, tail, ok := strings.Cut(stats, " data=")
	if !ok {
		return "", ""
	}
	path, _, ok := strings.Cut(tail, " clockAheadMs=")
	if !ok {
		return "", ""
	}
	slot := filepath.Base(path)
	pkg := filepath.Base(filepath.Dir(path))
	if filepath.Base(filepath.Dir(filepath.Dir(path))) != "data" || slot == "." || pkg == "." {
		return "", ""
	}
	return pkg, slot
}

func liveOverview(cx *core.Scope, s *appState, colors ui.Colors, it apksim.Instance, pkg, slot string) core.Node {
	val := func(v string) string {
		if v == "" {
			return "—"
		}
		return v
	}
	port := func(p int) string {
		if p <= 0 {
			return "—"
		}
		return strconv.Itoa(p)
	}
	nodes := []core.Node{
		core.Text{Content: fmt.Sprintf("PID %d · %s · %s", it.PID, val(it.Status), val(it.Uptime)), Style: ui.TypeCaption, Selectable: core.SelectableOn},
		core.Text{Content: "Core " + val(s.env.Version), Style: ui.TypeCaption, Selectable: core.SelectableOn},
		core.Text{Content: val(pkg), MaxLines: 2, Style: ui.TypeCaption, Selectable: core.SelectableOn},
		core.Text{Content: s.t("数据槽") + ": " + val(slot), MaxLines: 2, Style: ui.TypeCaption, Selectable: core.SelectableOn},
		core.Text{Content: fmt.Sprintf("ADB %s · Ctrl %s", port(it.AdbPort), port(it.ControlPort)), Style: ui.TypeCaption, Selectable: core.SelectableOn},
	}
	if it.HasMetrics {
		nodes = append(nodes, core.Text{Content: fmt.Sprintf("CPU %.1f%% · RSS %.0f MiB", it.CPUPercent, it.MemoryMiB), Style: ui.TypeCaption, Selectable: core.SelectableOn})
	}
	return core.View{Style: core.Style{Gap: 3, Padding: core.All(workspaceui.SpaceXS)}, Children: nodes}
}

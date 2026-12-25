package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dengwenyu/apksim-gui/internal/apksim"
	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderLaunchView(cx *core.Scope, s *appState) core.Node {
	colors := ui.ColorsOf(cx)

	pipelineStrip := core.Dynamic(func(cx *core.Scope) core.Node {
		if a := s.formLaunchAttempt(); a != nil {
			return renderLaunchAttemptStrip(cx, s, *a)
		}
		return nil
	})

	tabs := ui.Tabs[string]{
		Variant: ui.TabsSegmented,
		Equal:   true,
		Label:   s.t("启动配置分组"),
		Value:   s.launchTab.Get,
		OnChange: func(v string) {
			s.launchTab.Set(v)
		},
		Options: []ui.Option[string]{
			{Value: "general", Label: s.tr("launch.tab.general")},
			{Value: "advanced", Label: s.tr("launch.tab.advanced")},
			{Value: "inject", Label: s.tr("launch.tab.presets")},
			{Value: "compat", Label: s.tr("launch.tab.preflight")},
		},
	}

	tabBody := core.Dynamic(func(cx *core.Scope) core.Node {
		switch s.launchTab.Get() {
		case "advanced":
			return renderLaunchAdvancedTab(cx, s, colors)
		case "inject":
			return renderLaunchInjectTab(cx, s)
		case "compat":
			return renderLaunchCompatTab(cx, s, colors)
		default:
			return renderLaunchGeneralTab(cx, s, colors)
		}
	})

	return core.Dynamic(func(cx *core.Scope) core.Node {
		apk := strings.TrimSpace(s.apkPath.Get())
		apps := s.apps.Get()
		var matchedApp *apksim.AppEntry
		for i := range apps {
			if apk != "" && filepath.Clean(apps[i].APKPath) == filepath.Clean(apk) {
				c := apps[i]
				matchedApp = &c
				break
			}
		}

		displayName := s.t("未选择目标 APK")
		pkgText := s.t("请从下拉选择应用或拖入 APK 文件")
		if matchedApp != nil {
			displayName = matchedApp.Label
			if matchedApp.Package != "" {
				pkgText = matchedApp.Package
			} else {
				pkgText = filepath.Base(apk)
			}
		} else if apk != "" {
			displayName = filepath.Base(apk)
			pkgText = s.t("未入库 APK")
		}

		slotPrefix := strings.TrimSpace(s.dataSlots.Get())
		slotBadgeText := s.t("槽池: default / instance-N")
		if slotPrefix != "" {
			slotBadgeText = fmt.Sprintf(s.t("槽前缀: %s-N"), slotPrefix)
		}

		appRows := make([]core.Node, 0, len(apps)+1)
		for _, item := range apps {
			a := item
			isSel := matchedApp != nil && filepath.Clean(a.APKPath) == filepath.Clean(matchedApp.APKPath)
			sub := a.Package
			if sub == "" {
				sub = filepath.Base(a.APKPath)
			}
			var trailing core.Node
			if a.PresetID != "" {
				trailing = ui.Badge{Text: s.t("已存配置"), Variant: ui.BadgeAccent}
			}
			appRows = append(appRows, ui.ListRow{
				Icon: lucide.Package,
				IconTint: func() core.Color {
					if isSel {
						return colors.Accent()
					}
					return colors.Muted()
				},
				Title:    a.Label,
				Subtitle: sub,
				Trailing: trailing,
				Selected: func() bool { return isSel },
				Label:    a.Label,
				OnPress:  func() { s.configureAppEntry(a) },
			})
		}

		leftChildren := []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceM)},
				Children: []core.Node{
					core.Text{Content: fmt.Sprintf(s.t("目标应用 (%d)"), len(apps)), Style: ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: ui.Colored(colors.Muted)},
					core.View{Style: core.Style{FlexGrow: 1}},
					ui.Button{
						Text:    s.t("新建/清空"),
						Size:    ui.SizeSmall,
						Variant: ui.ButtonGhost,
						OnPress: func() { s.resetLaunchForm() },
					},
				},
			},
			hDivider(colors),
			core.Scroll{
				Style: ui.FillRest,
				Children: []core.Node{
					core.View{
						Style:    core.Style{Padding: core.All(workspaceui.SpaceS), Gap: 4},
						Children: appRows,
					},
				},
			},
		}

		if matchedApp != nil && matchedApp.Package != "" {
			prefixes := apksim.SlotPrefixesForPackage(s.slots.Get(), matchedApp.Package)
			if len(prefixes) > 0 {
				slotNodes := []core.Node{
					ui.ListRow{
						Icon:     lucide.Database,
						IconTint: func() core.Color { if slotPrefix == "" { return colors.Accent() }; return colors.Muted() },
						Title:    s.t("默认自动"),
						Subtitle: "default / instance-N",
						Selected: func() bool { return slotPrefix == "" },
						OnPress:  func() { s.dataSlots.Set("") },
					},
				}
				for _, pfx := range prefixes {
					p := pfx
					isSlotSel := slotPrefix == p
					slotNodes = append(slotNodes, ui.ListRow{
						Icon:     lucide.Database,
						IconTint: func() core.Color { if isSlotSel { return colors.Accent() }; return colors.Muted() },
						Title:    p,
						Subtitle: p + "-N",
						Selected: func() bool { return isSlotSel },
						OnPress:  func() { s.dataSlots.Set(p) },
					})
				}
				leftChildren = append(leftChildren,
					hDivider(colors),
					core.View{
						Style: core.Style{Padding: core.All(workspaceui.SpaceS), Gap: 4},
						Children: append([]core.Node{
							core.View{
								Style:    core.Style{Padding: core.Symmetric(2, workspaceui.SpaceXS)},
								Children: []core.Node{core.Text{Content: s.t("目标数据槽前缀"), Style: ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: ui.Colored(colors.Muted)}},
							},
						}, slotNodes...),
					},
				)
			}
		}

		masterCol := core.View{
			Label:           s.t("拖拽 APK 或 splits 目录到此处启动"),
			OnFileDragEnter: func() { s.dragActive.Set(true) },
			OnFileDragLeave: func() { s.dragActive.Set(false) },
			OnFileDrop:      s.handleFileDrop,
			Style:           core.Style{Width: core.Pt(272), FlexShrink: core.Shrink(0), MinHeight: core.Pt(0)},
			StyleFunc: func() core.Style {
				kit := workspaceui.ColorsOf(cx)
				if s.dragActive.Get() {
					return core.Style{Background: kit.Selected()}
				}
				return core.Style{Background: colors.Surface()}
			},
			Children: leftChildren,
		}

		detailHeader := core.View{
			Style:     core.Style{Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceL), Gap: workspaceui.SpaceS},
			StyleFunc: func() core.Style { return core.Style{Background: colors.Surface()} },
			Children: []core.Node{
				core.View{
					Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS},
					Children: []core.Node{
						core.View{
							Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(180), Gap: 2},
							Children: []core.Node{
								core.View{
									Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS},
									Children: []core.Node{
										core.Text{Content: displayName, MaxLines: 1, Style: ui.TypeHeading},
										ui.Badge{Text: slotBadgeText, Variant: ui.BadgeAccent},
									},
								},
								core.Text{Content: pkgText, MaxLines: 1, Selectable: core.SelectableOn, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
							},
						},
						ui.Button{Text: s.t("保存"), Icon: lucide.BookmarkPlus, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: s.quickSavePreset},
						ui.Button{Text: s.t("预检"), Icon: lucide.ScanSearch, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() {
							s.launchTab.Set("compat")
							s.runCompat()
						}},
						ui.Button{Text: s.t("启动实例"), Icon: lucide.Play, Size: ui.SizeSmall, Variant: ui.ButtonPrimary, OnPress: func() {
							s.launchWithConfirm(s.currentLaunchOptions())
						}},
					},
				},
				core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS},
					Children: []core.Node{
						ui.Icon(lucide.Upload, 14, colors.Muted),
						core.Input{
							Label:       s.t("APK / .apks / .xapk / splits 目录"),
							Placeholder: s.t("输入或拖入 APK / .apks / .xapk / splits 目录路径"),
							Value:       s.apkPath.Get,
							OnChange:    s.apkPath.Set,
							OnSubmit:    func(string) { s.launchWithConfirm(s.currentLaunchOptions()) },
							Style: core.Style{
								FlexGrow:     1,
								MinWidth:     core.Pt(180),
								FontSize:     12,
								Height:       core.Pt(28),
								CornerRadius: ui.RadiusControl,
								BorderWidth:  1,
								Padding:      core.Symmetric(0, workspaceui.SpaceS),
							},
							StyleFunc: func() core.Style {
								return core.Style{Background: colors.Field(), BorderColor: colors.FieldBorder(), Color: colors.Text()}
							},
						},
					},
				},
			},
		}

		detailCol := core.View{
			Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0)},
			Children: []core.Node{
				detailHeader,
				hDivider(colors),
				core.Scroll{
					Style: ui.FillRest,
					Children: []core.Node{
						core.View{
							Style: core.Style{Padding: core.All(workspaceui.SpaceL), Gap: workspaceui.SpaceM},
							Children: []core.Node{
								pipelineStrip,
								tabs,
								tabBody,
								core.Text{
									Content:   s.t("注：启动器自动注入 TMPDIR=/tmp 以规避 Alma scratch 目录导致的 NoClassDefFoundError。"),
									Style:     ui.TypeCaption,
									StyleFunc: ui.Colored(colors.Muted),
								},
							},
						},
					},
				},
			},
		}

		return core.View{
			Style:    core.Style{Direction: core.Row, FlexGrow: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
			Children: []core.Node{masterCol, vDivider(colors), detailCol},
		}
	})
}

func compactInput(colors ui.Colors, label, placeholder string, val func() string, set func(string), minWidth core.Points) core.Node {
	return core.Input{
		Label:       label,
		Placeholder: placeholder,
		Value:       val,
		OnChange:    set,
		Style: core.Style{
			MinWidth:     core.Pt(minWidth),
			FlexGrow:     1,
			FontSize:     13,
			Height:       core.Pt(30),
			CornerRadius: ui.RadiusControl,
			BorderWidth:  1,
			Padding:      core.Symmetric(0, workspaceui.SpaceS),
		},
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Field(), BorderColor: colors.FieldBorder(), Color: colors.Text()}
		},
	}
}

type displayProfile struct {
	Value    string
	Title    string
	Subtitle string
	Meta     string
	Icon     func() *core.SVG
}

var phoneDisplayProfiles = []displayProfile{
	{Value: "phone", Title: "默认手机", Subtitle: "apksim 内置", Meta: "竖屏标准", Icon: lucide.Smartphone},
	{Value: "galaxy-s25", Title: "Galaxy S25", Subtitle: "旗舰竖屏", Meta: "内置预设", Icon: lucide.Smartphone},
	{Value: "galaxy-s25-ultra", Title: "Galaxy S25 Ultra", Subtitle: "大屏旗舰", Meta: "内置预设", Icon: lucide.Smartphone},
	{Value: "galaxy-a56", Title: "Galaxy A56", Subtitle: "主流中端", Meta: "内置预设", Icon: lucide.Smartphone},
	{Value: "360x640@3", Title: "FHD 1080×1920", Subtitle: "360×640 dp", Meta: "3x (480 dpi)", Icon: lucide.Smartphone},
	{Value: "412x915@2.625", Title: "FHD+ 1080×2400", Subtitle: "412×915 dp", Meta: "2.625x", Icon: lucide.Smartphone},
	{Value: "360x640@2", Title: "720p 720×1280", Subtitle: "360×640 dp", Meta: "2x (320 dpi)", Icon: lucide.Smartphone},
}

var tabletDisplayProfiles = []displayProfile{
	{Value: "tablet", Title: "默认平板", Subtitle: "apksim 内置", Meta: "横屏标准", Icon: lucide.Tablet},
	{Value: "desktop", Title: "Desktop 桌面", Subtitle: "宽屏窗口", Meta: "内置预设", Icon: lucide.Monitor},
	{Value: "foldable", Title: "Foldable 折叠屏", Subtitle: "展开态面板", Meta: "内置预设", Icon: lucide.Tablet},
	{Value: "tv", Title: "TV 电视", Subtitle: "横屏大屏", Meta: "内置预设", Icon: lucide.Tv},
	{Value: "1280x800@1.5", Title: "WXGA 1920×1200", Subtitle: "1280×800 dp", Meta: "1.5x (240 dpi)", Icon: lucide.Tablet},
	{Value: "1024x768@2", Title: "4:3 2048×1536", Subtitle: "1024×768 dp", Meta: "2x (320 dpi)", Icon: lucide.Tablet},
	{Value: "1366x768@1.5", Title: "宽屏 2049×1152", Subtitle: "1366×768 dp", Meta: "1.5x (240 dpi)", Icon: lucide.Monitor},
}

func isTabletDevice(dev string) bool {
	d := strings.ToLower(strings.TrimSpace(dev))
	for _, p := range tabletDisplayProfiles {
		if d == strings.ToLower(p.Value) {
			return true
		}
	}
	return false
}

func isKnownDisplayProfile(dev string) bool {
	d := strings.ToLower(strings.TrimSpace(dev))
	for _, p := range phoneDisplayProfiles {
		if d == strings.ToLower(p.Value) {
			return true
		}
	}
	for _, p := range tabletDisplayProfiles {
		if d == strings.ToLower(p.Value) {
			return true
		}
	}
	return false
}

func renderDevicePicker(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		current := strings.TrimSpace(s.device.Get())
		if current == "" {
			current = "phone"
		}
		tabletMode := isTabletDevice(current)
		profiles := phoneDisplayProfiles
		if tabletMode {
			profiles = tabletDisplayProfiles
		}
		isCustom := !isKnownDisplayProfile(current)

		typeCard := func(title, desc string, icon func() *core.SVG, selected bool, onPress func()) core.Node {
			return core.View{
				Role:    core.RoleButton,
				Label:   title,
				OnPress: func(core.PressEvent) { onPress() },
				Style: core.Style{
					FlexGrow:     1,
					MinWidth:     core.Pt(220),
					Direction:    core.Row,
					AlignItems:   core.AlignCenter,
					Gap:          workspaceui.SpaceS,
					Padding:      core.All(workspaceui.SpaceM),
					CornerRadius: ui.RadiusCard,
					BorderWidth:  1,
				},
				StyleFunc: func() core.Style {
					kit := workspaceui.ColorsOf(cx)
					if selected {
						return core.Style{Background: kit.Selected(), BorderColor: colors.Accent()}
					}
					return core.Style{Background: colors.Raised(), BorderColor: colors.Border(), Hover: &core.Style{Background: colors.Hover()}}
				},
				Children: []core.Node{
					ui.Icon(icon, 20, func() core.Color {
						if selected {
							return colors.Accent()
						}
						return colors.Muted()
					}),
					core.View{
						Style: core.Style{Gap: 2},
						Children: []core.Node{
							core.Text{Content: title, Style: ui.TypeHeading},
							core.Text{Content: desc, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
						},
					},
				},
			}
		}

		var profileCards []core.Node
		for _, prof := range profiles {
			p := prof
			selected := strings.EqualFold(current, p.Value)
			profileCards = append(profileCards, core.View{
				Role:    core.RoleButton,
				Label:   p.Title + " " + p.Value,
				OnPress: func(core.PressEvent) { s.device.Set(p.Value) },
				Style: core.Style{
					Width:        core.Pt(188),
					FlexGrow:     1,
					MinWidth:     core.Pt(156),
					Direction:    core.Row,
					AlignItems:   core.AlignCenter,
					Gap:          workspaceui.SpaceS,
					Padding:      core.All(workspaceui.SpaceS),
					CornerRadius: ui.RadiusCard,
					BorderWidth:  1,
				},
				StyleFunc: func() core.Style {
					kit := workspaceui.ColorsOf(cx)
					if selected {
						return core.Style{Background: kit.Selected(), BorderColor: colors.Accent()}
					}
					return core.Style{Background: colors.Raised(), BorderColor: colors.Border(), Hover: &core.Style{Background: colors.Hover()}}
				},
				Children: []core.Node{
					ui.Icon(p.Icon, 16, func() core.Color {
						if selected {
							return colors.Accent()
						}
						return colors.Muted()
					}),
					core.View{
						Style: core.Style{Gap: 1, MinWidth: core.Pt(0)},
						Children: []core.Node{
							core.Text{Content: s.t(p.Title), MaxLines: 1, Style: ui.TypeBody},
							core.Text{Content: s.t(p.Subtitle), MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
							core.Text{Content: s.t(p.Meta), MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
						},
					},
				},
			})
		}

		profileCards = append(profileCards, core.View{
			Role:  core.RoleButton,
			Label: s.t("自定义分辨率"),
			OnPress: func(core.PressEvent) {
				if !isCustom {
					if tabletMode {
						s.device.Set("1280x800@1.5")
					} else {
						s.device.Set("412x915@2.625")
					}
				}
			},
			Style: core.Style{
				Width:        core.Pt(188),
				FlexGrow:     1,
				MinWidth:     core.Pt(156),
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          workspaceui.SpaceS,
				Padding:      core.All(workspaceui.SpaceS),
				CornerRadius: ui.RadiusCard,
				BorderWidth:  1,
			},
			StyleFunc: func() core.Style {
				kit := workspaceui.ColorsOf(cx)
				if isCustom {
					return core.Style{Background: kit.Selected(), BorderColor: colors.Accent()}
				}
				return core.Style{Background: colors.Raised(), BorderColor: colors.Border(), Hover: &core.Style{Background: colors.Hover()}}
			},
			Children: []core.Node{
				ui.Icon(lucide.SlidersHorizontal, 16, func() core.Color {
					if isCustom {
						return colors.Accent()
					}
					return colors.Muted()
				}),
				core.View{
					Style: core.Style{Gap: 1},
					Children: []core.Node{
						core.Text{Content: s.t("自定义"), Style: ui.TypeBody},
						core.Text{Content: "WxH@density", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
						core.Text{Content: s.t("单位 dp"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
					},
				},
			},
		})

		customRow := ui.FormSection{
			Title:  s.t("当前 --device 参数"),
			Footer: s.t("支持内置名称或 WxH[@density]（单位 dp，density 范围 0.75-4，例如 360x640@3）。"),
			Children: []core.Node{
				ui.FormRow{
					Icon:    lucide.Smartphone,
					Title:   s.t("设备 / 分辨率"),
					Control: compactInput(colors, s.t("设备预设"), s.t("phone 或 360x640@3"), s.device.Get, s.device.Set, 220),
				},
			},
		}

		return core.View{
			Style: core.Style{Gap: workspaceui.SpaceM},
			Children: []core.Node{
				core.View{
					Style: core.Style{Gap: workspaceui.SpaceXS},
					Children: []core.Node{
						core.Text{Content: s.t("设备类型"), Style: ui.TypeHeading},
						core.Text{Content: s.t("手机默认竖屏启动，平板 / 桌面 / 电视默认横屏启动。"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
						core.View{
							Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: workspaceui.SpaceS, Padding: core.Edges{Top: workspaceui.SpaceXS}},
							Children: []core.Node{
								typeCard(s.t("手机 (Phone)"), s.t("竖屏面板，标准手机密度"), lucide.Smartphone, !tabletMode, func() {
									s.device.Set("phone")
								}),
								typeCard(s.t("平板与大屏 (Tablet)"), s.t("横屏面板，平板 / 桌面 / TV 密度"), lucide.Tablet, tabletMode, func() {
									s.device.Set("tablet")
								}),
							},
						},
					},
				},
				core.View{
					Style: core.Style{Gap: workspaceui.SpaceXS},
					Children: []core.Node{
						core.Text{Content: s.t("分辨率预设"), Style: ui.TypeHeading},
						core.Text{Content: s.t("点击预设快速切换，或在下方直接输入自定义 dp 分辨率。"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
						core.View{
							Style:    core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: workspaceui.SpaceS, Padding: core.Edges{Top: workspaceui.SpaceXS}},
							Children: profileCards,
						},
					},
				},
				customRow,
			},
		}
	})
}

func renderLaunchGeneralTab(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	devicePicker := renderDevicePicker(cx, s, colors)

	deviceSection := ui.FormSection{
		Title: s.t("设备与窗口"),
		Children: []core.Node{
			ui.FormRow{
				Icon:  lucide.Cpu,
				Title: s.t("运行引擎 (--engine)"),
				Control: core.View{
					Style: core.Style{MinWidth: core.Pt(260)},
					Children: []core.Node{
						ui.Select[string]{
							Value:    s.engine.Get,
							OnChange: s.engine.Set,
							Options: []ui.Option[string]{
								{Value: apksim.EngineApksim, Label: s.t("apksim（默认，原生快速启动）")},
								{Value: apksim.EngineDroidsim, Label: s.t("droidsim（Google Android CLI 备用）")},
							},
						},
					},
				},
			},
			core.Show{
				When: func() bool { return s.engine.Get() == apksim.EngineDroidsim },
				Then: func(*core.Scope) core.Node {
					msg := s.t("droidsim 模式仅支持 --headless、--activity、--device（预设名）、--control、--fresh、--debug、--anr-timeout 与 --timeout；不兼容的参数会在启动前被拒绝，不会静默忽略。")
					if !s.env.HasDroidsimPack {
						msg = s.t("尚未检测到本机 ~/.apksim，首次使用 droidsim 需先在终端运行 ANDROID_CLI_APKSIM=1 android apksim --version。")
					}
					return workspaceui.Banner{
						Tone: workspaceui.Warning,
						Icon: lucide.Info,
						Text: msg,
					}
				},
			},
			ui.FormRow{
				Icon:    lucide.Play,
				Title:   s.t("启动 Activity"),
				Detail:  s.t("留空自动解析主入口"),
				Control: compactInput(colors, s.t("启动 Activity"), "PKG/.MainActivity", s.activity.Get, s.activity.Set, 220),
			},
			ui.FormRow{
				Icon:  lucide.LayoutGrid,
				Title: s.t("窗口形态"),
				Control: core.View{
					Style: core.Style{MinWidth: core.Pt(220)},
					Children: []core.Node{
						ui.Select[string]{
							Value:    s.windowMode.Get,
							OnChange: s.windowMode.Set,
							Options: []ui.Option[string]{
								{Value: "front", Label: s.t("front（独立前置窗口）")},
								{Value: "canvas", Label: s.t("canvas（菜单栏栈图标）")},
								{Value: "headless", Label: s.t("headless（无窗口仍渲染）")},
							},
						},
					},
				},
			},
			ui.FormRow{
				Icon:  lucide.SunMoon,
				Title: s.t("外观主题"),
				Control: core.View{
					Style: core.Style{MinWidth: core.Pt(200)},
					Children: []core.Node{
						ui.Select[string]{
							Value:    s.launchAppear.Get,
							OnChange: s.launchAppear.Set,
							Options: []ui.Option[string]{
								{Value: "system", Label: s.t("跟随系统")},
								{Value: "light", Label: s.t("浅色")},
								{Value: "dark", Label: s.t("深色")},
							},
						},
					},
				},
			},
		},
	}

	envSection := ui.FormSection{
		Title: s.t("区域与调试端口"),
		Children: []core.Node{
			ui.FormRow{
				Icon:    lucide.Globe,
				Title:   s.t("语言 (--locale)"),
				Control: compactInput(colors, s.t("语言"), "zh-CN", s.locale.Get, s.locale.Set, 220),
			},
			ui.FormRow{
				Icon:    lucide.Clock,
				Title:   s.t("时区 (--timezone)"),
				Control: compactInput(colors, s.t("时区"), "Asia/Shanghai", s.timezone.Get, s.timezone.Set, 220),
			},
			ui.FormRow{
				Icon:    lucide.Terminal,
				Title:   s.t("adb 调试口 (--adb)"),
				Control: compactInput(colors, s.t("adb 调试口"), "emulator / auto / 5600", s.adbMode.Get, s.adbMode.Set, 220),
			},
			ui.FormRow{
				Icon:    lucide.SlidersHorizontal,
				Title:   s.t("控制口 (--control)"),
				Control: compactInput(colors, s.t("控制口"), "auto / 7400", s.controlMode.Get, s.controlMode.Set, 220),
			},
		},
	}

	slotSection := ui.FormSection{
		Title: s.t("数据槽与运行选项"),
		Children: []core.Node{
			ui.FormRow{
				Icon:    lucide.Database,
				Title:   s.t("数据槽前缀 (--data-slots)"),
				Detail:  s.t("仅接受 [a-z][a-z0-9]{0,15}，生成 NAME-0/1…；留空使用 default / instance-N"),
				Control: compactInput(colors, s.t("数据槽前缀"), s.t("例如 dev1（无连字符）"), s.dataSlots.Get, s.dataSlots.Set, 220),
			},
			ui.FormRow{
				Icon:    lucide.Hash,
				Title:   s.t("设备序列号 (--serial)"),
				Detail:  s.t("留空按数据槽自动派生"),
				Control: compactInput(colors, s.t("设备序列号"), s.t("留空按槽派生"), s.serial.Get, s.serial.Set, 220),
			},
			ui.FormRow{
				Icon:   lucide.RotateCcw,
				Title:  s.t("启动前清空槽 (--fresh)"),
				Detail: s.t("仅清空本次分配槽数据，启动前仍会弹出二次确认"),
				Control: ui.Switch{
					Label:    s.t("启动前清空槽"),
					Checked:  s.fresh.Get,
					OnChange: s.fresh.Set,
				},
			},
			ui.FormRow{
				Icon:   lucide.ScrollText,
				Title:  s.t("抄送 logcat 到 stderr"),
				Detail: s.t("等价于设置 APKSIM_LOGCAT=1"),
				Control: ui.Switch{
					Label:    s.t("抄送 logcat 到 stderr"),
					Checked:  s.enableLogcat.Get,
					OnChange: s.enableLogcat.Set,
				},
			},
		},
	}

	return core.View{
		Style:    core.Style{Gap: workspaceui.SpaceM},
		Children: []core.Node{deviceSection, slotSection, envSection, devicePicker},
	}
}

func renderLaunchAdvancedTab(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	displaySection := ui.FormSection{
		Title: s.t("设备形态与窗口增强"),
		Children: []core.Node{
			ui.FormRow{
				Icon:   lucide.Smartphone,
				Title:  s.t("折叠屏姿态"),
				Detail: s.t("仅折叠屏机型生效（--fold）"),
				Control: core.View{
					Style: core.Style{MinWidth: core.Pt(200)},
					Children: []core.Node{
						ui.Select[string]{
							Value:    s.fold.Get,
							OnChange: s.fold.Set,
							Options: []ui.Option[string]{
								{Value: "", Label: s.t("默认")},
								{Value: "open", Label: s.t("展开 (open)")},
								{Value: "half", Label: s.t("半折 (half)")},
								{Value: "closed", Label: s.t("外屏 (closed)")},
							},
						},
					},
				},
			},
			ui.FormRow{
				Icon:    lucide.Type,
				Title:   s.t("字体缩放比例"),
				Detail:  s.t("例如 0.85 / 1.0 / 1.3（--font-scale）"),
				Control: compactInput(colors, s.t("字体缩放"), s.t("留空默认 1.0"), s.fontScale.Get, s.fontScale.Set, 220),
			},
			ui.FormRow{
				Icon:   lucide.Layers,
				Title:  s.t("窗口始终置顶"),
				Detail: s.t("保持模拟器窗口浮在其他窗口上方（--float-on-top）"),
				Control: ui.Switch{
					Label:    s.t("窗口置顶"),
					Checked:  s.floatOnTop.Get,
					OnChange: s.floatOnTop.Set,
				},
			},
		},
	}

	netSection := ui.FormSection{
		Title: s.t("网络模拟与沙箱"),
		Children: []core.Node{
			ui.FormRow{
				Icon:   lucide.Globe,
				Title:  s.t("网络环境模拟"),
				Detail: s.t("弱网/离线/丢包测试（--network-profile）"),
				Control: core.View{
					Style: core.Style{MinWidth: core.Pt(200)},
					Children: []core.Node{
						ui.Select[string]{
							Value:    s.networkProfile.Get,
							OnChange: s.networkProfile.Set,
							Options: []ui.Option[string]{
								{Value: "normal", Label: s.t("正常网络")},
								{Value: "offline", Label: s.t("离线 (offline)")},
								{Value: "3g", Label: s.t("弱网 (3g)")},
								{Value: "lossy", Label: s.t("丢包 (lossy)")},
							},
						},
					},
				},
			},
			ui.FormRow{
				Icon:   lucide.Ban,
				Title:  s.t("完全禁用网络"),
				Detail: s.t("断开全部出站连接（--no-network）"),
				Control: ui.Switch{
					Label:    s.t("禁用网络"),
					Checked:  s.noNetwork.Get,
					OnChange: s.noNetwork.Set,
				},
			},
			ui.FormRow{
				Icon:   lucide.ShieldAlert,
				Title:  s.t("关闭运行时沙箱"),
				Detail: s.t("仅排障时启用（--no-sandbox）"),
				Control: ui.Switch{
					Label:    s.t("关闭沙箱"),
					Checked:  s.noSandbox.Get,
					OnChange: s.noSandbox.Set,
				},
			},
			ui.FormRow{
				Icon:   lucide.Square,
				Title:  s.t("进程退出后不自动重启"),
				Detail: s.t("默认会自动拉起（--no-relaunch-on-exit）"),
				Control: ui.Switch{
					Label:    s.t("退出不自动重启"),
					Checked:  s.noRelaunch.Get,
					OnChange: s.noRelaunch.Set,
				},
			},
		},
	}

	debugSection := ui.FormSection{
		Title: s.t("调试、录制与原生库兼容"),
		Children: []core.Node{
			ui.FormRow{
				Icon:    lucide.Terminal,
				Title:   s.t("JDWP 调试端口"),
				Detail:  s.t("留空关闭，例如 5005（--debug）"),
				Control: compactInput(colors, s.t("调试端口"), s.t("例如 5005"), s.debugPort.Get, s.debugPort.Set, 220),
			},
			ui.FormRow{
				Icon:    lucide.ScanSearch,
				Title:   s.t("UI 检查开关"),
				Detail:  "names,recompositions,attributes（--ui-inspect）",
				Control: compactInput(colors, s.t("UI 检查"), s.t("留空默认关闭"), s.uiInspect.Get, s.uiInspect.Set, 220),
			},
			ui.FormRow{
				Icon:    lucide.Activity,
				Title:   s.t("飞行记录器通道"),
				Detail:  s.t("input,logcat,net,db,screen 或 all（--rec）"),
				Control: compactInput(colors, s.t("录制通道"), s.t("例如 all"), s.recChannels.Get, s.recChannels.Set, 220),
			},
			ui.FormRow{
				Icon:    lucide.Clock,
				Title:   s.t("ANR 超时阈值（秒）"),
				Detail:  s.t("默认 5，设为 0 关闭（--anr-timeout）"),
				Control: compactInput(colors, s.t("ANR 超时"), "5", s.anrTimeout.Get, s.anrTimeout.Set, 220),
			},
			ui.FormRow{
				Icon:    lucide.Clock,
				Title:   s.t("运行时限（秒）"),
				Detail:  s.t("到期自动退出（--timeout）"),
				Control: compactInput(colors, s.t("运行超时"), s.t("留空不限制"), s.timeoutSec.Get, s.timeoutSec.Set, 220),
			},
			ui.FormRow{
				Icon:   lucide.Cpu,
				Title:  s.t("迁移共享数据页（实验性）"),
				Detail: s.t("macOS 加载 4KB 对齐 .so 库（--move-shared-data）"),
				Control: ui.Switch{
					Label:    s.t("迁移共享数据页"),
					Checked:  s.moveSharedData.Get,
					OnChange: s.moveSharedData.Set,
				},
			},
			core.View{
				Style:    core.Style{Padding: core.All(workspaceui.SpaceM)},
				Children: []core.Node{repeatableEditor(cx, s, s.t("跳过指定原生库（--skip-library NAME）"), s.t("例如 libfoo"), s.newSkipLibrary, s.skipLibraries)},
			},
		},
	}

	return core.View{
		Style:    core.Style{Gap: workspaceui.SpaceM},
		Children: []core.Node{displaySection, netSection, debugSection},
	}
}

func renderLaunchInjectTab(cx *core.Scope, s *appState) core.Node {
	return ui.FormSection{
		Title:  s.t("预置注入（支持重复增减）"),
		Footer: s.t("将在启动时依次注入对应 --data-file / --sdcard-file / --setting / --broadcast 参数。"),
		Children: []core.Node{
			core.View{
				Style: core.Style{Padding: core.All(workspaceui.SpaceM), Gap: workspaceui.SpaceM},
				Children: []core.Node{
					repeatableEditor(cx, s, "--data-file PATH=VALUE", "files/datastore/user_info.preferences_pb=...", s.newDataFile, s.dataFiles),
					repeatableEditor(cx, s, "--sdcard-file PATH=VALUE", s.t("text:hello 或 base64"), s.newSdcardFile, s.sdcardFiles),
					repeatableEditor(cx, s, "--setting NS:KEY=VALUE", "global:adb_enabled=1", s.newSetting, s.settings),
					repeatableEditor(cx, s, "--broadcast ACTION;...", "com.example.ACT;es:k=v", s.newBroadcast, s.broadcasts),
				},
			},
		},
	}
}

func renderLaunchCompatTab(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if s.compatLoading.Get() {
			return workspaceui.EmptyState{
				Icon:  lucide.LoaderCircle,
				Title: s.t("正在执行 apksim compat --json 静态预检..."),
				Hint:  s.t("检查 ABI、16KB 页共享与缺失符号。"),
			}
		}
		if msg := s.compatError.Get(); msg != "" {
			return workspaceui.Banner{Tone: workspaceui.Danger, Icon: lucide.CircleAlert, Text: msg}
		}
		r := s.compatReport.Get()
		if r == nil {
			return workspaceui.EmptyState{
				Icon:  lucide.ScanSearch,
				Title: s.t("尚未执行兼容性预检"),
				Hint:  s.t("点击顶部「预检」按钮，静态检查当前 APK 的 ABI 与依赖库。"),
				Actions: []core.Node{
					ui.Button{Text: s.t("立即预检"), Icon: lucide.ScanSearch, Variant: ui.ButtonPrimary, OnPress: s.runCompat},
				},
			}
		}
		items := []core.Node{
			workspaceui.Banner{
				Tone: workspaceui.Warning,
				Icon: lucide.Info,
				Text: s.t("说明：compat 输出的 likely blocker 为静态依赖预测，不是最终判决书；16KB 页共享提示在部分 APK 上仍可正常首帧，需以实际运行为准。"),
			},
		}
		for _, f := range r.Findings {
			items = append(items, workspaceui.Banner{
				Tone: formatCompatTone(f.Status),
				Icon: lucide.TriangleAlert,
				Text: fmt.Sprintf("[%s] %s: %s", f.Status, f.Check, f.Message),
			})
		}
		var libRows []core.Node
		for _, lib := range r.Libraries {
			if len(lib.MissingImports) > 0 || len(lib.MissingDependencies) > 0 || lib.SharedCodeData16K {
				detail := fmt.Sprintf(s.t("16KB 冲突=%v · missingDeps=%d · missingImports=%d"), lib.SharedCodeData16K, len(lib.MissingDependencies), len(lib.MissingImports))
				if len(lib.MissingImports) > 0 {
					preview := lib.MissingImports
					if len(preview) > 6 {
						preview = preview[:6]
					}
					detail += " (" + strings.Join(preview, ", ") + ")"
				}
				libRows = append(libRows, ui.ListRow{
					Icon:     lucide.CircleAlert,
					IconTint: colors.Warn,
					Title:    lib.Name,
					Subtitle: detail,
				})
			}
		}
		nodes := []core.Node{
			ui.FormSection{
				Title: fmt.Sprintf(s.t("预检概要 · %s（min API %d / target %d / ABI: %s）"), r.Package, r.MinSDK, r.TargetSDK, strings.Join(r.ABIs, ", ")),
				Children: []core.Node{
					core.View{
						Style:    core.Style{Padding: core.All(workspaceui.SpaceS), Gap: workspaceui.SpaceXS},
						Children: items,
					},
				},
			},
		}
		if len(libRows) > 0 {
			nodes = append(nodes, ui.FormSection{
				Title:    fmt.Sprintf(s.t("风险原生库 (%d)"), len(libRows)),
				Children: libRows,
			})
		}
		return core.View{Style: core.Style{Gap: workspaceui.SpaceM}, Children: nodes}
	})
}

func repeatableEditor(cx *core.Scope, s *appState, label, placeholder string, draft *core.Signal[string], list *sliceSignal[string]) core.Node {
	colors := ui.ColorsOf(cx)
	add := func() {
		v := strings.TrimSpace(draft.GetUntracked())
		if v == "" {
			return
		}
		list.Set(append(append([]string{}, list.GetUntracked()...), v))
		draft.Set("")
	}
	return core.View{
		Style: core.Style{Gap: workspaceui.SpaceXS},
		Children: []core.Node{
			core.Text{Content: label, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			workspaceui.Row(
				core.Input{
					Label:       label,
					Placeholder: placeholder,
					Value:       draft.Get,
					OnChange:    draft.Set,
					OnSubmit:    func(string) { add() },
					Style:       core.Style{FlexGrow: 1, FontSize: 13, Height: core.Pt(ui.ButtonHeight), CornerRadius: ui.RadiusControl, BorderWidth: 1, Padding: core.Symmetric(0, workspaceui.SpaceS)},
					StyleFunc: func() core.Style {
						return core.Style{Background: colors.Field(), BorderColor: colors.FieldBorder(), Color: colors.Text()}
					},
				},
				ui.Button{Text: s.t("添加"), Icon: lucide.Plus, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: add},
			),
			core.Dynamic(func(cx *core.Scope) core.Node {
				items := list.Get()
				if len(items) == 0 {
					return nil
				}
				nodes := make([]core.Node, 0, len(items))
				for idx, it := range items {
					i := idx
					nodes = append(nodes, workspaceui.Row(
						core.Text{Content: it, Selectable: core.SelectableOn, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})},
						ui.IconButton{Label: s.t("移除 ") + it, Icon: lucide.Trash, OnPress: func() {
							cur := list.GetUntracked()
							if i < len(cur) {
								next := append(append([]string{}, cur[:i]...), cur[i+1:]...)
								list.Set(next)
							}
						}},
					))
				}
				return core.View{Style: core.Style{Gap: workspaceui.SpaceXS}, Children: nodes}
			}),
		},
	}
}

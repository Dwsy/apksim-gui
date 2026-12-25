package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/dengwenyu/apksim-gui/internal/apksim"
	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderAppsView(cx *core.Scope, s *appState) core.Node {
	colors := ui.ColorsOf(cx)

	toolbar := core.View{
		Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS},
		Children: []core.Node{
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(200)},
				Children: []core.Node{
					workspaceui.SearchField{
						Placeholder: s.t("过滤应用名 / 包名 / APK 路径"),
						Value:       s.appSearch.Get,
						OnChange:    s.appSearch.Set,
					},
				},
			},
			ui.Button{
				Text:    s.t("刷新应用与图标"),
				Icon:    lucide.RefreshCw,
				Size:    ui.SizeSmall,
				Variant: ui.ButtonSecondary,
				OnPress: s.refreshApps,
			},
		},
	}

	body := core.Dynamic(func(cx *core.Scope) core.Node {
		if s.appsLoading.Get() && len(s.apps.Get()) == 0 {
			return workspaceui.EmptyState{
				Icon:  lucide.LoaderCircle,
				Title: s.t("正在扫描应用与提取图标..."),
				Hint:  s.t("首次解析较大 APK 可能需要 1-2 秒。"),
			}
		}
		items := s.filteredApps()
		if len(items) == 0 {
			return workspaceui.EmptyState{
				Icon:  lucide.LayoutGrid,
				Title: s.t("暂无匹配应用"),
				Hint:  s.t("将 APK / .apks / .xapk / splits 目录拖入窗口即可打开启动配置并提取图标，或保存为预设。"),
				Actions: []core.Node{
					ui.Button{Text: s.t("导入 APK"), Icon: lucide.Play, Variant: ui.ButtonPrimary, OnPress: func() { s.openLaunchSheet("general") }},
					ui.Button{Text: s.t("刷新扫描"), Icon: lucide.RefreshCw, Variant: ui.ButtonSecondary, OnPress: s.refreshApps},
				},
			}
		}

		cards := make([]core.Node, 0, len(items))
		for _, it := range items {
			app := it
			cards = append(cards, renderAppCard(cx, s, app, colors))
		}
		return core.View{
			Style: core.Style{
				Direction: core.Row,
				Wrap:      core.Wrap,
				Gap:       workspaceui.SpaceM,
			},
			Children: cards,
		}
	})

	return core.Scroll{
		Style: ui.FillRest,
		Children: []core.Node{
			core.View{
				Style:    core.Style{Padding: core.All(workspaceui.SpaceL), Gap: workspaceui.SpaceM},
				Children: []core.Node{toolbar, body},
			},
		},
	}
}

var (
	iconCacheMu  sync.Mutex
	iconCacheURI = map[string]string{}
)

func cachedIconURI(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	key := hex.EncodeToString(sum[:8])
	iconCacheMu.Lock()
	defer iconCacheMu.Unlock()
	if uri, ok := iconCacheURI[key]; ok {
		return uri
	}
	dir := filepath.Join(os.TempDir(), "apksim-gui-icons")
	_ = os.MkdirAll(dir, 0o755)
	ext := ".png"
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xD8 {
		ext = ".jpg"
	} else if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		ext = ".webp"
	}
	p := filepath.Join(dir, key+ext)
	if _, err := os.Stat(p); err != nil {
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return ""
		}
	}
	uri := "file://" + p
	iconCacheURI[key] = uri
	return uri
}

func renderAppIcon(cx *core.Scope, app apksim.AppEntry, colors ui.Colors, size core.Points) core.Node {
	if len(app.IconBytes) > 0 {
		src := core.ImageSource{Data: app.IconBytes}
		if uri := cachedIconURI(app.IconBytes); uri != "" {
			src = core.Src(uri)
		}
		return core.Image{
			Source:     src,
			ResizeMode: core.Contain,
			Label:      app.Label + " 图标",
			Style: core.Style{
				Width:        core.Pt(size),
				Height:       core.Pt(size),
				CornerRadius: ui.RadiusCard,
			},
		}
	}
	monogram := firstRuneUpper(app.Label)
	return core.View{
		Label: app.Label + " 默认图标",
		Style: core.Style{
			Width:          core.Pt(size),
			Height:         core.Pt(size),
			CornerRadius:   ui.RadiusCard,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
		},
		StyleFunc: func() core.Style {
			kit := workspaceui.ColorsOf(cx)
			return core.Style{Background: kit.Selected()}
		},
		Children: []core.Node{
			core.Text{Content: monogram, Style: ui.TypeTitle, StyleFunc: ui.Colored(colors.Accent)},
		},
	}
}

func renderAppCard(cx *core.Scope, s *appState, app apksim.AppEntry, colors ui.Colors) core.Node {
	metaLine := app.Package
	if metaLine == "" {
		metaLine = filepath.Base(app.APKPath)
	}
	if app.VersionName != "" {
		metaLine += " · v" + app.VersionName
	}

	badges := []core.Node{}
	if app.RunningCount > 0 {
		badges = append(badges, core.View{
			Role:  core.RoleButton,
			Label: fmt.Sprintf(s.t("查看 %s 运行中实例"), app.Label),
			OnPress: func(core.PressEvent) {
				insts := s.instancesForApp(app)
				if len(insts) > 0 {
					s.selectInstancePID(insts[0].PID)
				}
				s.instanceTab.Set("logs")
				s.section.Set(navInstances)
			},
			Style: core.Style{
				CornerRadius: ui.RadiusControl,
				BorderWidth:  1,
			},
			StyleFunc: func() core.Style {
				return core.Style{BorderColor: core.Transparent, Hover: &core.Style{BorderColor: colors.Accent()}}
			},
			Children: []core.Node{
				ui.Badge{Text: fmt.Sprintf(s.t("运行中 %d"), app.RunningCount), Variant: ui.BadgeSuccess},
			},
		})
	}
	if app.SlotCount > 0 {
		badges = append(badges, core.View{
			Role:  core.RoleButton,
			Label: fmt.Sprintf(s.t("查看 %s 数据槽"), app.Label),
			OnPress: func(core.PressEvent) {
				s.selectedAppKey.Set(app.APKPath)
				s.slotsTab.Set("slots")
				s.section.Set(navSlots)
			},
			Style: core.Style{
				CornerRadius: ui.RadiusControl,
				BorderWidth:  1,
			},
			StyleFunc: func() core.Style {
				return core.Style{BorderColor: core.Transparent, Hover: &core.Style{BorderColor: colors.Accent()}}
			},
			Children: []core.Node{
				ui.Badge{Text: fmt.Sprintf(s.t("%d 个数据槽"), app.SlotCount), Variant: ui.BadgeNeutral},
			},
		})
	}
	if app.PresetID != "" {
		badges = append(badges, ui.Badge{Text: s.t("预设"), Variant: ui.BadgeAccent})
	} else if app.Source != "" {
		badges = append(badges, ui.Badge{Text: app.Source, Variant: ui.BadgeNeutral})
	}

	primaryText := s.t("启动")
	primaryIcon := lucide.Play
	primaryAction := func() { s.launchAppEntry(app) }
	if app.RunningCount > 0 {
		primaryText = s.t("新开实例")
		primaryIcon = lucide.CopyPlus
		primaryAction = func() { s.launchNewAppInstance(app, "", false) }
	}

	prefixes := apksim.SlotPrefixesForPackage(s.slots.GetUntracked(), app.Package)
	var primaryControl core.Node
	if app.RunningCount > 0 {
		runningInsts := s.instancesForApp(app)
		var dropdownItems []core.Node
		if len(runningInsts) > 0 {
			dropdownItems = append(dropdownItems, ui.MenuLabel{Text: s.t("运行中实例")})
			for _, item := range runningInsts {
				inst := item
				instIcon := lucide.LoaderCircle
				if inst.FirstFrame {
					instIcon = lucide.CircleCheck
				}
				dropdownItems = append(dropdownItems, ui.MenuItem{
					Text: fmt.Sprintf("PID %d · %s", inst.PID, slotOrDefault(inst.Slot)),
					Icon: instIcon,
					OnSelect: func() {
						s.selectInstancePID(inst.PID)
						s.instanceTab.Set("logs")
						s.section.Set(navInstances)
					},
				})
			}
			dropdownItems = append(dropdownItems, ui.MenuSeparator{})
		}
		dropdownItems = append(dropdownItems,
			ui.MenuLabel{Text: s.t("新开实例 · 选择数据槽")},
			ui.MenuItem{
				Text:     s.t("默认槽池 (default / instance-N)"),
				Icon:     lucide.CopyPlus,
				OnSelect: func() { s.launchNewAppInstance(app, "", false) },
			},
		)
		for _, pfx := range prefixes {
			p := pfx
			dropdownItems = append(dropdownItems, ui.MenuItem{
				Text:     fmt.Sprintf("%s (%s-N)", p, p),
				Icon:     lucide.Database,
				OnSelect: func() { s.launchNewAppInstance(app, p, false) },
			})
		}
		dropdownItems = append(dropdownItems,
			ui.MenuSeparator{},
			ui.MenuItem{
				Text:     s.t("配置并新开…"),
				Icon:     lucide.SlidersHorizontal,
				OnSelect: func() { s.configureAppEntry(app) },
			},
		)
		primaryControl = ui.Menu{
			Label:        fmt.Sprintf(s.t("选择 %s 实例或新开"), app.Label),
			OnOpenChange: s.trackMenuOpen,
			Trigger: ui.Button{
				Text:    fmt.Sprintf(s.t("实例 (%d) ▾"), app.RunningCount),
				Icon:    lucide.Layers,
				Size:    ui.SizeDefault,
				Variant: ui.ButtonPrimary,
				Style:   core.Style{MinWidth: core.Pt(118)},
			},
			Children: dropdownItems,
		}
	} else if len(prefixes) > 0 {
		dropdownItems := []core.Node{
			ui.MenuLabel{Text: s.t("选择数据槽启动")},
			ui.MenuItem{
				Text:     s.t("默认槽池 (default / instance-N)"),
				Icon:     lucide.Play,
				OnSelect: func() { s.launchNewAppInstance(app, "", false) },
			},
		}
		for _, pfx := range prefixes {
			p := pfx
			dropdownItems = append(dropdownItems, ui.MenuItem{
				Text:     fmt.Sprintf("%s (%s-N)", p, p),
				Icon:     lucide.Database,
				OnSelect: func() { s.launchNewAppInstance(app, p, false) },
			})
		}
		dropdownItems = append(dropdownItems,
			ui.MenuSeparator{},
			ui.MenuItem{
				Text:     s.t("配置并新开…"),
				Icon:     lucide.SlidersHorizontal,
				OnSelect: func() { s.configureAppEntry(app) },
			},
		)
		primaryControl = ui.Menu{
			Label:        fmt.Sprintf(s.t("选择数据槽启动 %s"), app.Label),
			OnOpenChange: s.trackMenuOpen,
			Trigger: ui.Button{
				Text:    s.t("启动 ▾"),
				Icon:    lucide.Play,
				Size:    ui.SizeDefault,
				Variant: ui.ButtonPrimary,
				Style:   core.Style{MinWidth: core.Pt(96)},
			},
			Children: dropdownItems,
		}
	} else {
		primaryControl = ui.Button{
			Text:    primaryText,
			Icon:    primaryIcon,
			Size:    ui.SizeDefault,
			Variant: ui.ButtonPrimary,
			Style:   core.Style{MinWidth: core.Pt(92)},
			OnPress: primaryAction,
		}
	}

	card := core.View{
		Role:    core.RoleButton,
		Label:   app.Label + s.t(" 多开管理"),
		OnPress: func(core.PressEvent) { s.selectedAppKey.Set(app.APKPath) },
		Style: core.Style{
			Padding:      core.All(workspaceui.SpaceM),
			Gap:          workspaceui.SpaceS,
			CornerRadius: ui.RadiusCard,
			BorderWidth:  1,
		},
		StyleFunc: func() core.Style {
			kit := workspaceui.ColorsOf(cx)
			if s.selectedAppKey.Get() == app.APKPath {
				return core.Style{Background: kit.Selected(), BorderColor: colors.Accent()}
			}
			return core.Style{Background: colors.Raised(), BorderColor: colors.Border(), Hover: &core.Style{Background: colors.Hover()}}
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceM},
				Children: []core.Node{
					renderAppIcon(cx, app, colors, 52),
					core.View{
						Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: workspaceui.SpaceXS},
						Children: []core.Node{
							core.Text{Content: app.Label, MaxLines: 1, Style: ui.TypeHeading},
							core.Text{Content: metaLine, MaxLines: 1, Selectable: core.SelectableOn, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
							core.View{
								Style:    core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: workspaceui.SpaceXS},
								Children: badges,
							},
						},
					},
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS},
				Children: []core.Node{
					primaryControl,
					core.View{Style: core.Style{FlexGrow: 1}},
					ui.IconButton{
						Label:   s.t("配置 ") + app.Label,
						Icon:    lucide.SlidersHorizontal,
						OnPress: func() { s.configureAppEntry(app) },
					},
					ui.IconButton{
						Label: s.t("预检 ") + app.Label,
						Icon:  lucide.ScanSearch,
						OnPress: func() {
							s.configureAppEntry(app)
							s.launchTab.Set("compat")
							s.runCompat()
						},
					},
				},
			},
		},
	}

	menuItems := []core.Node{
		ui.MenuItem{Text: primaryText, Icon: primaryIcon, OnSelect: primaryAction},
	}
	if app.RunningCount > 0 {
		menuItems = append(menuItems, ui.MenuItem{
			Text: s.t("查看运行实例与日志"),
			Icon: lucide.ScrollText,
			OnSelect: func() {
				insts := s.instancesForApp(app)
				if len(insts) > 0 {
					s.selectInstancePID(insts[0].PID)
				}
				s.instanceTab.Set("logs")
				s.section.Set(navInstances)
			},
		})
	}
	menuItems = append(menuItems,
		ui.MenuItem{
			Text:     s.t("配置参数"),
			Icon:     lucide.SlidersHorizontal,
			OnSelect: func() { s.configureAppEntry(app) },
		},
		ui.MenuItem{
			Text: s.t("预检"),
			Icon: lucide.ScanSearch,
			OnSelect: func() {
				s.configureAppEntry(app)
				s.launchTab.Set("compat")
				s.runCompat()
			},
		},
		ui.MenuSeparator{},
		ui.MenuItem{
			Text: s.t("检查数据库"),
			Icon: lucide.Database,
			OnSelect: func() {
				s.selectedAppKey.Set(app.APKPath)
				s.openDatabaseForPackage(app.Package, "")
			},
		},
		ui.MenuItem{
			Text: s.t("查看数据槽"),
			Icon: lucide.Folder,
			OnSelect: func() {
				s.selectedAppKey.Set(app.APKPath)
				s.slotsTab.Set("slots")
				s.section.Set(navSlots)
			},
		},
		ui.MenuItem{
			Text: s.t("在 Finder 中定位 APK"),
			Icon: lucide.ExternalLink,
			OnSelect: func() {
				if err := apksim.RevealInFinder(app.APKPath); err != nil {
					s.showNotice(ui.ToastError, s.t("打开 Finder 失败"), err.Error())
				}
			},
		},
	)
	if app.PresetID != "" {
		if p, ok := s.findPresetByID(app.PresetID); ok {
			menuItems = append(menuItems,
				ui.MenuItem{
					Text:    s.t("删除保存的配置"),
					Icon:    lucide.Trash,
					Variant: ui.MenuItemDanger,
					OnSelect: func() { s.requestDeletePreset(p) },
				},
			)
		}
	}
	if app.RunningCount > 0 {
		menuItems = append(menuItems,
			ui.MenuSeparator{},
			ui.MenuItem{
				Text:    s.t("停止全部运行实例"),
				Icon:    lucide.Square,
				Variant: ui.MenuItemDanger,
				OnSelect: func() {
					insts := s.instancesForApp(app)
					s.requestStopAllForApp(app, insts)
				},
			},
		)
	}

	return ui.ContextMenu{
		Trigger:      card,
		OnOpenChange: s.trackMenuOpen,
		Style: core.Style{
			Width:    core.Pt(270),
			FlexGrow: 1,
			MinWidth: core.Pt(240),
		},
		Children: menuItems,
	}
}

func renderAppInspector(cx *core.Scope, s *appState) core.Node {
	colors := ui.ColorsOf(cx)
	appPtr := s.selectedApp()
	if appPtr == nil {
		return workspaceui.EmptyState{
			Icon:  lucide.CopyPlus,
			Title: s.t("未选中应用"),
			Hint:  s.t("点击左侧任意应用卡片，在此管理多开实例与数据槽。"),
		}
	}
	app := *appPtr
	insts := s.instancesForApp(app)
	slots := s.slotsForApp(app)

	header := core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS},
		Children: []core.Node{
			renderAppIcon(cx, app, colors, 40),
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2},
				Children: []core.Node{
					core.Text{Content: app.Label, MaxLines: 1, Style: ui.TypeHeading},
					core.Text{Content: app.Package, MaxLines: 1, Selectable: core.SelectableOn, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
				},
			},
		},
	}

	multiSection := ui.FormSection{
		Title:  s.t("快速多开"),
		Footer: s.t("选择已有槽空间（NAME-0/1…）或填写新前缀（仅限 [a-z][a-z0-9]{0,15}）；留空使用 default / instance-N 默认槽池。"),
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				prefixes := apksim.SlotPrefixesForPackage(s.slots.Get(), app.Package)
				opts := []ui.Option[string]{
					{Value: "", Label: s.t("默认槽池 (default / instance-N)")},
				}
				cur := strings.TrimSpace(s.multiSlotPrefix.Get())
				foundCur := cur == ""
				for _, p := range prefixes {
					opts = append(opts, ui.Option[string]{
						Value: p,
						Label: fmt.Sprintf("%s (%s-0, %s-1…)", p, p, p),
					})
					if p == cur {
						foundCur = true
					}
				}
				if !foundCur && cur != "" && apksim.IsValidSlotPrefix(cur) {
					opts = append(opts, ui.Option[string]{
						Value: cur,
						Label: fmt.Sprintf(s.t("新建：%s"), cur),
					})
				}
				return ui.FormRow{
					Icon:  lucide.Layers,
					Title: s.t("选择槽空间"),
					Control: core.View{
						Style: core.Style{MinWidth: core.Pt(180), FlexGrow: 1},
						Children: []core.Node{
							ui.Select[string]{
								Value:    s.multiSlotPrefix.Get,
								OnChange: s.multiSlotPrefix.Set,
								Options:  opts,
							},
						},
					},
				}
			}),
			ui.FormRow{
				Icon:  lucide.Database,
				Title: s.t("新建前缀"),
				Control: core.Input{
					Label:       s.t("多开数据槽前缀"),
					Placeholder: s.t("小写字母/数字，如 dev1"),
					Value:       s.multiSlotPrefix.Get,
					OnChange:    s.multiSlotPrefix.Set,
					Style: core.Style{
						MinWidth:     core.Pt(140),
						FlexGrow:     1,
						FontSize:     12,
						Height:       core.Pt(28),
						CornerRadius: ui.RadiusControl,
						BorderWidth:  1,
						Padding:      core.Symmetric(0, workspaceui.SpaceXS),
					},
					StyleFunc: func() core.Style {
						return core.Style{Background: colors.Field(), BorderColor: colors.FieldBorder(), Color: colors.Text()}
					},
				},
			},
			ui.FormRow{
				Icon:   lucide.RotateCcw,
				Title:  s.t("清空槽 (--fresh)"),
				Detail: s.t("启动前弹窗二次确认"),
				Control: ui.Switch{
					Label:    s.t("清空槽"),
					Checked:  s.multiFresh.Get,
					OnChange: s.multiFresh.Set,
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: workspaceui.SpaceXS, Padding: core.All(workspaceui.SpaceS)},
				Children: []core.Node{
					ui.Button{
						Text:    s.t("新开实例"),
						Icon:    lucide.CopyPlus,
						Size:    ui.SizeSmall,
						Variant: ui.ButtonPrimary,
						OnPress: func() {
							s.launchNewAppInstance(app, s.multiSlotPrefix.GetUntracked(), s.multiFresh.GetUntracked())
						},
					},
					ui.Button{
						Text:    s.t("完整配置"),
						Icon:    lucide.SlidersHorizontal,
						Size:    ui.SizeSmall,
						Variant: ui.ButtonSecondary,
						OnPress: func() { s.configureAppEntry(app) },
					},
				},
			},
		},
	}

	var instRows []core.Node
	for _, item := range insts {
		inst := item
		statusIcon := lucide.LoaderCircle
		if inst.FirstFrame {
			statusIcon = lucide.CircleCheck
		}
		title := fmt.Sprintf("PID %d", inst.PID)
		if inst.Slot != "" {
			title += " · " + inst.Slot
		}
		sub := inst.Device
		if inst.AdbPort > 0 {
			sub += fmt.Sprintf(" · adb %d", inst.AdbPort)
		}
		if inst.ControlPort > 0 {
			sub += fmt.Sprintf(" · ctrl %d", inst.ControlPort)
		}
		instRows = append(instRows, ui.ListRow{
			Icon:     statusIcon,
			IconTint: statusColor(colors, inst.FirstFrame),
			Title:    title,
			Subtitle: sub,
			Trailing: workspaceui.Row(
				ui.IconButton{
					Label: fmt.Sprintf(s.t("服务 PID %d"), inst.PID),
					Icon:  lucide.Server,
					OnPress: func() {
						s.selectedPID.Set(inst.PID)
						s.section.Set(navMirror)
					},
				},
				ui.IconButton{
					Label: fmt.Sprintf(s.t("查看 PID %d 日志"), inst.PID),
					Icon:  lucide.ScrollText,
					OnPress: func() {
						s.selectedPID.Set(inst.PID)
						s.instanceTab.Set("logs")
						s.section.Set(navInstances)
					},
				},
				ui.IconButton{
					Label:   fmt.Sprintf(s.t("停止 PID %d"), inst.PID),
					Icon:    lucide.Square,
					OnPress: func() { s.requestStop(inst) },
				},
			),
		})
	}
	if len(instRows) == 0 {
		instRows = append(instRows, core.View{
			Style: core.Style{Padding: core.All(workspaceui.SpaceS)},
			Children: []core.Node{
				core.Text{Content: s.t("当前无运行中实例，点击「新开实例」即可多开。"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			},
		})
	}
	if len(insts) > 1 {
		instRows = append(instRows, core.View{
			Style: core.Style{Padding: core.All(workspaceui.SpaceS)},
			Children: []core.Node{
				ui.Button{
					Text:    fmt.Sprintf(s.t("停止全部 (%d)"), len(insts)),
					Icon:    lucide.Square,
					Size:    ui.SizeSmall,
					Variant: ui.ButtonDanger,
					OnPress: func() { s.requestStopAllForApp(app, insts) },
				},
			},
		})
	}
	instSection := ui.FormSection{
		Title:    fmt.Sprintf(s.t("运行中实例 (%d)"), len(insts)),
		Children: instRows,
	}

	var slotRows []core.Node
	for _, sl := range slots {
		slot := sl
		stateText := s.t("空闲")
		badgeVar := ui.BadgeNeutral
		iconTint := colors.Accent
		if slot.InUse {
			stateText = s.t("占用")
			badgeVar = ui.BadgeWarn
			iconTint = colors.Warn
		}
		sub := fmt.Sprintf(s.t("%d 个文件"), len(slot.Files))
		if len(slot.PreferencesPBs) > 0 {
			sub += " · " + strings.Join(slot.PreferencesPBs, ", ")
		}
		slotRows = append(slotRows, ui.ListRow{
			Icon:     lucide.Folder,
			IconTint: iconTint,
			Title:    slot.Name,
			Subtitle: sub,
			Trailing: workspaceui.Row(
				ui.Badge{Text: stateText, Variant: badgeVar},
				ui.IconButton{
					Label:    s.t("使用槽启动 ") + slot.Name,
					Icon:     lucide.Play,
					Disabled: func() bool { return slot.InUse },
					OnPress:  func() { s.launchAppInSlot(app, slot) },
				},
				ui.IconButton{
					Label: s.t("复制槽路径 ") + slot.Name,
					Icon:  lucide.Copy,
					OnPress: func() {
						cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(slot.Path)}}}})
						s.showNotice(ui.ToastSuccess, s.t("已复制槽路径"), slot.Path)
					},
				},
				ui.IconButton{
					Label:    s.t("删除槽 ") + slot.Name,
					Icon:     lucide.Trash,
					Disabled: func() bool { return slot.InUse },
					OnPress:  func() { s.requestDeleteSlot(slot) },
				},
			),
		})
	}
	if len(slotRows) == 0 {
		slotRows = append(slotRows, core.View{
			Style: core.Style{Padding: core.All(workspaceui.SpaceS)},
			Children: []core.Node{
				core.Text{Content: s.t("暂无数据槽。启动时填写前缀可创建具名隔离槽。"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			},
		})
	}
	slotSection := ui.FormSection{
		Title:    fmt.Sprintf(s.t("数据槽 (%d)"), len(slots)),
		Children: slotRows,
	}

	sections := []core.Node{header, multiSection}
	if app.PresetID != "" {
		if preset, ok := s.findPresetByID(app.PresetID); ok {
			sections = append(sections, ui.FormSection{
				Title:  s.t("已保存配置"),
				Footer: s.t("每个 APK 维护一份已保存配置，删除后不影响已创建的数据槽或 APK 文件。"),
				Children: []core.Node{
					ui.ListRow{
						Icon:     lucide.Bookmark,
						Title:    preset.Name,
						Subtitle: app.APKPath,
						Trailing: ui.Button{
							Text:    s.t("删除保存的配置"),
							Icon:    lucide.Trash,
							Size:    ui.SizeSmall,
							Variant: ui.ButtonDanger,
							OnPress: func() { s.requestDeletePreset(preset) },
						},
					},
				},
			})
		}
	}
	sections = append(sections, instSection, slotSection)

	return core.Scroll{
		Style: ui.FillRest,
		Children: []core.Node{
			core.View{
				Style:    core.Style{Padding: core.All(workspaceui.SpaceM), Gap: workspaceui.SpaceM},
				Children: sections,
			},
		},
	}
}

func firstRuneUpper(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "A"
	}
	r, _ := utf8.DecodeRuneInString(s)
	return strings.ToUpper(string(r))
}

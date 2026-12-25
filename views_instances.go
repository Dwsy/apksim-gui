package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/dengwenyu/apksim-gui/internal/apksim"
	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func vDivider(colors ui.Colors) core.Node {
	return core.View{
		Style: core.Style{Width: core.Pt(1), FlexShrink: core.Shrink(0)},
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Border()}
		},
	}
}

func hDivider(colors ui.Colors) core.Node {
	return core.View{
		Style: core.Style{Height: core.Pt(1), FlexShrink: core.Shrink(0)},
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Border()}
		},
	}
}

func renderInstancesView(cx *core.Scope, s *appState) core.Node {
	colors := ui.ColorsOf(cx)
	isEmpty := core.NewMemo(cx, func() bool {
		return len(s.instances.Get()) == 0 && len(s.instanceHistory.Get()) == 0
	})
	return core.Dynamic(func(cx *core.Scope) core.Node {
		if isEmpty.Get() {
			return core.Scroll{
				Style: ui.FillRest,
				Children: []core.Node{
					core.View{
						Style: core.Style{Padding: core.All(workspaceui.SpaceXL)},
						Children: []core.Node{
							workspaceui.EmptyState{
								Icon:  lucide.Layers,
								Title: s.t("当前无运行中实例"),
								Hint:  s.t("可直接将 APK / .apks / .xapk / splits 目录拖入窗口启动，或在「应用」页一键启动 / 多开。"),
								Actions: []core.Node{
									ui.Button{Text: s.t("导入 APK"), Icon: lucide.Play, Variant: ui.ButtonPrimary, OnPress: func() { s.openLaunchSheet("general") }},
									ui.Button{Text: s.t("前往应用"), Icon: lucide.LayoutGrid, Variant: ui.ButtonSecondary, OnPress: func() { s.section.Set(navApps) }},
									ui.Button{Text: s.t("刷新"), Icon: lucide.RefreshCw, Variant: ui.ButtonSecondary, OnPress: s.refresh},
								},
							},
						},
					},
				},
			}
		}

		masterSig := core.NewMemo(cx, func() string {
			return instancesStructureSignature(s.instances.Get())
		})
		masterPane := core.Dynamic(func(cx *core.Scope) core.Node {
			_ = masterSig.Get()
			return renderInstancesMasterCol(cx, s, colors)
		})
		detailPane := core.Dynamic(func(cx *core.Scope) core.Node {
			_ = s.selectedPID.Get()
			_ = s.selectedHistoryKey.Get()
			return renderInstanceDetail(cx, s, colors)
		})

		return ui.ResizablePanelGroup{
			Axis:        base.Horizontal,
			HandleLabel: s.t("调整实例列表宽度"),
			Panels: []base.ResizablePanel{
				{
					Size:     s.instanceListWidth.Get,
					MinSize:  minInstanceListWidth,
					MaxSize:  maxInstanceListWidth,
					OnResize: s.setInstanceListWidth,
					Children: []core.Node{masterPane},
				},
				{
					MinSize:  320,
					Children: []core.Node{detailPane},
				},
			},
		}
	})
}

func renderInstancesMasterCol(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	q := strings.ToLower(strings.TrimSpace(s.search.Get()))
	allInsts := s.instances.GetUntracked()
	var filtered []apksim.Instance
	if q == "" {
		filtered = allInsts
	} else {
		for _, it := range allInsts {
			hay := strings.ToLower(fmt.Sprintf("%d %s %s %s %s %s", it.PID, it.APKName, it.Package, it.Slot, it.Owner, it.AdbSerial))
			if strings.Contains(hay, q) {
				filtered = append(filtered, it)
			}
		}
	}
	filteredHist := s.filteredHistory()
	filterMode := s.instanceFilter.Get()

	leftHeader := core.View{
		Style: core.Style{
			Padding: core.All(workspaceui.SpaceM),
			Gap:     workspaceui.SpaceS,
		},
		Children: []core.Node{
			workspaceui.SearchField{
				Placeholder: s.t("过滤 PID / 包名 / 槽名"),
				Keys:        "mod+f",
				Value:       s.search.Get,
				OnChange:    s.search.Set,
			},
			ui.Tabs[string]{
				Variant:  ui.TabsSegmented,
				Equal:    true,
				Size:     ui.SizeSmall,
				Label:    s.t("实例状态筛选"),
				Value:    s.instanceFilter.Get,
				OnChange: s.instanceFilter.Set,
				Options: []ui.Option[string]{
					{Value: "all", Label: fmt.Sprintf("%s (%d)", s.tr("instances.filter.all"), len(filtered)+len(filteredHist))},
					{Value: "running", Label: fmt.Sprintf("%s (%d)", s.tr("instances.filter.run"), len(filtered))},
					{Value: "history", Label: fmt.Sprintf("%s (%d)", s.tr("instances.filter.hist"), len(filteredHist))},
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS},
				Children: []core.Node{
					core.Text{Content: fmt.Sprintf(s.t("运行中 %d · 历史 %d"), len(filtered), len(filteredHist)), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
					core.View{Style: core.Style{FlexGrow: 1}},
					ui.Button{
						Text:    s.t("导入 APK"),
						Icon:    lucide.Plus,
						Size:    ui.SizeSmall,
						Variant: ui.ButtonSecondary,
						OnPress: func() { s.openLaunchSheet("general") },
					},
				},
			},
		},
	}

	rows := make([]core.Node, 0, len(filtered))
	selectedPID := s.selectedPID.Get()
	selectedHistKey := s.selectedHistoryKey.Get()
	if filterMode == "all" || filterMode == "running" {
		if filterMode == "all" && len(filtered) > 0 {
			rows = append(rows, core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(4, workspaceui.SpaceXS)},
				Children: []core.Node{
					core.Text{Content: fmt.Sprintf(s.t("运行中 (%d)"), len(filtered)), Style: ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: ui.Colored(colors.Up)},
				},
			})
		}
		for _, it := range filtered {
		inst := it
		isSelected := inst.PID == selectedPID
		statusIcon := lucide.LoaderCircle
		if inst.FirstFrame {
			statusIcon = lucide.CircleCheck
		}
		title := strings.TrimSuffix(inst.APKName, ".apk")
		if title == "" {
			title = inst.APKName
		}
		note := s.getInstanceNote(inst.Package, inst.APKName, inst.Slot)
		noteKey := instanceNoteKey(inst.Package, inst.APKName, inst.Slot)
		noteLabel := fmt.Sprintf(s.t("%s · 槽 %s"), title, slotOrDefault(inst.Slot))
		if note != "" {
			title = note + " · " + title
		}
		trailingText := inst.AdbSerial
		if trailingText == "" {
			trailingText = fmt.Sprintf("PID %d", inst.PID)
		}
		subtitle := fmt.Sprintf("PID %d · %s", inst.PID, slotOrDefault(inst.Slot))
		pidForUptime := inst.PID
		subTrailingNode := core.Text{
			ContentFunc: func() string {
				for _, cur := range s.instances.Get() {
					if cur.PID == pidForUptime {
						return cur.Uptime
					}
				}
				return ""
			},
			MaxLines:  1,
			Style:     ui.TypeCaption.Merge(core.Style{FlexShrink: core.Shrink(0)}),
			StyleFunc: ui.Colored(colors.Muted),
		}
		_ = s.apps.Get()
		appEntry := apksim.AppEntry{Label: title}
		if found := s.findAppEntry(inst.Package, inst.APK, inst.APKName); found != nil {
			appEntry = *found
		}
		appIconNode := renderAppIcon(cx, appEntry, colors, 24)
		row := ui.ListRow{
			Leading:      appIconNode,
			LeadingWidth: 26,
			SubtitleIcon: statusIcon,
			IconTint:     statusColor(colors, inst.FirstFrame),
			Title:        title,
			Trailing: core.Text{
				Content:   trailingText,
				MaxLines:  1,
				Style:     ui.TypeCaption.Merge(core.Style{FlexShrink: core.Shrink(0)}),
				StyleFunc: ui.Colored(colors.Muted),
			},
			Subtitle:         subtitle,
			SubtitleTrailing: subTrailingNode,
			Selected:         func() bool { return isSelected },
			Label:            fmt.Sprintf(s.t("实例 PID %d %s %s"), inst.PID, inst.APKName, inst.Status),
			OnPress:          func() { s.selectInstancePID(inst.PID) },
		}
		rows = append(rows, ui.ContextMenu{
			Trigger:      row,
			OnOpenChange: s.trackMenuOpen,
			Children: []core.Node{
				ui.MenuItem{Text: s.t("查看概览"), Icon: lucide.Info, OnSelect: func() {
					s.selectInstancePID(inst.PID)
					s.setInstanceTab("overview")
				}},
				ui.MenuItem{Text: s.t("查看日志"), Icon: lucide.Terminal, OnSelect: func() {
					s.selectInstancePID(inst.PID)
					s.setInstanceTab("logs")
				}},
				ui.MenuItem{Text: s.t("查看控制"), Icon: lucide.SlidersHorizontal, OnSelect: func() {
					s.selectInstancePID(inst.PID)
					s.setInstanceTab("control")
				}},
				ui.MenuItem{Text: s.t("编辑备注"), Icon: lucide.Pencil, OnSelect: func() {
					s.openNoteEditor(noteKey, noteLabel)
				}},
				ui.MenuSeparator{},
				ui.MenuItem{Text: s.t("截屏保存到 /tmp"), Icon: lucide.Camera, OnSelect: func() {
					s.selectInstancePID(inst.PID)
					s.instanceTab.Set("control")
					s.takeShot()
				}},
				ui.MenuItem{Text: s.t("控制口 ping"), Icon: lucide.Activity, OnSelect: func() {
					s.selectInstancePID(inst.PID)
					s.instanceTab.Set("control")
					s.sendControlCommand("ping")
				}},
				ui.MenuItem{Text: s.t("检查数据库"), Icon: lucide.Database, OnSelect: func() {
					s.openDatabaseForInstance(inst)
				}},
				ui.MenuItem{Text: s.t("新开分身 / 调整参数"), Icon: lucide.Plus, OnSelect: func() {
					s.resetLaunchForm()
					if inst.APK != "" {
						s.apkPath.Set(inst.APK)
					}
					if inst.Device != "" {
						s.device.Set(inst.Device)
					}
					if inst.Slot != "" {
						s.dataSlots.Set(apksim.SlotPrefix(inst.Slot))
					}
					s.openLaunchSheet("general")
				}},
				ui.MenuSeparator{},
				ui.MenuItem{Text: s.t("复制 PID"), Icon: lucide.Copy, OnSelect: func() {
					pidStr := strconv.Itoa(inst.PID)
					cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(pidStr)}}}})
					s.showNotice(ui.ToastSuccess, s.t("已复制 PID"), pidStr)
				}},
				ui.MenuItem{
					Text: s.t("复制 adb serial"),
					Icon: lucide.Copy,
					Disabled: func() bool {
						return inst.AdbSerial == ""
					},
					OnSelect: func() {
						cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(inst.AdbSerial)}}}})
						s.showNotice(ui.ToastSuccess, s.t("已复制 adb serial"), inst.AdbSerial)
					},
				},
				ui.MenuItem{Text: s.t("复制诊断信息"), Icon: lucide.Copy, OnSelect: func() {
					info := fmt.Sprintf("PID=%d APK=%s PKG=%s Slot=%s Device=%s Serial=%s Control=%d Uptime=%s", inst.PID, inst.APKName, inst.Package, inst.Slot, inst.Device, inst.AdbSerial, inst.ControlPort, inst.Uptime)
					cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(info)}}}})
					s.showNotice(ui.ToastSuccess, s.t("已复制诊断信息"), fmt.Sprintf("PID %d", inst.PID))
				}},
				ui.MenuSeparator{},
				ui.MenuItem{
					Text:    s.t("停止实例"),
					Icon:    lucide.Square,
					Variant: ui.MenuItemDanger,
					OnSelect: func() {
						s.requestStop(inst)
					},
				},
			},
		})
		}
	}

	if filterMode == "all" || filterMode == "history" {
		if len(filteredHist) > 0 {
			histHeaderChildren := []core.Node{
				core.Text{Content: fmt.Sprintf(s.t("历史运行 (%d)"), len(filteredHist)), Style: ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: ui.Colored(colors.Muted)},
				core.View{Style: core.Style{FlexGrow: 1}},
				ui.Button{
					Text:    s.t("清空"),
					Size:    ui.SizeSmall,
					Variant: ui.ButtonGhost,
					OnPress: s.clearHistory,
				},
			}
			if filterMode == "all" && len(filtered) > 0 {
				rows = append(rows, core.View{Style: core.Style{Padding: core.Symmetric(4, 0)}, Children: []core.Node{hDivider(colors)}})
			}
			rows = append(rows, core.View{
				Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(2, workspaceui.SpaceXS)},
				Children: histHeaderChildren,
			})
			for _, item := range filteredHist {
				h := item
				hKey := h.key()
				isHistSel := selectedHistKey == hKey
				hTitle := strings.TrimSuffix(h.APKName, ".apk")
				if hTitle == "" {
					hTitle = h.APKName
				}
				hNote := s.getInstanceNote(h.Package, h.APKName, h.Slot)
				hNoteKey := instanceNoteKey(h.Package, h.APKName, h.Slot)
				hNoteLabel := fmt.Sprintf(s.t("%s · 槽 %s"), hTitle, slotOrDefault(h.Slot))
				if hNote != "" {
					hTitle = hNote + " · " + hTitle
				}
				hSub := fmt.Sprintf("PID %d · %s", h.PID, slotOrDefault(h.Slot))
				hTrailing := h.StoppedAt
				if hTrailing == "" {
					hTrailing = s.t("已停止")
				}
				_ = s.apps.Get()
				hAppEntry := apksim.AppEntry{Label: hTitle}
				if found := s.findAppEntry(h.Package, h.APK, h.APKName); found != nil {
					hAppEntry = *found
				}
				hIconNode := renderAppIcon(cx, hAppEntry, colors, 24)
				hRow := ui.ListRow{
					Leading:      hIconNode,
					LeadingWidth: 26,
					SubtitleIcon: lucide.Clock,
					IconTint:     colors.Muted,
					Title:        hTitle,
					Trailing: core.Text{
						Content:   s.t("已停止"),
						MaxLines:  1,
						Style:     ui.TypeCaption.Merge(core.Style{FlexShrink: core.Shrink(0)}),
						StyleFunc: ui.Colored(colors.Muted),
					},
					Subtitle: hSub,
					SubtitleTrailing: core.Text{
						Content:   hTrailing,
						MaxLines:  1,
						Style:     ui.TypeCaption.Merge(core.Style{FlexShrink: core.Shrink(0)}),
						StyleFunc: ui.Colored(colors.Muted),
					},
					Selected: func() bool { return isHistSel },
					Label:    fmt.Sprintf(s.t("历史实例 PID %d %s 已停止"), h.PID, h.APKName),
					OnPress:  func() { s.selectHistoryItem(h) },
				}
				rows = append(rows, ui.ContextMenu{
					Trigger:      hRow,
					OnOpenChange: s.trackMenuOpen,
					Children: []core.Node{
						ui.MenuItem{Text: s.t("按此参数重新启动"), Icon: lucide.Play, OnSelect: func() { s.relaunchHistoryItem(h) }},
						ui.Submenu{
							Text:     s.t("选择数据槽启动"),
							Key:      "slot-launch-" + hKey,
							Icon:     lucide.Database,
							Children: historySlotMenuItems(s, h),
						},
						ui.MenuItem{Text: s.t("调整参数并启动…"), Icon: lucide.SlidersHorizontal, OnSelect: func() { s.editHistoryLaunchParams(h) }},
						ui.MenuItem{Text: s.t("编辑备注"), Icon: lucide.Pencil, OnSelect: func() { s.openNoteEditor(hNoteKey, hNoteLabel) }},
						ui.MenuItem{Text: s.t("检查数据库"), Icon: lucide.Database, OnSelect: func() { s.openDatabaseForTarget(h.Package, h.Slot, h.APK, h.APKName) }},
						ui.MenuSeparator{},
						ui.MenuItem{Text: s.t("复制诊断信息"), Icon: lucide.Copy, OnSelect: func() {
							info := fmt.Sprintf("PID=%d APK=%s PKG=%s Slot=%s Device=%s Serial=%s Control=%d Uptime=%s StoppedAt=%s", h.PID, h.APKName, h.Package, h.Slot, h.Device, h.AdbSerial, h.ControlPort, h.Uptime, h.StoppedAt)
							cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(info)}}}})
							s.showNotice(ui.ToastSuccess, s.t("已复制历史诊断信息"), fmt.Sprintf("PID %d", h.PID))
						}},
						ui.MenuSeparator{},
						ui.MenuItem{Text: s.t("从历史移除"), Icon: lucide.Trash, Variant: ui.MenuItemDanger, OnSelect: func() { s.removeHistoryItem(hKey) }},
					},
				})
			}
		} else if filterMode == "history" {
			rows = append(rows, core.View{
				Style:    core.Style{Padding: core.All(workspaceui.SpaceM)},
				Children: []core.Node{core.Text{Content: s.t("暂无已停止的历史实例记录"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}},
			})
		}
	}
	if filterMode == "running" && len(filtered) == 0 {
		rows = append(rows, core.View{
			Style:    core.Style{Padding: core.All(workspaceui.SpaceM)},
			Children: []core.Node{core.Text{Content: s.t("暂无匹配的运行中实例"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}},
		})
	}

	masterCol := core.View{
		Style: core.Style{
			FlexGrow:  1,
			MinWidth:  core.Pt(0),
			MinHeight: core.Pt(0),
		},
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Raised()}
		},
		Children: []core.Node{
			leftHeader,
			hDivider(colors),
			core.Scroll{
				Style: ui.FillRest,
				Children: []core.Node{
					core.View{
						Style:    core.Style{Padding: core.All(workspaceui.SpaceS), Gap: 4},
						Children: rows,
					},
				},
			},
		},
	}

	return masterCol
}

func renderInstanceDetail(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	inst := s.selectedInstanceUntracked()
	if inst == nil {
		if h := s.selectedHistoryUntracked(); h != nil {
			return renderHistoryInstanceDetail(cx, s, colors, *h)
		}
		return core.View{
			Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0), Padding: core.All(workspaceui.SpaceXL)},
			Children: []core.Node{
				workspaceui.EmptyState{
					Icon:  lucide.Info,
					Title: s.t("未选中实例"),
					Hint:  s.t("从左侧列表选择一个运行中实例以查看日志、执行 ADB 控制或操作控制口。"),
				},
			},
		}
	}
	it := *inst

	badgeVar := ui.BadgeWarn
	if it.FirstFrame {
		badgeVar = ui.BadgeSuccess
	}
	subtitle := func() string {
		slot := slotOrDefault(it.Slot)
		if s.instanceTab.Get() == "db" {
			target := s.dbTarget.Get()
			slot = s.t("待确认")
			if target.PID == it.PID && target.Path != "" {
				slot = target.Slot
			}
		}
		line := fmt.Sprintf("PID %d · %s", it.PID, it.Device) + s.t(" · 槽 ") + slot
		if it.AdbSerial != "" {
			line += " · " + it.AdbSerial
		}
		if it.ControlPort > 0 {
			line += fmt.Sprintf(" · ctrl:%d", it.ControlPort)
		}
		return line
	}

	header := core.View{
		Style: core.Style{
			Padding: core.Symmetric(workspaceui.SpaceM, workspaceui.SpaceL),
			Gap:     workspaceui.SpaceS,
		},
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Surface()}
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS},
				Children: []core.Node{
					core.View{
						NoFocus: true,
						OnPress: func(ev core.PressEvent) {
							if ev.Clicks == 2 {
								s.openNoteEditor(instanceNoteKey(it.Package, it.APKName, it.Slot), fmt.Sprintf(s.t("%s · 槽 %s"), it.APKName, slotOrDefault(it.Slot)))
							}
						},
						Children: []core.Node{
							core.Text{
								Content: func() string {
									if n := s.getInstanceNote(it.Package, it.APKName, it.Slot); n != "" {
										return n + " · " + it.APKName
									}
									return it.APKName
								}(),
								MaxLines: 1,
								Style:    ui.TypeHeading,
							},
						},
					},
					ui.Badge{Text: it.Status, Variant: badgeVar},
					core.View{Style: core.Style{FlexGrow: 1}},
					ui.Button{
						Text:    s.t("流媒体服务"),
						Icon:    lucide.Server,
						Size:    ui.SizeSmall,
						Variant: ui.ButtonSecondary,
						OnPress: func() {
							s.section.Set(navMirror)
						},
					},
					ui.Button{
						Text:    s.t("截屏 /tmp"),
						Icon:    lucide.Camera,
						Size:    ui.SizeSmall,
						Variant: ui.ButtonSecondary,
						OnPress: func() {
							s.instanceTab.Set("control")
							s.takeShot()
						},
					},
					ui.Button{
						Text:    s.t("停止"),
						Icon:    lucide.Square,
						Size:    ui.SizeSmall,
						Variant: ui.ButtonDanger,
						OnPress: func() { s.requestStop(it) },
					},
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceM},
				Children: []core.Node{
					core.View{
						Style: core.Style{MinWidth: core.Pt(196), FlexShrink: core.Shrink(0)},
						Children: []core.Node{
							ui.Tabs[string]{
								Variant:  ui.TabsSegmented,
								Equal:    true,
								Size:     ui.SizeSmall,
								Label:    s.t("实例调试视图"),
								Value:    s.instanceTab.Get,
								OnChange: s.setInstanceTab,
								Options: []ui.Option[string]{
									{Value: "live", Label: s.t("实时画面")},
									{Value: "overview", Label: s.tr("instances.tab.overview")},
									{Value: "logs", Label: s.tr("instances.tab.logs")},
									{Value: "db", Label: s.tr("instances.tab.db")},
									{Value: "control", Label: s.tr("instances.tab.control")},
								},
							},
						},
					},
					core.Text{
						ContentFunc: subtitle,
						MaxLines:   1,
						Selectable: core.SelectableOn,
						Style:      ui.TypeCaption.Merge(core.Style{FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}),
						StyleFunc:  ui.Colored(colors.Muted),
					},
				},
			},
		},
	}

	tabBody := core.Dynamic(func(cx *core.Scope) core.Node {
		switch s.instanceTab.Get() {
		case "live":
			return renderLiveInstance(cx,s,colors,it)
		case "db":
			return renderInstanceDatabase(cx, s, colors, it.PID)
		case "control", "port":
			return core.Scroll{
				Style: ui.FillRest,
				Children: []core.Node{
					core.View{
						Style: core.Style{Padding: core.All(workspaceui.SpaceL), Gap: workspaceui.SpaceM},
						Children: []core.Node{
							renderControlPanel(cx, s, colors),
							renderAdbControlTab(cx, s, colors),
						},
					},
				},
			}
		case "overview":
			return core.Dynamic(func(cx *core.Scope) core.Node {
				cur := s.selectedInstance()
				if cur == nil {
					return renderInstanceOverview(cx, s, it)
				}
				return renderInstanceOverview(cx, s, *cur)
			})
		default:
			return renderStructuredLogs(cx, s, colors)
		}
	})

	return core.View{
		Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
		Children: []core.Node{
			header,
			hDivider(colors),
			core.Dynamic(func(cx *core.Scope) core.Node {
				cur := s.selectedInstance()
				if cur == nil || cur.PID != it.PID {
					return nil
				}
				a := s.instanceLaunchAttempt(*cur)
				if a == nil {
					return nil
				}
				return core.View{
					Style: core.Style{Gap: 0},
					Children: []core.Node{
						core.View{
							Style:    core.Style{Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceL)},
							StyleFunc: func() core.Style { return core.Style{Background: colors.Surface()} },
							Children: []core.Node{renderLaunchAttemptStrip(cx, s, *a)},
						},
						hDivider(colors),
					},
				}
			}),
			tabBody,
		},
	}
}

func renderInstanceOverview(cx *core.Scope, s *appState, it apksim.Instance) core.Node {
	colors := ui.ColorsOf(cx)
	val := func(v string) string {
		if v == "" {
			return "—"
		}
		return v
	}
	portVal := func(p int) string {
		if p <= 0 {
			return s.t("未开启")
		}
		return strconv.Itoa(p)
	}

	statCard := func(label, value, sub string, accent func() core.Color) core.Node {
		return core.View{
			Style: core.Style{
				FlexGrow:     1,
				MinWidth:     core.Pt(148),
				Padding:      core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceM),
				Gap:          2,
				CornerRadius: ui.RadiusCard,
				BorderWidth:  1,
			},
			StyleFunc: func() core.Style {
				return core.Style{Background: colors.Raised(), BorderColor: colors.Border()}
			},
			Children: []core.Node{
				core.Text{Content: label, MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
				core.Text{Content: value, MaxLines: 1, Selectable: core.SelectableOn, Style: ui.TypeHeading, StyleFunc: ui.Colored(accent)},
				core.Text{Content: sub, MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			},
		}
	}

	kvRow := func(label, value string, trailing core.Node) core.Node {
		rowChildren := []core.Node{
			core.Text{Content: label, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Width: core.Pt(88), FlexShrink: core.Shrink(0)}), StyleFunc: ui.Colored(colors.Muted)},
			core.Text{Content: value, MaxLines: 1, Selectable: core.SelectableOn, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})},
		}
		if trailing != nil {
			rowChildren = append(rowChildren, trailing)
		}
		return core.View{
			Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS, Padding: core.Symmetric(7, workspaceui.SpaceM)},
			Children: rowChildren,
		}
	}

	kvCard := func(title string, rows ...core.Node) core.Node {
		body := make([]core.Node, 0, len(rows)*2)
		for i, r := range rows {
			if i > 0 {
				body = append(body, hDivider(colors))
			}
			body = append(body, r)
		}
		return core.View{
			Style: core.Style{
				FlexGrow:     1,
				MinWidth:     core.Pt(260),
				CornerRadius: ui.RadiusCard,
				BorderWidth:  1,
			},
			StyleFunc: func() core.Style {
				return core.Style{Background: colors.Raised(), BorderColor: colors.Border()}
			},
			Children: []core.Node{
				core.View{
					Style:    core.Style{Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceM)},
					Children: []core.Node{core.Text{Content: title, Style: ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: ui.Colored(colors.Muted)}},
				},
				hDivider(colors),
				core.View{Style: core.Style{Gap: 0}, Children: body},
			},
		}
	}

	statusTint := colors.Warn
	frameSub := s.t("等待首帧")
	if it.FirstFrame {
		statusTint = colors.Up
		frameSub = s.t("首帧已就绪")
	}

	portsSummary := s.t("未开启")
	if it.AdbPort > 0 || it.ControlPort > 0 {
		portsSummary = fmt.Sprintf("adb:%d / ctrl:%d", it.AdbPort, it.ControlPort)
	}

	kpiChildren := []core.Node{
		statCard(s.t("进程 PID"), strconv.Itoa(it.PID), val(it.Status)+" · "+frameSub, statusTint),
		statCard(s.t("运行时长"), val(it.Uptime), "Owner: "+val(it.Owner), colors.Text),
		statCard(s.t("设备规格"), val(it.Device), s.t("槽: ")+val(it.Slot), colors.Text),
		statCard(s.t("调试通道"), val(it.AdbSerial), portsSummary, colors.Accent),
	}
	if s.perfMonitor.Get() {
		if it.HasMetrics {
			kpiChildren = append(kpiChildren, statCard(s.t("资源占用"), fmt.Sprintf("%.1f%%", it.CPUPercent), fmt.Sprintf("%.0f MiB RSS", it.MemoryMiB), colors.Text))
		} else {
			kpiChildren = append(kpiChildren, statCard(s.t("资源占用"), "—", s.t("采集中…"), colors.Muted))
		}
	}
	kpiRow := core.View{
		Style:    core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: workspaceui.SpaceS},
		Children: kpiChildren,
	}

	var serialCopy core.Node
	if it.AdbSerial != "" {
		serialCopy = ui.IconButton{
			Label: s.t("复制 adb serial"),
			Icon:  lucide.Copy,
			OnPress: func() {
				cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(it.AdbSerial)}}}})
				s.showNotice(ui.ToastSuccess, s.t("已复制 adb serial"), it.AdbSerial)
			},
		}
	}

	noteKey := instanceNoteKey(it.Package, it.APKName, it.Slot)
	noteLabel := fmt.Sprintf(s.t("%s · 槽 %s"), it.APKName, slotOrDefault(it.Slot))
	infoCard := kvCard(s.t("运行信息"),
		core.View{
			NoFocus: true,
			OnPress: func(ev core.PressEvent) {
				if ev.Clicks == 2 {
					s.openNoteEditor(noteKey, noteLabel)
				}
			},
			Children: []core.Node{
				kvRow(s.t("备注"), val(s.getInstanceNote(it.Package, it.APKName, it.Slot)), ui.IconButton{
					Label:   s.t("编辑备注"),
					Icon:    lucide.Pencil,
					OnPress: func() { s.openNoteEditor(noteKey, noteLabel) },
				}),
			},
		},
		kvRow(s.t("APK 文件"), val(it.APKName), nil),
		kvRow(s.t("应用包名"), val(it.Package), nil),
		kvRow(s.t("数据槽"), val(it.Slot), nil),
		kvRow("Owner", val(it.Owner), nil),
	)

	portCard := kvCard(s.t("调试端口与连接"),
		kvRow(s.t("adb 端口"), portVal(it.AdbPort), nil),
		kvRow("adb serial", val(it.AdbSerial), serialCopy),
		kvRow(s.t("control 端口"), portVal(it.ControlPort), nil),
		kvRow(s.t("运行状态"), val(it.Status), nil),
	)

	actionCard := core.View{
		Style: core.Style{
			Padding:      core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceM),
			Gap:          workspaceui.SpaceS,
			CornerRadius: ui.RadiusCard,
			BorderWidth:  1,
		},
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Raised(), BorderColor: colors.Border()}
		},
		Children: []core.Node{
			core.Text{Content: s.t("快捷操作"), Style: ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: ui.Colored(colors.Muted)},
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: workspaceui.SpaceS},
				Children: []core.Node{
					ui.Button{Text: s.t("调整参数 / 新开分身"), Icon: lucide.SlidersHorizontal, Size: ui.SizeSmall, Variant: ui.ButtonPrimary, OnPress: func() {
						s.resetLaunchForm()
						if it.APK != "" {
							s.apkPath.Set(it.APK)
						}
						if it.Device != "" {
							s.device.Set(it.Device)
						}
						if it.Slot != "" {
							s.dataSlots.Set(apksim.SlotPrefix(it.Slot))
						}
						s.openLaunchSheet("general")
					}},
					ui.Button{Text: s.t("高级与网络参数"), Icon: lucide.Settings, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() {
						s.resetLaunchForm()
						if it.APK != "" {
							s.apkPath.Set(it.APK)
						}
						if it.Device != "" {
							s.device.Set(it.Device)
						}
						if it.Slot != "" {
							s.dataSlots.Set(apksim.SlotPrefix(it.Slot))
						}
						s.openLaunchSheet("advanced")
					}},
					ui.Button{Text: s.t("检查数据库"), Icon: lucide.Database, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() {
						s.openDatabaseForInstance(it)
					}},
					ui.Button{Text: s.t("控制口 ping"), Icon: lucide.Activity, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() {
						s.instanceTab.Set("control")
						s.sendControlCommand("ping")
					}},
					ui.Button{Text: s.t("复制诊断信息"), Icon: lucide.Copy, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() {
						info := fmt.Sprintf("PID=%d APK=%s PKG=%s Slot=%s Device=%s Serial=%s Control=%d Uptime=%s", it.PID, it.APKName, it.Package, it.Slot, it.Device, it.AdbSerial, it.ControlPort, it.Uptime)
						cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(info)}}}})
						s.showNotice(ui.ToastSuccess, s.t("已复制诊断信息"), fmt.Sprintf("PID %d", it.PID))
					}},
					ui.Button{Text: s.t("停止实例"), Icon: lucide.Square, Size: ui.SizeSmall, Variant: ui.ButtonDanger, OnPress: func() {
						s.requestStop(it)
					}},
				},
			},
		},
	}

	children := []core.Node{
		kpiRow,
		core.View{
			Style:    core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: workspaceui.SpaceM},
			Children: []core.Node{infoCard, portCard},
		},
		actionCard,
	}
	if it.KnownGaps != "" {
		children = append(children, kvCard(s.t("已知能力边界"),
			core.View{
				Style:    core.Style{Padding: core.All(workspaceui.SpaceM)},
				Children: []core.Node{core.Text{Content: it.KnownGaps, Selectable: core.SelectableOn, Style: ui.TypeCaption}},
			},
		))
	}

	return core.Scroll{
		Style: ui.FillRest,
		Children: []core.Node{
			core.View{
				Style:    core.Style{Padding: core.All(workspaceui.SpaceL), Gap: workspaceui.SpaceM},
				Children: children,
			},
		},
	}
}

func renderHistoryInstanceDetail(cx *core.Scope, s *appState, colors ui.Colors, h historyInstance) core.Node {
	val := func(v string) string {
		if v == "" {
			return "—"
		}
		return v
	}
	row := func(label, value string) core.Node {
		return core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS, Padding: core.Symmetric(7, workspaceui.SpaceM)},
			Children: []core.Node{
				core.Text{Content: label, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Width: core.Pt(92), FlexShrink: core.Shrink(0)}), StyleFunc: ui.Colored(colors.Muted)},
				core.Text{Content: value, MaxLines: 1, Selectable: core.SelectableOn, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, MinWidth: core.Pt(0)})},
			},
		}
	}
	hNoteKey := instanceNoteKey(h.Package, h.APKName, h.Slot)
	hNote := s.getInstanceNote(h.Package, h.APKName, h.Slot)
	return core.Scroll{
		Style: ui.FillRest,
		Children: []core.Node{
			core.View{
				Style: core.Style{Padding: core.All(workspaceui.SpaceL), Gap: workspaceui.SpaceM},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS},
						Children: []core.Node{
							core.Text{Content: strings.TrimSuffix(h.APKName, ".apk"), Style: ui.TypeHeading},
							ui.Badge{Text: s.t("已停止"), Variant: ui.BadgeNeutral},
							core.View{Style: core.Style{FlexGrow: 1}},
							ui.Button{Text: s.t("按此参数重新启动"), Icon: lucide.Play, Size: ui.SizeSmall, Variant: ui.ButtonPrimary, OnPress: func() { s.relaunchHistoryItem(h) }},
							ui.Menu{
								Trigger:      ui.Button{Text: s.t("选槽启动"), Icon: lucide.Database, Size: ui.SizeSmall, Variant: ui.ButtonSecondary},
								OnOpenChange: s.trackMenuOpen,
								Children:     historySlotMenuItems(s, h),
							},
							ui.Button{Text: s.t("编辑备注"), Icon: lucide.Pencil, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() {
								s.openNoteEditor(hNoteKey, fmt.Sprintf(s.t("%s · 槽 %s"), h.APKName, slotOrDefault(h.Slot)))
							}},
							ui.Button{Text: s.t("检查数据库"), Icon: lucide.Database, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { s.openDatabaseForTarget(h.Package, h.Slot, h.APK, h.APKName) }},
							ui.Button{Text: s.t("移除记录"), Icon: lucide.Trash, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() { s.removeHistoryItem(h.key()) }},
						},
					},
					ui.FormSection{
						Title: s.t("历史运行快照"),
						Children: []core.Node{
							row("PID", strconv.Itoa(h.PID)),
							row(s.t("备注"), val(hNote)),
							row(s.t("APK 文件"), val(h.APKName)),
							row(s.t("应用包名"), val(h.Package)),
							row(s.t("数据槽"), val(h.Slot)),
							row(s.t("设备规格"), val(h.Device)),
							row("adb serial", val(h.AdbSerial)),
							row(s.t("运行时长"), val(h.Uptime)),
							row(s.t("停止时间"), val(h.StoppedAt)),
						},
					},
				},
			},
		},
	}
}

func slotOrDefault(slot string) string {
	if strings.TrimSpace(slot) == "" {
		return "default"
	}
	return slot
}

func historySlotMenuItems(s *appState, h historyInstance) []core.Node {
	pkg := s.resolveInstancePackage(h.Package, h.APK, h.APKName)
	prefixes := apksim.SlotPrefixesForPackage(s.slots.GetUntracked(), pkg)
	items := []core.Node{
		ui.MenuItem{
			Text:     s.t("默认槽池 (default / instance-N)"),
			Icon:     lucide.Folder,
			OnSelect: func() { s.relaunchHistoryItemWithSlot(h, "") },
		},
	}
	for _, pfx := range prefixes {
		p := pfx
		items = append(items, ui.MenuItem{
			Text:     fmt.Sprintf("%s (%s-N)", p, p),
			Icon:     lucide.Database,
			OnSelect: func() { s.relaunchHistoryItemWithSlot(h, p) },
		})
	}
	items = append(items,
		ui.MenuSeparator{},
		ui.MenuItem{
			Text:     s.t("调整参数并启动…"),
			Icon:     lucide.SlidersHorizontal,
			OnSelect: func() { s.editHistoryLaunchParams(h) },
		},
	)
	return items
}

func statusColor(colors ui.Colors, ok bool) func() core.Color {
	if ok {
		return colors.Up
	}
	return colors.Warn
}

func formatCompatTone(status string) workspaceui.Tone {
	switch status {
	case "likely blocker":
		return workspaceui.Danger
	case "partial":
		return workspaceui.Warning
	default:
		return workspaceui.Success
	}
}

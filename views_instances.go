package main

import (
	"fmt"
	"strconv"

	"github.com/dengwenyu/apksim-gui/internal/apksim"
	"github.com/frostyard/frostui/workspaceui"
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
	filtered := s.filteredInstances()

	if len(s.instances.Get()) == 0 {
		return core.Scroll{
			Style: ui.FillRest,
			Children: []core.Node{
				core.View{
					Style: core.Style{Padding: core.All(workspaceui.SpaceXL)},
					Children: []core.Node{
						workspaceui.EmptyState{
							Icon:  lucide.Layers,
							Title: "当前无运行中实例",
							Hint:  "可直接将 APK / .apks / .xapk / splits 目录拖入窗口启动，或在「应用」页一键启动 / 多开。",
							Actions: []core.Node{
								ui.Button{Text: "导入 APK", Icon: lucide.Play, Variant: ui.ButtonPrimary, OnPress: func() { s.openLaunchSheet("general") }},
								ui.Button{Text: "前往应用", Icon: lucide.LayoutGrid, Variant: ui.ButtonSecondary, OnPress: func() { s.section.Set(navApps) }},
								ui.Button{Text: "刷新", Icon: lucide.RefreshCw, Variant: ui.ButtonSecondary, OnPress: s.refresh},
							},
						},
					},
				},
			},
		}
	}

	leftHeader := core.View{
		Style: core.Style{
			Padding: core.All(workspaceui.SpaceM),
			Gap:     workspaceui.SpaceS,
		},
		Children: []core.Node{
			workspaceui.SearchField{
				Placeholder: "过滤 PID / 包名 / 槽名",
				Keys:        "mod+f",
				Value:       s.search.Get,
				OnChange:    s.search.Set,
			},
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS},
				Children: []core.Node{
					core.Text{Content: fmt.Sprintf("运行中 (%d)", len(filtered)), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
					core.View{Style: core.Style{FlexGrow: 1}},
					ui.Button{
						Text:    "导入 APK",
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
	for _, it := range filtered {
		inst := it
		isSelected := inst.PID == selectedPID
		statusIcon := lucide.LoaderCircle
		if inst.FirstFrame {
			statusIcon = lucide.CircleCheck
		}
		title := inst.APKName
		if inst.Slot != "" {
			title = fmt.Sprintf("%s · %s", inst.APKName, inst.Slot)
		}
		meta := fmt.Sprintf("PID %d", inst.PID)
		if inst.Uptime != "" {
			meta += " · " + inst.Uptime
		}
		if inst.AdbSerial != "" {
			meta += " · " + inst.AdbSerial
		}
		rows = append(rows, ui.ListRow{
			Icon:     statusIcon,
			IconTint: statusColor(colors, inst.FirstFrame),
			Title:    title,
			Subtitle: meta,
			Selected: func() bool { return isSelected },
			Label:    fmt.Sprintf("实例 PID %d %s %s", inst.PID, inst.APKName, inst.Status),
			OnPress:  func() { s.selectInstancePID(inst.PID) },
		})
	}

	masterCol := core.View{
		Style: core.Style{
			Width:      core.Pt(236),
			FlexShrink: core.Shrink(0),
			MinHeight:  core.Pt(0),
		},
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Surface()}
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

	detailCol := renderInstanceDetail(cx, s, colors)

	return core.View{
		Style:    core.Style{Direction: core.Row, FlexGrow: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
		Children: []core.Node{masterCol, vDivider(colors), detailCol},
	}
}

func renderInstanceDetail(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	inst := s.selectedInstance()
	if inst == nil {
		return core.View{
			Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0), Padding: core.All(workspaceui.SpaceXL)},
			Children: []core.Node{
				workspaceui.EmptyState{
					Icon:  lucide.Info,
					Title: "未选中实例",
					Hint:  "从左侧列表选择一个运行中实例以查看日志、执行 ADB 控制或操作控制口。",
				},
			},
		}
	}
	it := *inst

	badgeVar := ui.BadgeWarn
	if it.FirstFrame {
		badgeVar = ui.BadgeSuccess
	}
	subtitle := fmt.Sprintf("PID %d · %s", it.PID, it.Device)
	if it.Slot != "" {
		subtitle += " · 槽 " + it.Slot
	}
	if it.AdbSerial != "" {
		subtitle += " · " + it.AdbSerial
	}
	if it.ControlPort > 0 {
		subtitle += fmt.Sprintf(" · ctrl:%d", it.ControlPort)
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
					core.Text{Content: it.APKName, MaxLines: 1, Style: ui.TypeHeading},
					ui.Badge{Text: it.Status, Variant: badgeVar},
					core.View{Style: core.Style{FlexGrow: 1}},
					ui.Button{
						Text:    "流媒体服务",
						Icon:    lucide.Server,
						Size:    ui.SizeSmall,
						Variant: ui.ButtonSecondary,
						OnPress: func() {
							s.section.Set(navMirror)
						},
					},
					ui.Button{
						Text:    "截屏 /tmp",
						Icon:    lucide.Camera,
						Size:    ui.SizeSmall,
						Variant: ui.ButtonSecondary,
						OnPress: func() {
							s.instanceTab.Set("port")
							s.takeShot()
						},
					},
					ui.Button{
						Text:    "停止",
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
						Style: core.Style{Width: core.Pt(264), FlexShrink: core.Shrink(0)},
						Children: []core.Node{
							ui.Tabs[string]{
								Variant:  ui.TabsSegmented,
								Equal:    true,
								Size:     ui.SizeSmall,
								Label:    "实例调试视图",
								Value:    s.instanceTab.Get,
								OnChange: s.instanceTab.Set,
								Options: []ui.Option[string]{
									{Value: "logs", Label: "日志"},
									{Value: "control", Label: "控制"},
									{Value: "port", Label: "控制口"},
									{Value: "overview", Label: "概览"},
								},
							},
						},
					},
					core.Text{
						Content:    subtitle,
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
		case "control":
			return core.Scroll{
				Style: ui.FillRest,
				Children: []core.Node{
					core.View{
						Style:    core.Style{Padding: core.All(workspaceui.SpaceL)},
						Children: []core.Node{renderAdbControlTab(cx, s, colors)},
					},
				},
			}
		case "port":
			return core.Scroll{
				Style: ui.FillRest,
				Children: []core.Node{
					core.View{
						Style:    core.Style{Padding: core.All(workspaceui.SpaceL)},
						Children: []core.Node{renderControlPanel(cx, s, colors)},
					},
				},
			}
		case "overview":
			return renderInstanceOverview(cx, s, it)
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
				steps := s.pipeline.Get()
				if it.FirstFrame && !hasActiveOrFailedPipeline(steps) {
					return nil
				}
				return core.View{
					Style: core.Style{Gap: 0},
					Children: []core.Node{
						core.View{
							Style:    core.Style{Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceL)},
							StyleFunc: func() core.Style { return core.Style{Background: colors.Surface()} },
							Children: []core.Node{renderPipeline(cx, steps)},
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
	val := func(v string) func() string {
		if v == "" {
			v = "—"
		}
		return func() string { return v }
	}
	portVal := func(p int) func() string {
		if p <= 0 {
			return func() string { return "未开启" }
		}
		return func() string { return strconv.Itoa(p) }
	}

	children := []core.Node{
		workspaceui.InspectorGroup("运行信息",
			workspaceui.InspectorRow("PID", val(strconv.Itoa(it.PID))),
			workspaceui.InspectorRow("状态", val(it.Status)),
			workspaceui.InspectorRow("APK", val(it.APKName)),
			workspaceui.InspectorRow("包名", val(it.Package)),
			workspaceui.InspectorRow("数据槽", val(it.Slot)),
			workspaceui.InspectorRow("设备规格", val(it.Device)),
			workspaceui.InspectorRow("Owner 标签", val(it.Owner)),
			workspaceui.InspectorRow("运行时长", val(it.Uptime)),
		),
		workspaceui.InspectorGroup("调试端口",
			workspaceui.InspectorRow("adb 端口", portVal(it.AdbPort)),
			workspaceui.InspectorRow("adb serial", val(it.AdbSerial)),
			workspaceui.InspectorRow("control 端口", portVal(it.ControlPort)),
		),
		workspaceui.InspectorGroup("配置与快捷操作",
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: workspaceui.SpaceS},
				Children: []core.Node{
					ui.Button{Text: "调整参数 / 新开分身", Icon: lucide.SlidersHorizontal, Size: ui.SizeSmall, Variant: ui.ButtonPrimary, OnPress: func() {
						s.resetLaunchForm()
						if it.APK != "" {
							s.apkPath.Set(it.APK)
						}
						if it.Device != "" {
							s.device.Set(it.Device)
						}
						if it.Slot != "" {
							s.dataSlots.Set(it.Slot)
						}
						s.openLaunchSheet("general")
					}},
					ui.Button{Text: "高级与网络参数", Icon: lucide.Settings, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() {
						s.resetLaunchForm()
						if it.APK != "" {
							s.apkPath.Set(it.APK)
						}
						if it.Device != "" {
							s.device.Set(it.Device)
						}
						if it.Slot != "" {
							s.dataSlots.Set(it.Slot)
						}
						s.openLaunchSheet("advanced")
					}},
					ui.Button{Text: "检查数据库", Icon: lucide.Database, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() {
						s.openDatabaseForPackage(it.Package, it.Slot)
					}},
					ui.Button{Text: "控制口 ping", Icon: lucide.Activity, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() {
						s.instanceTab.Set("port")
						s.sendControlCommand("ping")
					}},
					ui.Button{Text: "复制诊断信息", Icon: lucide.Copy, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() {
						info := fmt.Sprintf("PID=%d APK=%s PKG=%s Slot=%s Device=%s Serial=%s Control=%d Uptime=%s", it.PID, it.APKName, it.Package, it.Slot, it.Device, it.AdbSerial, it.ControlPort, it.Uptime)
						cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(info)}}}})
						s.showNotice(ui.ToastSuccess, "已复制诊断信息", fmt.Sprintf("PID %d", it.PID))
					}},
					ui.Button{Text: "停止实例", Icon: lucide.Square, Size: ui.SizeSmall, Variant: ui.ButtonDanger, OnPress: func() {
						s.requestStop(it)
					}},
				},
			},
		),
	}
	if it.KnownGaps != "" {
		children = append(children, workspaceui.InspectorGroup("已知能力边界",
			core.Text{Content: it.KnownGaps, Selectable: core.SelectableOn, Style: ui.TypeCaption},
		))
	}

	return core.Scroll{
		Style: ui.FillRest,
		Children: []core.Node{
			core.View{
				Style:    core.Style{Padding: core.All(workspaceui.SpaceL), Gap: workspaceui.SpaceL},
				Children: children,
			},
		},
	}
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

package main

import (
	"fmt"
	"strings"

	"github.com/dengwenyu/apksim-gui/internal/apksim"
	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderControlPanel(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	quickCmd := func(label, cmd string) core.Node {
		return ui.Button{
			Text:    label,
			Size:    ui.SizeSmall,
			Variant: ui.ButtonSecondary,
			OnPress: func() { s.sendControlCommand(cmd) },
		}
	}

	return workspaceui.Card{
		Children: []core.Node{
			core.Text{Content: s.t("控制口 TCP 行协议"), Style: ui.TypeHeading},
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: workspaceui.SpaceS},
				Children: []core.Node{
					quickCmd("ping", "ping"),
					quickCmd("nodes", "nodes"),
					quickCmd("ui tree", "ui tree"),
					quickCmd("activity", "activity"),
					quickCmd("gaps", "gaps"),
					ui.Button{Text: s.t("截图 (/tmp)"), Icon: lucide.Camera, Size: ui.SizeSmall, Variant: ui.ButtonTinted, OnPress: s.takeShot},
					ui.Button{Text: "quit", Size: ui.SizeSmall, Variant: ui.ButtonDanger, OnPress: func() {
						if cur := s.selectedInstance(); cur != nil {
							s.requestStop(*cur)
						}
					}},
				},
			},
			workspaceui.Row(
				core.Input{
					Label:       s.t("控制口命令"),
					Placeholder: s.t("例如 tap-text 确定 / type hello / wait 500"),
					Value:       s.controlCmd.Get,
					OnChange:    s.controlCmd.Set,
					OnSubmit:    s.sendControlCommand,
					Style:       core.Style{FlexGrow: 1, FontSize: 13, Height: core.Pt(ui.ButtonHeight), CornerRadius: ui.RadiusControl, BorderWidth: 1, Padding: core.Symmetric(0, workspaceui.SpaceS)},
					StyleFunc: func() core.Style {
						return core.Style{Background: colors.Field(), BorderColor: colors.FieldBorder(), Color: colors.Text()}
					},
				},
				ui.Button{Text: s.t("发送"), Icon: lucide.Send, Size: ui.SizeSmall, Variant: ui.ButtonPrimary, OnPress: func() {
					s.sendControlCommand(s.controlCmd.GetUntracked())
				}},
			),
			core.Dynamic(func(cx *core.Scope) core.Node {
				out := s.controlOutput.Get()
				if out == "" {
					return nil
				}
				return core.Text{Content: out, Selectable: core.SelectableOn, Style: ui.TypeCaption}
			}),
			core.Dynamic(func(cx *core.Scope) core.Node {
				path := s.shotPath.Get()
				if path == "" {
					return nil
				}
				return core.View{
					Style: core.Style{Gap: workspaceui.SpaceXS},
					Children: []core.Node{
						core.Text{Content: s.t("截图预览：") + path, Selectable: core.SelectableOn, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
						ui.Image{Source: core.Src("file://" + path), Label: s.t("apksim 截图预览"), ResizeMode: core.Contain, Style: core.Style{MaxWidth: core.Pt(320), MaxHeight: core.Pt(480), CornerRadius: ui.RadiusControl}},
					},
				}
			}),
		},
	}
}

func renderStructuredLogs(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	filterBar := core.View{
		Style: core.Style{
			Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceL),
			Gap:     workspaceui.SpaceS,
		},
		StyleFunc: func() core.Style {
			return core.Style{Background: colors.Raised()}
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS},
				Children: []core.Node{
					core.View{
						Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(200)},
						Children: []core.Node{
							workspaceui.SearchField{
								Placeholder: s.t("搜索 TAG、PID 或日志内容..."),
								Value:       s.logFilter.Get,
								OnChange: func(v string) {
									s.clearLogSelection()
									s.logFilter.Set(v)
								},
							},
						},
					},
					core.View{
						Style: core.Style{MinWidth: core.Pt(180), FlexShrink: core.Shrink(0)},
						Children: []core.Node{
							ui.Tabs[string]{
								Variant:  ui.TabsSegmented,
								Equal:    true,
								Size:     ui.SizeSmall,
								Label:    s.t("日志来源筛选"),
								Value:    s.logSourceFilter.Get,
								OnChange: func(v string) {
									s.clearLogSelection()
									s.logSourceFilter.Set(v)
								},
								Options: []ui.Option[string]{
									{Value: "all", Label: s.t("全部")},
									{Value: apksim.LogSourceLogcat, Label: "logcat"},
									{Value: apksim.LogSourceProcess, Label: s.t("进程")},
									{Value: apksim.LogSourceControl, Label: s.t("控制口")},
								},
							},
						},
					},
					core.View{
						Style: core.Style{MinWidth: core.Pt(176), FlexShrink: core.Shrink(0)},
						Children: []core.Node{
							ui.Tabs[string]{
								Variant:  ui.TabsSegmented,
								Equal:    true,
								Size:     ui.SizeSmall,
								Label:    s.t("日志级别筛选"),
								Value:    s.logLevelFilter.Get,
								OnChange: func(v string) {
									s.clearLogSelection()
									s.logLevelFilter.Set(v)
								},
								Options: []ui.Option[string]{
									{Value: "all", Label: s.t("全部")},
									{Value: "E", Label: "E"},
									{Value: "W", Label: "W"},
									{Value: "I", Label: "I"},
									{Value: "D", Label: "D"},
									{Value: "V", Label: "V"},
								},
							},
						},
					},
				},
			},
			core.Dynamic(func(cx *core.Scope) core.Node {
				entries := s.logEntries.Get()
				errCount := 0
				warnCount := 0
				for _, e := range entries {
					if e.Level == "E" {
						errCount++
					} else if e.Level == "W" {
						warnCount++
					}
				}
				selCount := s.logSelectedCount()
				errColor := colors.Muted
				if errCount > 0 {
					errColor = colors.Danger
				}
				warnColor := colors.Muted
				if warnCount > 0 {
					warnColor = colors.Warn
				}
				statusChildren := []core.Node{
					core.Text{Content: fmt.Sprintf(s.t("共 %d 条"), len(entries)), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
					core.Text{Content: "·", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
					core.Text{Content: fmt.Sprintf(s.t("错误 %d"), errCount), Style: ui.TypeCaption, StyleFunc: ui.Colored(errColor)},
					core.Text{Content: "·", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
					core.Text{Content: fmt.Sprintf(s.t("警告 %d"), warnCount), Style: ui.TypeCaption, StyleFunc: ui.Colored(warnColor)},
				}
				if selCount > 0 {
					selChildren := []core.Node{
						core.Text{
							Content:   fmt.Sprintf(s.t("已选 %d 条"), selCount),
							Style:     ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}),
							StyleFunc: ui.Colored(colors.Accent),
						},
						core.View{
							Style:     core.Style{Width: core.Pt(1), Height: core.Pt(12)},
							StyleFunc: func() core.Style { return core.Style{Background: colors.Border()} },
						},
					}
					if selCount < s.filteredLogCountUntracked() {
						selChildren = append(selChildren, core.View{
							Role:    core.RoleButton,
							Label:   s.t("全选"),
							OnPress: func(core.PressEvent) { s.selectAllLogs() },
							Style: core.Style{
								Direction:    core.Row,
								AlignItems:   core.AlignCenter,
								Height:       core.Pt(18),
								Padding:      core.Symmetric(0, 6),
								CornerRadius: 4,
							},
							StyleFunc: func() core.Style {
								return core.Style{Hover: &core.Style{Background: colors.Hover()}}
							},
							Children: []core.Node{
								core.Text{Content: s.t("全选"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Text)},
							},
						})
					}
					selChildren = append(selChildren,
						core.View{
							Role:    core.RoleButton,
							Label:   s.t("复制选中"),
							OnPress: func(core.PressEvent) {
								text := formatSelectedLogText(s)
								if text == "" {
									return
								}
								cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(text)}}}})
								s.showNotice(ui.ToastSuccess, s.t("已复制选中日志"), fmt.Sprintf(s.t("共 %d 条"), selCount))
							},
							Style: core.Style{
								Direction:    core.Row,
								AlignItems:   core.AlignCenter,
								Gap:          4,
								Height:       core.Pt(18),
								Padding:      core.Symmetric(0, 6),
								CornerRadius: 4,
							},
							StyleFunc: func() core.Style {
								return core.Style{Hover: &core.Style{Background: colors.Hover()}}
							},
							Children: []core.Node{
								ui.Icon(lucide.Copy, 12, colors.Text),
								core.Text{Content: s.t("复制"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Text)},
							},
						},
						core.View{
							Role:    core.RoleButton,
							Label:   s.t("取消选择"),
							OnPress: func(core.PressEvent) { s.clearLogSelection() },
							Style: core.Style{
								Width:          core.Pt(18),
								Height:         core.Pt(18),
								CornerRadius:   4,
								AlignItems:     core.AlignCenter,
								JustifyContent: core.JustifyCenter,
							},
							StyleFunc: func() core.Style {
								return core.Style{Hover: &core.Style{Background: colors.Hover()}}
							},
							Children: []core.Node{
								ui.Icon(lucide.X, 12, colors.Muted),
							},
						},
					)
					selBar := core.View{
						Style: core.Style{
							Direction:    core.Row,
							AlignItems:   core.AlignCenter,
							Gap:          6,
							Height:       core.Pt(24),
							Padding:      core.Edges{Left: 8, Right: 4},
							CornerRadius: ui.RadiusControl,
							BorderWidth:  1,
							Margin:       core.Edges{Left: 6},
						},
						StyleFunc: func() core.Style {
							return core.Style{Background: colors.Surface(), BorderColor: colors.Border()}
						},
						Children: selChildren,
					}
					statusChildren = append(statusChildren, selBar)
				}
				statusChildren = append(statusChildren,
					core.View{Style: core.Style{FlexGrow: 1}},
					core.View{
						Style: core.Style{MinWidth: core.Pt(104), FlexShrink: core.Shrink(0)},
						Children: []core.Node{
							ui.Tabs[string]{
								Variant:  ui.TabsSegmented,
								Equal:    true,
								Size:     ui.SizeSmall,
								Label:    s.t("日志显示模式"),
								Value:    s.logViewMode.Get,
								OnChange: s.logViewMode.Set,
								Options: []ui.Option[string]{
									{Value: "text", Label: s.t("纯文本")},
									{Value: "cols", Label: s.t("分列")},
								},
							},
						},
					},
					ui.Button{
						TextFunc: func() string {
							if s.logRunning.Get() {
								return s.t("停止")
							}
							return s.t("采集 logcat")
						},
						Icon:    lucide.Terminal,
						Size:    ui.SizeSmall,
						Variant: ui.ButtonPrimary,
						OnPress: s.toggleLogcat,
					},
					ui.IconButton{
						Label:    s.t("全选日志 (双击 Cmd+A)"),
						Icon:     lucide.CheckCheck,
						Disabled: func() bool { return s.filteredLogCountUntracked() == 0 },
						OnPress:  s.selectAllLogs,
					},
					ui.IconButton{
						Label: s.t("复制当前日志"),
						Icon:  lucide.Copy,
						OnPress: func() {
							text := formatSelectedLogText(s)
							copiedLabel := s.t("已复制选中日志")
							if text == "" {
								text = formatFilteredLogText(s)
								copiedLabel = s.t("已复制日志")
							}
							if text == "" {
								s.showNotice(ui.ToastInfo, s.t("无可复制日志"), s.t("当前筛选条件下没有日志。"))
								return
							}
							cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(text)}}}})
							s.showNotice(ui.ToastSuccess, copiedLabel, fmt.Sprintf(s.t("共 %d 字节"), len(text)))
						},
					},
					ui.IconButton{
						Label: s.t("清空日志"),
						Icon:  lucide.Trash,
						OnPress: func() {
							s.clearLogSelection()
							s.logEntries.Set([]apksim.LogEntry{})
						},
					},
				)
				return core.View{
					Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS},
					Children: statusChildren,
				}
			}),
		},
	}

	colHeader := core.Show{
		When: func() bool { return s.logViewMode.Get() == "cols" },
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				Style: core.Style{Gap: 0},
				Children: []core.Node{
					core.View{
						Style: core.Style{
							Direction:  core.Row,
							AlignItems: core.AlignCenter,
							Gap:        workspaceui.SpaceS,
							Padding:    core.Symmetric(6, workspaceui.SpaceL),
						},
						StyleFunc: func() core.Style {
							return core.Style{Background: colors.Surface()}
						},
						Children: []core.Node{
							core.Text{Content: s.t("时间"), MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Width: core.Pt(86)}), StyleFunc: ui.Colored(colors.Muted)},
							core.Text{Content: "PID", MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Width: core.Pt(52)}), StyleFunc: ui.Colored(colors.Muted)},
							core.Text{Content: "Tag", MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Width: core.Pt(160)}), StyleFunc: ui.Colored(colors.Muted)},
							core.Text{Content: s.t("级"), MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{Width: core.Pt(24)}), StyleFunc: ui.Colored(colors.Muted)},
							core.Text{Content: s.t("消息"), MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1}), StyleFunc: ui.Colored(colors.Muted)},
						},
					},
					hDivider(colors),
				},
			}
		},
	}

	filteredLogs := core.NewMemo(cx, func() *[]apksim.LogEntry {
		filter := strings.ToLower(strings.TrimSpace(s.logFilter.Get()))
		srcFilter := s.logSourceFilter.Get()
		lvFilter := s.logLevelFilter.Get()
		raw := s.logEntries.Get()

		matched := make([]apksim.LogEntry, 0, len(raw))
		for _, e := range raw {
			if srcFilter != "all" && e.Source != srcFilter {
				continue
			}
			if lvFilter != "all" && e.Level != lvFilter {
				continue
			}
			if filter != "" && !strings.Contains(strings.ToLower(e.Raw), filter) {
				continue
			}
			matched = append(matched, e)
		}
		return &matched
	})

	rowEntry := func(idx int) (apksim.LogEntry, bool) {
		items := *filteredLogs.Get()
		if idx < 0 || idx >= len(items) {
			return apksim.LogEntry{}, false
		}
		return items[idx], true
	}

	emptyState := core.View{
		Style: core.Style{Padding: core.All(workspaceui.SpaceXL)},
		Children: []core.Node{
			workspaceui.EmptyState{
				Icon:  lucide.ScrollText,
				Title: s.t("暂无匹配日志"),
				Hint:  s.t("点击下方或右上角「采集 logcat」开始实时读取，或调整来源与级别筛选。"),
				Actions: []core.Node{
					ui.Button{
						TextFunc: func() string {
							if s.logRunning.Get() {
								return s.t("停止采集")
							}
							return s.t("开始采集 logcat")
						},
						Icon:    lucide.Terminal,
						Variant: ui.ButtonPrimary,
						OnPress: s.toggleLogcat,
					},
				},
			},
		},
	}

	listArea := core.List{
		Style:         ui.FillRest,
		EstimatedSize: 22,
		MaxCells:      64,
		Alignment:     core.ListAlignStart,
		MaintainVisibleContentPosition: &core.VisibleContentPosition{
			AutoscrollToBottomThreshold: 40,
		},
		Count:         func() int { return len(*filteredLogs.Get()) },
		RowType:       func(int) any { return s.logViewMode.Get() },
		Empty:         emptyState,
		Row: func(cx *core.Scope, row core.ListRow) core.Node {
			if row.Type() == "cols" {
				return renderVirtualizedLogColumnRow(cx, s, row, rowEntry, colors)
			}
			return renderVirtualizedLogTextRow(cx, s, row, rowEntry, colors)
		},
	}

	return core.View{
		Style:    ui.FillRest,
		Children: []core.Node{filterBar, hDivider(colors), colHeader, listArea},
	}
}

func formatSelectedLogText(s *appState) string {
	if len(s.logSelected) == 0 {
		return ""
	}
	filter := strings.ToLower(strings.TrimSpace(s.logFilter.GetUntracked()))
	srcFilter := s.logSourceFilter.GetUntracked()
	lvFilter := s.logLevelFilter.GetUntracked()
	raw := s.logEntries.GetUntracked()

	var lines []string
	idx := 0
	for _, e := range raw {
		if srcFilter != "all" && e.Source != srcFilter {
			continue
		}
		if lvFilter != "all" && e.Level != lvFilter {
			continue
		}
		if filter != "" && !strings.Contains(strings.ToLower(e.Raw), filter) {
			continue
		}
		if s.logSelected[idx] {
			lines = append(lines, fmt.Sprintf("%s %s %s/%s: %s", e.Time, logPIDLabel(e), e.Level, e.Tag, e.Message))
		}
		idx++
	}
	return strings.Join(lines, "\n")
}

func formatFilteredLogText(s *appState) string {
	filter := strings.ToLower(strings.TrimSpace(s.logFilter.GetUntracked()))
	srcFilter := s.logSourceFilter.GetUntracked()
	lvFilter := s.logLevelFilter.GetUntracked()
	raw := s.logEntries.GetUntracked()

	var lines []string
	for _, e := range raw {
		if srcFilter != "all" && e.Source != srcFilter {
			continue
		}
		if lvFilter != "all" && e.Level != lvFilter {
			continue
		}
		if filter != "" && !strings.Contains(strings.ToLower(e.Raw), filter) {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s %s %s/%s: %s", e.Time, logPIDLabel(e), e.Level, e.Tag, e.Message))
	}
	return strings.Join(lines, "\n")
}

func logPIDLabel(e apksim.LogEntry) string {
	if e.PID != "" {
		return e.PID
	}
	switch e.Source {
	case apksim.LogSourceControl:
		return "ctrl"
	case apksim.LogSourceProcess:
		return "proc"
	default:
		return "-"
	}
}

func logLevelColor(colors ui.Colors, level string) func() core.Color {
	switch level {
	case "E":
		return colors.Danger
	case "W":
		return colors.Warn
	case "I":
		return colors.Up
	case "D":
		return colors.Accent
	default:
		return colors.Muted
	}
}

func renderVirtualizedLogTextRow(cx *core.Scope, s *appState, row core.ListRow, rowEntry func(int) (apksim.LogEntry, bool), colors ui.Colors) core.Node {
	kit := workspaceui.ColorsOf(cx)
	return core.View{
		NoFocus: true,
		OnPress: func(ev core.PressEvent) {
			s.toggleLogRowSelection(row.Index(), ev.Modifiers)
		},
		Style: core.Style{
			Padding: core.Symmetric(2, workspaceui.SpaceL),
		},
		StyleFunc: func() core.Style {
			idx := row.Index()
			e, ok := rowEntry(idx)
			if !ok {
				return core.Style{}
			}
			if s.isLogRowSelected(idx) {
				return core.Style{Background: kit.Selected()}
			}
			if e.Level == "E" {
				return core.Style{Background: kit.Fill(workspaceui.Danger)}
			}
			if e.Level == "W" {
				return core.Style{Background: kit.Fill(workspaceui.Warning)}
			}
			return core.Style{}
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string {
					e, ok := rowEntry(row.Index())
					if !ok {
						return ""
					}
					return fmt.Sprintf("%s %s %s/%s: %s", e.Time, logPIDLabel(e), e.Level, e.Tag, e.Message)
				},
				Selectable: core.SelectableOn,
				Style:      core.Style{FontSize: 12},
				StyleFunc: func() core.Style {
					e, ok := rowEntry(row.Index())
					if !ok {
						return core.Style{Color: colors.Text()}
					}
					switch e.Level {
					case "E":
						return core.Style{Color: colors.Danger()}
					case "W":
						return core.Style{Color: colors.Warn()}
					case "I":
						return core.Style{Color: colors.Up()}
					case "D":
						return core.Style{Color: colors.Accent()}
					default:
						return core.Style{Color: colors.Text()}
					}
				},
			},
		},
	}
}

func renderVirtualizedLogColumnRow(cx *core.Scope, s *appState, row core.ListRow, rowEntry func(int) (apksim.LogEntry, bool), colors ui.Colors) core.Node {
	kit := workspaceui.ColorsOf(cx)
	mono := core.Style{FontSize: 12}

	lvChip := core.View{
		Style: core.Style{
			Width:          core.Pt(24),
			Height:         core.Pt(18),
			CornerRadius:   3,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
		},
		StyleFunc: func() core.Style {
			e, ok := rowEntry(row.Index())
			if !ok {
				return core.Style{Background: kit.Fill(workspaceui.Neutral)}
			}
			switch e.Level {
			case "E":
				return core.Style{Background: kit.Fill(workspaceui.Danger)}
			case "W":
				return core.Style{Background: kit.Fill(workspaceui.Warning)}
			case "I":
				return core.Style{Background: kit.Fill(workspaceui.Success)}
			case "D":
				return core.Style{Background: kit.Fill(workspaceui.Accent)}
			default:
				return core.Style{Background: kit.Fill(workspaceui.Neutral)}
			}
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string {
					e, ok := rowEntry(row.Index())
					if !ok {
						return ""
					}
					return e.Level
				},
				Style: core.Style{FontSize: 11},
				StyleFunc: func() core.Style {
					e, ok := rowEntry(row.Index())
					if !ok {
						return core.Style{Color: colors.Muted()}
					}
					return core.Style{Color: logLevelColor(colors, e.Level)()}
				},
			},
		},
	}

	return core.View{
		NoFocus: true,
		OnPress: func(ev core.PressEvent) {
			s.toggleLogRowSelection(row.Index(), ev.Modifiers)
		},
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Gap:        workspaceui.SpaceS,
			Padding:    core.Symmetric(3, workspaceui.SpaceL),
		},
		StyleFunc: func() core.Style {
			idx := row.Index()
			e, ok := rowEntry(idx)
			if !ok {
				return core.Style{}
			}
			if s.isLogRowSelected(idx) {
				return core.Style{Background: kit.Selected()}
			}
			if e.Level == "E" {
				return core.Style{Background: kit.Fill(workspaceui.Danger)}
			}
			if e.Level == "W" {
				return core.Style{Background: kit.Fill(workspaceui.Warning)}
			}
			if idx%2 == 1 {
				return core.Style{Background: colors.Surface()}
			}
			return core.Style{}
		},
		Children: []core.Node{
			core.Text{
				ContentFunc: func() string {
					e, ok := rowEntry(row.Index())
					if !ok {
						return ""
					}
					return e.Time
				},
				MaxLines:  1,
				Style:     mono.Merge(core.Style{Width: core.Pt(86)}),
				StyleFunc: ui.Colored(colors.Muted),
			},
			core.Text{
				ContentFunc: func() string {
					e, ok := rowEntry(row.Index())
					if !ok {
						return ""
					}
					return logPIDLabel(e)
				},
				MaxLines:  1,
				Style:     mono.Merge(core.Style{Width: core.Pt(52)}),
				StyleFunc: ui.Colored(colors.Muted),
			},
			core.Text{
				ContentFunc: func() string {
					e, ok := rowEntry(row.Index())
					if !ok {
						return ""
					}
					return e.Tag
				},
				MaxLines: 1,
				Style:    mono.Merge(core.Style{Width: core.Pt(160)}),
				StyleFunc: func() core.Style {
					e, ok := rowEntry(row.Index())
					if ok && e.Level == "E" {
						return core.Style{Color: colors.Danger()}
					}
					return core.Style{Color: colors.Muted()}
				},
			},
			lvChip,
			core.Text{
				ContentFunc: func() string {
					e, ok := rowEntry(row.Index())
					if !ok {
						return ""
					}
					return e.Message
				},
				Selectable: core.SelectableOn,
				Style:      mono.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}),
				StyleFunc: func() core.Style {
					e, ok := rowEntry(row.Index())
					if !ok {
						return core.Style{Color: colors.Text()}
					}
					if e.Level == "E" {
						return core.Style{Color: colors.Danger()}
					}
					if e.Level == "W" {
						return core.Style{Color: colors.Warn()}
					}
					return core.Style{Color: colors.Text()}
				},
			},
		},
	}
}

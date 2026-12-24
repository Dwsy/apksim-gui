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
						ui.Image{Source: core.Src("file://" + path), Label: "apksim 截图预览", ResizeMode: core.Contain, Style: core.Style{MaxWidth: core.Pt(320), MaxHeight: core.Pt(480), CornerRadius: ui.RadiusControl}},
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
								OnChange:    s.logFilter.Set,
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
								OnChange: s.logSourceFilter.Set,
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
								OnChange: s.logLevelFilter.Set,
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
				status := fmt.Sprintf(s.t("共 %d 条 · 错误 %d · 警告 %d"), len(entries), errCount, warnCount)
				return core.View{
					Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS},
					Children: []core.Node{
						core.Text{Content: status, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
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
							Label: s.t("复制当前日志"),
							Icon:  lucide.Copy,
							OnPress: func() {
								text := formatFilteredLogText(s)
								if text == "" {
									s.showNotice(ui.ToastInfo, s.t("无可复制日志"), s.t("当前筛选条件下没有日志。"))
									return
								}
								cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(text)}}}})
								s.showNotice(ui.ToastSuccess, s.t("已复制日志"), fmt.Sprintf(s.t("共 %d 字节"), len(text)))
							},
						},
						ui.IconButton{
							Label:   s.t("清空日志"),
							Icon:    lucide.Trash,
							OnPress: func() { s.logEntries.Set([]apksim.LogEntry{}) },
						},
					},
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

	listArea := core.Scroll{
		Style: ui.FillRest,
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				filter := strings.ToLower(strings.TrimSpace(s.logFilter.Get()))
				srcFilter := s.logSourceFilter.Get()
				lvFilter := s.logLevelFilter.Get()
				mode := s.logViewMode.Get()
				raw := s.logEntries.Get()

				var matched []apksim.LogEntry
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
				if len(matched) == 0 {
					return core.View{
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
				}

				if mode == "cols" {
					rows := make([]core.Node, 0, len(matched))
					for idx, e := range matched {
						rows = append(rows, renderLogColumnRow(cx, idx, e, colors))
					}
					return core.View{Children: rows}
				}
				// 真正的单块连续可选择纯文本，支持原生鼠标拖选多行与 ⌘C 复制
				lines := make([]string, 0, len(matched))
				for _, e := range matched {
					lines = append(lines, fmt.Sprintf("%s %s %s/%s: %s", e.Time, logPIDLabel(e), e.Level, e.Tag, e.Message))
				}
				return core.View{
					Style: core.Style{Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceL)},
					Children: []core.Node{
						core.Text{
							Content:    strings.Join(lines, "\n"),
							Selectable: core.SelectableOn,
							Style:      core.Style{FontSize: 12},
							StyleFunc:  ui.Colored(colors.Text),
						},
					},
				}
			}),
		},
	}

	return core.View{
		Style:    ui.FillRest,
		Children: []core.Node{filterBar, hDivider(colors), colHeader, listArea},
	}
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

func renderLogColumnRow(cx *core.Scope, idx int, e apksim.LogEntry, colors ui.Colors) core.Node {
	kit := workspaceui.ColorsOf(cx)
	mono := core.Style{FontSize: 12}

	lvTone := workspaceui.Neutral
	msgColor := colors.Text
	tagColor := colors.Muted
	switch e.Level {
	case "E":
		lvTone = workspaceui.Danger
		msgColor = colors.Danger
		tagColor = colors.Danger
	case "W":
		lvTone = workspaceui.Warning
		msgColor = colors.Warn
	case "I":
		lvTone = workspaceui.Success
	case "D":
		lvTone = workspaceui.Accent
	}

	lvChip := core.View{
		Style: core.Style{
			Width:          core.Pt(24),
			Height:         core.Pt(18),
			CornerRadius:   3,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
		},
		StyleFunc: func() core.Style {
			return core.Style{Background: kit.Fill(lvTone)}
		},
		Children: []core.Node{
			core.Text{
				Content:   e.Level,
				Style:     core.Style{FontSize: 11},
				StyleFunc: ui.Colored(logLevelColor(colors, e.Level)),
			},
		},
	}

	return core.View{
		Style: core.Style{
			Direction:  core.Row,
			AlignItems: core.AlignCenter,
			Gap:        workspaceui.SpaceS,
			Padding:    core.Symmetric(3, workspaceui.SpaceL),
		},
		StyleFunc: func() core.Style {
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
			core.Text{Content: e.Time, MaxLines: 1, Style: mono.Merge(core.Style{Width: core.Pt(86)}), StyleFunc: ui.Colored(colors.Muted)},
			core.Text{Content: logPIDLabel(e), MaxLines: 1, Style: mono.Merge(core.Style{Width: core.Pt(52)}), StyleFunc: ui.Colored(colors.Muted)},
			core.Text{Content: e.Tag, MaxLines: 1, Style: mono.Merge(core.Style{Width: core.Pt(160)}), StyleFunc: ui.Colored(tagColor)},
			lvChip,
			core.Text{Content: e.Message, Selectable: core.SelectableOn, Style: mono.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}), StyleFunc: ui.Colored(msgColor)},
		},
	}
}

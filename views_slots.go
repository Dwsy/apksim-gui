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

func renderSlotsView(cx *core.Scope, s *appState) core.Node {
	colors := ui.ColorsOf(cx)

	tabs := ui.Tabs[string]{
		Variant:  ui.TabsSegmented,
		Equal:    true,
		Size:     ui.SizeSmall,
		Label:    "数据与数据库检查",
		Value:    s.slotsTab.Get,
		OnChange: s.slotsTab.Set,
		Options: []ui.Option[string]{
			{Value: "db", Label: fmt.Sprintf("数据库检查 (%d)", len(s.databases.Get()))},
			{Value: "slots", Label: fmt.Sprintf("数据槽 (%d)", len(s.slots.Get()))},
		},
	}

	body := core.Dynamic(func(cx *core.Scope) core.Node {
		if s.slotsTab.Get() == "slots" {
			return renderSlotsList(cx, s, colors)
		}
		return renderDatabaseInspector(cx, s, colors)
	})

	return core.Scroll{
		Style: ui.FillRest,
		Children: []core.Node{
			core.View{
				Style: core.Style{Padding: core.All(workspaceui.SpaceL), Gap: workspaceui.SpaceM},
				Children: []core.Node{
					core.View{
						Style:    core.Style{Width: core.Pt(320)},
						Children: []core.Node{tabs},
					},
					body,
				},
			},
		},
	}
}

func renderSlotsList(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	slots := s.slots.Get()
	dbs := s.databases.Get()
	dbCountBySlot := map[string]int{}
	for _, d := range dbs {
		dbCountBySlot[d.Package+"/"+d.Slot]++
	}

	if len(slots) == 0 {
		return workspaceui.EmptyState{
			Icon:  lucide.Database,
			Title: "暂无数据槽",
			Hint:  "启动 APK 后，apksim 会自动为每个实例创建独立的本地数据目录（互不串号）。",
		}
	}

	intro := workspaceui.Banner{
		Tone: workspaceui.Neutral,
		Icon: lucide.Info,
		Text: "每个实例独享一份隔离目录（含 SharedPreferences、DataStore、SQLite 数据库与 /sdcard）。占用中的环境需先停止对应实例后才能删除。",
	}

	rows := make([]core.Node, 0, len(slots))
	for _, sl := range slots {
		slot := sl
		stateText := "空闲"
		badgeVar := ui.BadgeNeutral
		iconTint := colors.Accent
		if slot.InUse {
			stateText = "运行占用"
			badgeVar = ui.BadgeWarn
			iconTint = colors.Warn
		}
		parts := []string{fmt.Sprintf("%d 个文件", len(slot.Files))}
		if cnt := dbCountBySlot[slot.Package+"/"+slot.Name]; cnt > 0 {
			parts = append(parts, fmt.Sprintf("%d 个 SQLite 库", cnt))
		}
		if len(slot.PreferencesPBs) > 0 {
			parts = append(parts, "DataStore: "+strings.Join(slot.PreferencesPBs, ", "))
		}

		rows = append(rows, ui.ListRow{
			Icon:     lucide.Folder,
			IconTint: iconTint,
			Title:    fmt.Sprintf("%s  ·  %s", slot.Package, slot.Name),
			Subtitle: strings.Join(parts, " · "),
			Trailing: core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS, Padding: core.Symmetric(0, workspaceui.SpaceXS)},
				Children: []core.Node{
					ui.Badge{Text: stateText, Variant: badgeVar},
					ui.IconButton{
						Label: "在 Finder 中打开 " + slot.Name,
						Icon:  lucide.ExternalLink,
						OnPress: func() {
							if err := apksim.RevealInFinder(slot.Path); err != nil {
								s.showNotice(ui.ToastError, "无法打开 Finder", err.Error())
							}
						},
					},
					ui.IconButton{
						Label: "复制路径 " + slot.Name,
						Icon:  lucide.Copy,
						OnPress: func() {
							cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(slot.Path)}}}})
							s.showNotice(ui.ToastSuccess, "已复制环境路径", slot.Path)
						},
					},
					ui.IconButton{
						Label:    "删除数据环境 " + slot.Name,
						Icon:     lucide.Trash,
						Disabled: func() bool { return slot.InUse },
						OnPress:  func() { s.requestDeleteSlot(slot) },
					},
				},
			},
		})
	}

	return core.View{
		Style: core.Style{Gap: workspaceui.SpaceM},
		Children: []core.Node{
			intro,
			ui.FormSection{
				Title:    fmt.Sprintf("已发现的数据槽 (%d)", len(slots)),
				Footer:   "根路径：~/Library/Application Support/apksim/cache/data/<包名>/<环境名>/",
				Children: rows,
			},
		},
	}
}

func renderDatabaseInspector(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	dbs := s.databases.Get()
	if len(dbs) == 0 {
		return workspaceui.EmptyState{
			Icon:  lucide.Database,
			Title: "未发现 SQLite 数据库",
			Hint:  "已通过 SQLite 文件头（SQLite format 3）扫描 cache/data/，暂未找到任何数据库（含无后缀 Room DB 与 .workdb）。",
			Actions: []core.Node{
				ui.Button{Text: "重新扫描", Icon: lucide.RefreshCw, Variant: ui.ButtonSecondary, OnPress: s.refresh},
			},
		}
	}

	dbOpts := make([]ui.Option[string], 0, len(dbs))
	for _, d := range dbs {
		dbOpts = append(dbOpts, ui.Option[string]{
			Value: d.Path,
			Label: fmt.Sprintf("%s / %s / %s", d.Package, d.Slot, d.Name),
		})
	}

	pickerSection := ui.FormSection{
		Title:  "只读 SQLite 数据库检查（按文件头识别全部 DB，含无后缀 Room 库）",
		Footer: "使用 sqlite3 -readonly -json 安全查询，不会对运行中的实例加写锁。",
		Children: []core.Node{
			ui.FormRow{
				Icon:  lucide.Database,
				Title: "选择数据库",
				Control: core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS, FlexGrow: 1, MinWidth: core.Pt(0)},
					Children: []core.Node{
						core.View{
							Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(200)},
							Children: []core.Node{
								ui.Select[string]{
									Options:  dbOpts,
									Value:    s.selectedDB.Get,
									OnChange: s.selectDatabase,
								},
							},
						},
						ui.IconButton{
							Label:   "重新扫描数据库",
							Icon:    lucide.RefreshCw,
							OnPress: s.refresh,
						},
						ui.IconButton{
							Label: "在 Finder 中定位数据库",
							Icon:  lucide.ExternalLink,
							OnPress: func() {
								p := s.selectedDB.GetUntracked()
								if p == "" {
									return
								}
								if err := apksim.RevealInFinder(p); err != nil {
									s.showNotice(ui.ToastError, "无法打开 Finder", err.Error())
								}
							},
						},
					},
				},
			},
			core.Dynamic(func(cx *core.Scope) core.Node {
				tables := s.dbTables.Get()
				if len(tables) == 0 {
					return core.View{
						Style:    core.Style{Padding: core.All(workspaceui.SpaceM)},
						Children: []core.Node{core.Text{Content: "当前数据库未发现用户数据表。", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}},
					}
				}
				btns := make([]core.Node, 0, len(tables))
				active := s.selectedTable.Get()
				for _, t := range tables {
					tb := t
					variant := ui.ButtonSecondary
					if active == tb {
						variant = ui.ButtonTinted
					}
					btns = append(btns, ui.Button{
						Text:    tb,
						Size:    ui.SizeSmall,
						Variant: variant,
						OnPress: func() { s.selectDBTable(tb) },
					})
				}
				return core.View{
					Style:    core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: workspaceui.SpaceXS, Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceM)},
					Children: btns,
				}
			}),
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS, Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceM)},
				Children: []core.Node{
					core.Input{
						Label:       "只读 SQL 查询",
						Placeholder: "SELECT * FROM table_name LIMIT 50;",
						Value:       s.dbSQL.Get,
						OnChange:    s.dbSQL.Set,
						OnSubmit:    func(string) { s.runDBSQL() },
						Style: core.Style{
							FlexGrow:     1,
							FontSize:     12,
							Height:       core.Pt(ui.ButtonHeight),
							CornerRadius: ui.RadiusControl,
							BorderWidth:  1,
							Padding:      core.Symmetric(0, workspaceui.SpaceS),
						},
						StyleFunc: func() core.Style {
							return core.Style{Background: colors.Field(), BorderColor: colors.FieldBorder(), Color: colors.Text()}
						},
					},
					ui.Button{Text: "执行查询", Icon: lucide.Play, Size: ui.SizeSmall, Variant: ui.ButtonPrimary, OnPress: s.runDBSQL},
				},
			},
		},
	}

	resultSection := core.Dynamic(func(cx *core.Scope) core.Node {
		if msg := s.dbError.Get(); msg != "" {
			return workspaceui.Banner{Tone: workspaceui.Danger, Icon: lucide.CircleAlert, Text: msg}
		}
		res := s.dbResult.Get()
		if res == nil {
			return nil
		}
		if len(res.Rows) == 0 {
			return ui.FormSection{
				Title: "查询结果 (0 行)",
				Children: []core.Node{
					core.View{
						Style:    core.Style{Padding: core.All(workspaceui.SpaceM)},
						Children: []core.Node{core.Text{Content: "空结果集", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}},
					},
				},
			}
		}
		lines := make([]string, 0, len(res.Rows))
		for idx, row := range res.Rows {
			parts := make([]string, 0, len(res.Columns))
			for _, col := range res.Columns {
				parts = append(parts, fmt.Sprintf("%s=%v", col, row[col]))
			}
			lines = append(lines, fmt.Sprintf("#%d  %s", idx+1, strings.Join(parts, "  ·  ")))
		}
		return ui.FormSection{
			Title: fmt.Sprintf("查询结果 (%d 行 · %d 列)", len(res.Rows), len(res.Columns)),
			Children: []core.Node{
				core.View{
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS, Padding: core.Symmetric(workspaceui.SpaceXS, workspaceui.SpaceM)},
					Children: []core.Node{
						core.Text{Content: "可直接拖选多行复制，或点击右侧复制完整 JSON", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
						core.View{Style: core.Style{FlexGrow: 1}},
						ui.Button{
							Text:    "复制 JSON",
							Icon:    lucide.Copy,
							Size:    ui.SizeSmall,
							Variant: ui.ButtonSecondary,
							OnPress: func() {
								cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(res.RawJSON)}}}})
								s.showNotice(ui.ToastSuccess, "已复制查询结果 JSON", fmt.Sprintf("%d 行", len(res.Rows)))
							},
						},
					},
				},
				hDivider(colors),
				core.View{
					Style: core.Style{Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceM)},
					Children: []core.Node{
						core.Text{
							Content:    strings.Join(lines, "\n"),
							Selectable: core.SelectableOn,
							Style:      core.Style{FontSize: 12},
						},
					},
				},
			},
		}
	})

	return core.View{
		Style:    core.Style{Gap: workspaceui.SpaceM},
		Children: []core.Node{pickerSection, resultSection},
	}
}

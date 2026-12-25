package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dengwenyu/apksim-gui/internal/apksim"
	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderSlotsView(cx *core.Scope, s *appState) core.Node {
	colors := ui.ColorsOf(cx)

	tabs := core.Dynamic(func(cx *core.Scope) core.Node {
		return ui.Tabs[string]{
			Variant:  ui.TabsSegmented,
			Equal:    true,
			Size:     ui.SizeSmall,
			Label:    s.t("数据与数据库检查"),
			Value:    s.slotsTab.Get,
			OnChange: s.slotsTab.Set,
			Options: []ui.Option[string]{
				{Value: "db", Label: fmt.Sprintf("%s (%d)", s.tr("slots.tab.db"), len(s.databases.Get()))},
				{Value: "slots", Label: fmt.Sprintf("%s (%d)", s.tr("slots.tab.slots"), len(s.slots.Get()))},
			},
		}
	})

	body := core.Dynamic(func(cx *core.Scope) core.Node {
		if s.slotsTab.Get() == "slots" {
			return renderSlotsList(cx, s, colors)
		}
		return renderDatabaseInspector(cx, s, colors, instanceDBTarget{})
	})

	return core.View{
		Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
		Children: []core.Node{
			core.View{
				Style:     core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceL), Gap: workspaceui.SpaceM},
				StyleFunc: func() core.Style { return core.Style{Background: colors.Raised()} },
				Children: []core.Node{
					core.View{
						Style:    core.Style{MinWidth: core.Pt(280)},
						Children: []core.Node{tabs},
					},
					core.Dynamic(func(cx *core.Scope) core.Node {
						msg := s.t("按文件头识别全部 SQLite 库（含无后缀 Room 库），只读查询不加写锁")
						if s.slotsTab.Get() == "slots" {
							msg = s.t("每个实例独享隔离目录（SharedPreferences、DataStore、SQLite 与 /sdcard）")
						}
						return core.Text{Content: msg, MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}
					}),
				},
			},
			hDivider(colors),
			body,
		},
	}
}

func renderSlotsList(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	slots := s.slots.Get()
	dbs := s.databases.Get()
	dbCountBySlot := map[string]int{}
	firstDBBySlot := map[string]string{}
	for _, d := range dbs {
		k := d.Package + "/" + d.Slot
		dbCountBySlot[k]++
		if _, ok := firstDBBySlot[k]; !ok {
			firstDBBySlot[k] = d.Path
		}
	}

	if len(slots) == 0 {
		return core.Scroll{
			Style: ui.FillRest,
			Children: []core.Node{
				core.View{
					Style: core.Style{Padding: core.All(workspaceui.SpaceXL)},
					Children: []core.Node{
						workspaceui.EmptyState{
							Icon:  lucide.Database,
							Title: s.t("暂无数据槽"),
							Hint:  s.t("启动 APK 后，apksim 会自动为每个实例创建独立的本地数据目录（互不串号）。"),
						},
					},
				},
			},
		}
	}

	inUseCount := 0
	totalDBs := len(dbs)
	totalPBs := 0
	for _, sl := range slots {
		if sl.InUse {
			inUseCount++
		}
		totalPBs += len(sl.PreferencesPBs)
	}

	type pkgGroup struct {
		Package string
		InUse   int
		DBs     int
		PBs     int
		Slots   []apksim.SlotInfo
	}
	groupMap := map[string]*pkgGroup{}
	for _, sl := range slots {
		g, ok := groupMap[sl.Package]
		if !ok {
			g = &pkgGroup{Package: sl.Package}
			groupMap[sl.Package] = g
		}
		if sl.InUse {
			g.InUse++
		}
		g.DBs += dbCountBySlot[sl.Package+"/"+sl.Name]
		g.PBs += len(sl.PreferencesPBs)
		g.Slots = append(g.Slots, sl)
	}

	groups := make([]*pkgGroup, 0, len(groupMap))
	for _, g := range groupMap {
		sort.Slice(g.Slots, func(i, j int) bool {
			if g.Slots[i].InUse != g.Slots[j].InUse {
				return g.Slots[i].InUse
			}
			if g.Slots[i].Name == "default" || g.Slots[j].Name == "default" {
				return g.Slots[i].Name == "default"
			}
			return g.Slots[i].Name < g.Slots[j].Name
		})
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool {
		if (groups[i].InUse > 0) != (groups[j].InUse > 0) {
			return groups[i].InUse > 0
		}
		return groups[i].Package < groups[j].Package
	})

	q := strings.ToLower(strings.TrimSpace(s.slotSearch.Get()))
	visibleGroups := make([]*pkgGroup, 0, len(groups))
	for _, g := range groups {
		if q != "" {
			matched := strings.Contains(strings.ToLower(g.Package), q)
			if !matched {
				for _, sl := range g.Slots {
					hay := strings.ToLower(sl.Name + " " + strings.Join(sl.PreferencesPBs, " "))
					if strings.Contains(hay, q) {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		visibleGroups = append(visibleGroups, g)
	}

	selectedPkg := s.selectedSlotPkg.Get()
	var activeGroup *pkgGroup
	for _, g := range visibleGroups {
		if g.Package == selectedPkg {
			activeGroup = g
			break
		}
	}
	if activeGroup == nil && len(visibleGroups) > 0 {
		activeGroup = visibleGroups[0]
		selectedPkg = activeGroup.Package
	}

	_ = s.apps.Get()
	pkgRows := make([]core.Node, 0, len(visibleGroups))
	for _, g := range visibleGroups {
		grp := g
		isSel := activeGroup != nil && grp.Package == activeGroup.Package
		pkgApp := apksim.AppEntry{Label: grp.Package}
		if found := s.findAppEntry(grp.Package, "", ""); found != nil {
			pkgApp = *found
		}
		sub := fmt.Sprintf(s.t("%d 个槽"), len(grp.Slots))
		if grp.DBs > 0 {
			sub += fmt.Sprintf(s.t(" · %d 库"), grp.DBs)
		}
		var trailing core.Node
		if grp.InUse > 0 {
			trailing = ui.Badge{Text: fmt.Sprintf(s.t("%d 运行中"), grp.InUse), Variant: ui.BadgeWarn}
		}
		pkgRows = append(pkgRows, ui.ListRow{
			Leading:      renderAppIcon(cx, pkgApp, colors, 24),
			LeadingWidth: 26,
			Title:        grp.Package,
			Subtitle:     sub,
			Trailing:     trailing,
			Selected:     func() bool { return isSel },
			Label:        grp.Package,
			OnPress:      func() { s.selectedSlotPkg.Set(grp.Package) },
		})
	}
	if len(pkgRows) == 0 {
		pkgRows = append(pkgRows, core.View{
			Style:    core.Style{Padding: core.All(workspaceui.SpaceM)},
			Children: []core.Node{core.Text{Content: s.t("没有匹配的应用包"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}},
		})
	}

	masterCol := core.View{
		Style:     core.Style{Width: core.Pt(276), FlexShrink: core.Shrink(0), MinHeight: core.Pt(0)},
		StyleFunc: func() core.Style { return core.Style{Background: colors.Raised()} },
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS, Padding: core.All(workspaceui.SpaceS)},
				Children: []core.Node{
					core.View{
						Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)},
						Children: []core.Node{
							workspaceui.SearchField{
								Placeholder: s.t("搜索包名、槽名或 DataStore..."),
								Value:       s.slotSearch.Get,
								OnChange:    s.slotSearch.Set,
							},
						},
					},
					ui.IconButton{
						Label:   s.t("刷新数据槽"),
						Icon:    lucide.RefreshCw,
						OnPress: s.refresh,
					},
				},
			},
			hDivider(colors),
			core.Scroll{
				Style: ui.FillRest,
				Children: []core.Node{
					core.View{
						Style:    core.Style{Padding: core.All(workspaceui.SpaceS), Gap: 2},
						Children: pkgRows,
					},
				},
			},
			hDivider(colors),
			core.View{
				Style: core.Style{Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceM)},
				Children: []core.Node{
					core.Text{
						Content:   fmt.Sprintf(s.t("共 %d 槽 · %d 运行中 · %d 库 · %d PB"), len(slots), inUseCount, totalDBs, totalPBs),
						MaxLines:  1,
						Style:     ui.TypeCaption,
						StyleFunc: ui.Colored(colors.Muted),
					},
				},
			},
		},
	}

	var detailContent core.Node
	if activeGroup == nil {
		detailContent = core.View{
			Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0), Padding: core.All(workspaceui.SpaceXL)},
			Children: []core.Node{
				workspaceui.EmptyState{
					Icon:  lucide.Search,
					Title: s.t("没有匹配的数据槽"),
					Hint:  s.t("尝试清空搜索词或切换状态筛选。"),
				},
			},
		}
	} else {
		filterMode := s.slotFilter.Get()
		pkgApp := apksim.AppEntry{Label: activeGroup.Package}
		if found := s.findAppEntry(activeGroup.Package, "", ""); found != nil {
			pkgApp = *found
		}
		headerBadges := []core.Node{
			ui.Badge{Text: fmt.Sprintf(s.t("%d 个槽"), len(activeGroup.Slots)), Variant: ui.BadgeNeutral},
		}
		if activeGroup.InUse > 0 {
			headerBadges = append(headerBadges, ui.Badge{Text: fmt.Sprintf(s.t("%d 运行中"), activeGroup.InUse), Variant: ui.BadgeWarn})
		}
		if activeGroup.DBs > 0 {
			headerBadges = append(headerBadges, ui.Badge{Text: fmt.Sprintf(s.t("%d SQLite 库"), activeGroup.DBs), Variant: ui.BadgeAccent})
		}
		if activeGroup.PBs > 0 {
			headerBadges = append(headerBadges, ui.Badge{Text: fmt.Sprintf("DataStore %d", activeGroup.PBs), Variant: ui.BadgeNeutral})
		}

		var filteredSlots []apksim.SlotInfo
		for _, sl := range activeGroup.Slots {
			dbCnt := dbCountBySlot[sl.Package+"/"+sl.Name]
			switch filterMode {
			case "inuse":
				if !sl.InUse {
					continue
				}
			case "idle":
				if sl.InUse {
					continue
				}
			case "withdb":
				if dbCnt == 0 {
					continue
				}
			}
			filteredSlots = append(filteredSlots, sl)
		}

		filterTabs := ui.Tabs[string]{
			Variant:  ui.TabsSegmented,
			Size:     ui.SizeSmall,
			Label:    s.t("数据槽状态筛选"),
			Value:    s.slotFilter.Get,
			OnChange: s.slotFilter.Set,
			Options: []ui.Option[string]{
				{Value: "all", Label: fmt.Sprintf("%s (%d)", s.t("全部"), len(activeGroup.Slots))},
				{Value: "inuse", Label: fmt.Sprintf("%s (%d)", s.t("运行占用"), activeGroup.InUse)},
				{Value: "idle", Label: fmt.Sprintf("%s (%d)", s.t("空闲"), len(activeGroup.Slots)-activeGroup.InUse)},
				{Value: "withdb", Label: s.t("含数据库")},
			},
		}

		var slotSection core.Node
		if len(filteredSlots) == 0 {
			slotSection = workspaceui.EmptyState{
				Icon:  lucide.Folder,
				Title: s.t("没有匹配的数据槽"),
				Hint:  s.t("尝试切换上方的状态筛选。"),
			}
		} else {
			cardChildren := make([]core.Node, 0, len(filteredSlots)*2)
			for idx, sl := range filteredSlots {
				slot := sl
				slotKey := slot.Package + "/" + slot.Name
				dbCnt := dbCountBySlot[slotKey]
				firstDB := firstDBBySlot[slotKey]
				stateText := s.t("空闲")
				badgeVar := ui.BadgeNeutral
				iconTint := colors.Accent
				if slot.InUse {
					stateText = s.t("运行占用")
					badgeVar = ui.BadgeWarn
					iconTint = colors.Warn
				}
				parts := []string{fmt.Sprintf(s.t("%d 个文件"), len(slot.Files))}
				if dbCnt > 0 {
					parts = append(parts, fmt.Sprintf(s.t("%d 个 SQLite 库"), dbCnt))
				}
				if len(slot.PreferencesPBs) > 0 {
					parts = append(parts, "DataStore: "+strings.Join(slot.PreferencesPBs, ", "))
				}

				actions := []core.Node{
					core.View{
						Style:    core.Style{Height: core.Pt(24), JustifyContent: core.JustifyCenter},
						Children: []core.Node{ui.Badge{Text: stateText, Variant: badgeVar}},
					},
				}
				if dbCnt > 0 && firstDB != "" {
					actions = append(actions, ui.Button{
						Text:    s.t("查看库"),
						Icon:    lucide.Database,
						Size:    ui.SizeSmall,
						Variant: ui.ButtonGhost,
						OnPress: func() {
							s.selectedDB.Set(firstDB)
							s.dbSearch.Set(slot.Name)
							s.slotsTab.Set("db")
						},
					})
				}
				actions = append(actions,
					ui.IconButton{
						Label: s.t("在 Finder 中打开 ") + slot.Name,
						Icon:  lucide.ExternalLink,
						OnPress: func() {
							if err := apksim.RevealInFinder(slot.Path); err != nil {
								s.showNotice(ui.ToastError, s.t("无法打开 Finder"), err.Error())
							}
						},
					},
					ui.IconButton{
						Label: s.t("复制路径 ") + slot.Name,
						Icon:  lucide.Copy,
						OnPress: func() {
							cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(slot.Path)}}}})
							s.showNotice(ui.ToastSuccess, s.t("已复制环境路径"), slot.Path)
						},
					},
					ui.IconButton{
						Label:    s.t("删除数据环境 ") + slot.Name,
						Icon:     lucide.Trash,
						Disabled: func() bool { return slot.InUse },
						OnPress:  func() { s.requestDeleteSlot(slot) },
					},
				)

				if idx > 0 {
					cardChildren = append(cardChildren, hDivider(colors))
				}
				cardChildren = append(cardChildren, core.View{
					Style: core.Style{Padding: core.Symmetric(2, workspaceui.SpaceS)},
					Children: []core.Node{
						ui.ListRow{
							Icon:     lucide.Folder,
							IconTint: iconTint,
							Title:    slot.Name,
							Subtitle: strings.Join(parts, " · "),
							Trailing: core.View{
								Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS, FlexShrink: core.Shrink(0)},
								Children: actions,
							},
						},
					},
				})
			}
			slotSection = core.View{
				Style: core.Style{
					CornerRadius: ui.RadiusCard,
					BorderWidth:  1,
					Overflow:     core.Hidden,
				},
				StyleFunc: func() core.Style {
					return core.Style{Background: colors.Raised(), BorderColor: colors.Border()}
				},
				Children: cardChildren,
			}
		}

		subText := activeGroup.Package
		if pkgApp.Label != "" && pkgApp.Label != activeGroup.Package {
			subText = pkgApp.Label
		}

		detailContent = core.View{
			Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0)},
			Children: []core.Node{
				core.View{
					Style:     core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS, Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceL)},
					StyleFunc: func() core.Style { return core.Style{Background: colors.Raised()} },
					Children: []core.Node{
						renderAppIcon(cx, pkgApp, colors, 28),
						core.View{
							Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 1},
							Children: []core.Node{
								core.Text{Content: activeGroup.Package, MaxLines: 1, Selectable: core.SelectableOn, Style: ui.TypeHeading},
								core.Text{Content: subText, MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
							},
						},
						core.View{
							Style:    core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS, FlexShrink: core.Shrink(0)},
							Children: headerBadges,
						},
					},
				},
				hDivider(colors),
				core.Scroll{
					Style: ui.FillRest,
					Children: []core.Node{
						core.View{
							Style: core.Style{Padding: core.All(workspaceui.SpaceM), Gap: workspaceui.SpaceM},
							Children: []core.Node{
								core.View{
									Style:    core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter},
									Children: []core.Node{filterTabs},
								},
								slotSection,
								core.Text{
									Content:   s.t("根路径：~/Library/Application Support/apksim/cache/data/<包名>/<环境名>/ · 占用中的环境需先停止对应实例后才能删除。"),
									Style:     ui.TypeCaption,
									StyleFunc: ui.Colored(colors.Muted),
								},
							},
						},
					},
				},
			},
		}
	}

	return core.View{
		Style:    core.Style{Direction: core.Row, FlexGrow: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
		Children: []core.Node{masterCol, vDivider(colors), detailContent},
	}
}

// Instance and the global data-slot page share the same inspector; the
// former mounts it only for the data slot whose engine lock matches this PID.
func renderInstanceDatabase(cx *core.Scope, s *appState, colors ui.Colors, pid int) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		target := s.dbTarget.Get()
		if target.PID != pid || target.Path == "" {
			return core.View{
				Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Padding: core.All(workspaceui.SpaceXL)},
				Children: []core.Node{workspaceui.EmptyState{
					Icon: lucide.Database, Title: s.t("尚未确认当前实例的数据槽"),
					Hint:    s.t("仅显示由当前实例 PID 实际持锁的数据槽，避免读取其他实例数据。"),
					Actions: []core.Node{ui.Button{Text: s.t("重新扫描"), Icon: lucide.RefreshCw, Variant: ui.ButtonSecondary, OnPress: s.refresh}},
				}},
			}
		}
		return renderDatabaseInspector(cx, s, colors, target)
	})
}

func inspectorDatabases(s *appState, target instanceDBTarget) []apksim.DatabaseInfo {
	dbs := s.databases.Get()
	if target.PID == 0 {
		return dbs
	}
	var scoped []apksim.DatabaseInfo
	for _, db := range dbs {
		if target.owns(db) {
			scoped = append(scoped, db)
		}
	}
	return scoped
}

func inspectorRunningLookup(s *appState, target instanceDBTarget) func(string, string) *apksim.Instance {
	insts := s.instances.GetUntracked()
	ownerBySlot := make(map[[2]string]int)
	for _, sl := range s.slots.Get() {
		if sl.LockPID > 0 {
			ownerBySlot[[2]string{sl.Package, sl.Name}] = sl.LockPID
		}
	}
	findRunning := func(pkg, slot string) *apksim.Instance {
		for i := range insts {
			it := &insts[i]
			itPkg := s.resolveInstancePackage(it.Package, it.APK, it.APKName)
			if pkg != "" && itPkg == pkg && slot != "" && it.Slot == slot {
				return it
			}
			if it.Slot == "" && (itPkg == "" || itPkg == pkg) && ownerBySlot[[2]string{pkg, slot}] == it.PID {
				return it
			}
		}
		return nil
	}

	if target.PID != 0 {
		return func(pkg, slot string) *apksim.Instance {
			if pkg == target.Package && slot == target.Slot {
				for i := range insts {
					if insts[i].PID == target.PID {
						return &insts[i]
					}
				}
			}
			return nil
		}
	}
	return findRunning
}

func renderDBCatalogRows(cx *core.Scope, s *appState, colors ui.Colors, target instanceDBTarget) core.Node {
	dbs := inspectorDatabases(s, target)
	findRunning := inspectorRunningLookup(s, target)
	q := strings.ToLower(strings.TrimSpace(s.dbSearch.Get()))
	type slotGroup struct {
		Package string
		Slot    string
		DBs     []apksim.DatabaseInfo
	}
	groupMap := map[string]*slotGroup{}
	for _, d := range dbs {
		if q != "" {
			hay := strings.ToLower(d.Package + " " + d.Slot + " " + d.Name)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		key := d.Package + "\x00" + d.Slot
		g, ok := groupMap[key]
		if !ok {
			g = &slotGroup{Package: d.Package, Slot: d.Slot}
			groupMap[key] = g
		}
		g.DBs = append(g.DBs, d)
	}
	groups := make([]*slotGroup, 0, len(groupMap))
	for _, g := range groupMap {
		sort.Slice(g.DBs, func(i, j int) bool { return g.DBs[i].Name < g.DBs[j].Name })
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool {
		ri := findRunning(groups[i].Package, groups[i].Slot) != nil
		rj := findRunning(groups[j].Package, groups[j].Slot) != nil
		if ri != rj {
			return ri
		}
		if groups[i].Package != groups[j].Package {
			return groups[i].Package < groups[j].Package
		}
		return groups[i].Slot < groups[j].Slot
	})

	var listNodes []core.Node
	for idx, g := range groups {
		if idx > 0 {
			listNodes = append(listNodes, core.View{Style: core.Style{Height: core.Pt(6)}})
		}
		running := findRunning(g.Package, g.Slot)
		var statusBadge core.Node
		if running != nil {
			statusBadge = ui.Badge{Text: fmt.Sprintf("PID %d", running.PID), Variant: ui.BadgeSuccess}
		} else {
			statusBadge = ui.Badge{Text: s.t("空闲"), Variant: ui.BadgeNeutral}
		}
		listNodes = append(listNodes, core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: core.Symmetric(4, workspaceui.SpaceXS)},
			Children: []core.Node{
				core.View{
					Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 1},
					Children: []core.Node{
						core.Text{Content: g.Slot, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: ui.Colored(colors.Text)},
						core.Text{Content: g.Package, MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
					},
				},
				statusBadge,
			},
		})
		for _, db := range g.DBs {
			item := db
			shortName := strings.TrimPrefix(item.Name, "databases/")
			sub := fmt.Sprintf("%.1f KB", float64(item.Size)/1024.0)
			if shortName == item.Name && strings.Contains(item.Name, "/") {
				shortName = filepath.Base(item.Name)
				sub = filepath.Dir(item.Name) + " · " + sub
			}
			listNodes = append(listNodes, ui.ListRow{
				Icon: lucide.Database,
				IconTint: func() core.Color {
					if item.Path == s.selectedDB.Get() {
						return colors.Accent()
					}
					return colors.Muted()
				},
				Title:    shortName,
				Subtitle: sub,
				Selected: func() bool { return item.Path == s.selectedDB.Get() },
				Label:    fmt.Sprintf("%s %s %s", item.Package, item.Slot, item.Name),
				OnPress:  func() { s.selectDatabase(item.Path) },
			})
		}
	}
	if len(listNodes) == 0 {
		listNodes = append(listNodes, core.View{
			Style: core.Style{Padding: core.All(workspaceui.SpaceM)},
			Children: []core.Node{core.Text{Content: func() string {
				if target.PID != 0 && len(dbs) == 0 {
					return s.t("当前实例数据槽未发现 SQLite 数据库，请重新扫描。")
				}
				if len(dbs) == 0 {
					return s.t("未发现 SQLite 数据库，请重新扫描。")
				}
				return s.tr("slots.empty_db")
			}(), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}},
		})
	}

	return core.View{Style: core.Style{Gap: 2}, Children: listNodes}
}

func renderDBHeader(cx *core.Scope, s *appState, colors ui.Colors, target instanceDBTarget) core.Node {
	dbs := inspectorDatabases(s, target)
	findRunning := inspectorRunningLookup(s, target)
	selectedPath := s.selectedDB.Get()
	var selectedInfo *apksim.DatabaseInfo
	for i := range dbs {
		if dbs[i].Path == selectedPath {
			c := dbs[i]
			selectedInfo = &c
			break
		}
	}

	var headerChildren []core.Node
	if selectedInfo != nil {
		running := findRunning(selectedInfo.Package, selectedInfo.Slot)
		headerChildren = append(headerChildren,
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2},
				Children: []core.Node{
					core.Text{Content: strings.TrimPrefix(selectedInfo.Name, "databases/"), MaxLines: 1, Style: ui.TypeHeading},
					core.Text{Content: fmt.Sprintf("%s / %s", selectedInfo.Package, selectedInfo.Slot), MaxLines: 1, Selectable: core.SelectableOn, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
				},
			},
		)
		badgeNode := ui.Badge{Text: s.t("空闲"), Variant: ui.BadgeNeutral}
		if running != nil {
			badgeNode = ui.Badge{Text: fmt.Sprintf(s.t("运行中 · PID %d"), running.PID), Variant: ui.BadgeSuccess}
		}
		headerChildren = append(headerChildren, core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS, FlexShrink: core.Shrink(0)},
			Children: []core.Node{
				core.View{
					Style:    core.Style{Height: core.Pt(24), JustifyContent: core.JustifyCenter},
					Children: []core.Node{badgeNode},
				},
				ui.Button{
					Text:    "Finder",
					Icon:    lucide.ExternalLink,
					Size:    ui.SizeSmall,
					Variant: ui.ButtonSecondary,
					OnPress: func() {
						if !s.databasePathAllowed(selectedInfo.Path) {
							return
						}
						if err := apksim.RevealInFinder(selectedInfo.Path); err != nil {
							s.showNotice(ui.ToastError, s.t("无法打开 Finder"), err.Error())
						}
					},
				},
			},
		})
	} else {
		headerChildren = append(headerChildren, core.Text{Content: s.t("请从左侧选择一个数据库"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)})
	}

	return core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS}, Children: headerChildren}
}

func renderDBTableRail(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	kit := workspaceui.ColorsOf(cx)
	// Only database selection changes the rail's identity. Choosing a table
	// or refreshing its result changes row styling, not the scroll container.
	return core.Dynamic(func(cx *core.Scope) core.Node {
		_ = s.selectedDB.Get()
		return core.View{
			Style:     core.Style{Width: core.Pt(216), FlexShrink: core.NoShrink, MinHeight: core.Pt(0)},
			StyleFunc: func() core.Style { return core.Style{Background: colors.Raised()} },
			Children: []core.Node{
				core.View{
					Style:    core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceM)},
					Children: []core.Node{ui.Icon(lucide.Table, 14, colors.Muted), core.Text{ContentFunc: func() string { return fmt.Sprintf(s.t("数据表 (%d)"), len(s.dbTables.Get())) }, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: ui.Colored(colors.Muted)}},
				},
				hDivider(colors),
				core.Scroll{TestID: "db-tables-scroll", Style: ui.FillRest, Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						tables := s.dbTables.Get()
						rows := make([]core.Node, 0, len(tables))
						for _, table := range tables {
							rows = append(rows, core.View{
								Role: core.RoleButton, Label: table, OnPress: func(core.PressEvent) { s.selectDBTable(table) },
								Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Height: core.Pt(28), Padding: core.Symmetric(0, workspaceui.SpaceS), CornerRadius: ui.RadiusControl},
								StyleFunc: func() core.Style {
									if s.selectedTable.Get() == table {
										return core.Style{Background: kit.Selected()}
									}
									return core.Style{Hover: &core.Style{Background: colors.Hover()}}
								},
								Children: []core.Node{ui.Icon(lucide.Table, 13, func() core.Color {
									if s.selectedTable.Get() == table {
										return colors.Accent()
									}
									return colors.Muted()
								}), core.Text{Content: table, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1, MinWidth: core.Pt(0)}), StyleFunc: func() core.Style {
									if s.selectedTable.Get() == table {
										return core.Style{Color: colors.Accent()}
									}
									return core.Style{Color: colors.Text()}
								}}},
							})
						}
						if len(rows) == 0 {
							rows = append(rows, core.Text{Content: s.t("当前数据库未发现用户数据表。"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)})
						}
						return core.View{Style: core.Style{Padding: core.All(workspaceui.SpaceXS), Gap: 2}, Children: rows}
					}),
				}},
			},
		}
	})
}

func renderDBResults(cx *core.Scope, s *appState, colors ui.Colors) core.Node {
	// Preserve both scroll axes for a repeated query, including while its
	// replacement is in flight. A different database/SQL has a new epoch.
	return core.Dynamic(func(cx *core.Scope) core.Node {
		_ = s.dbResultEpoch.Get()
		return core.View{Style: ui.FillRest, Children: []core.Node{
			core.View{Style: core.Style{Padding: core.Symmetric(workspaceui.SpaceXS, workspaceui.SpaceM), Gap: 4, FlexShrink: core.NoShrink}, Children: []core.Node{
				core.Dynamic(func(cx *core.Scope) core.Node {
					var status []core.Node
					res := s.dbResult.Get()
					if s.dbReading.Get() {
						status = append(status, core.Text{Content: s.t("正在执行查询…"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)})
					}
					if msg := s.dbError.Get(); msg != "" {
						status = append(status, workspaceui.Banner{Tone: workspaceui.Danger, Icon: lucide.CircleAlert, Text: msg})
					}
					if res != nil {
						title := fmt.Sprintf(s.t("查询结果 (%d 行 · %d 列)"), len(res.Rows), len(res.Columns))
						if len(res.Rows) == 0 {
							title = s.t("查询结果 (0 行)")
						}
						if s.dbReading.Get() || s.dbError.Get() != "" {
							title += " · " + s.t("上次结果")
						}
						status = append(status, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS}, Children: []core.Node{
							core.Text{Content: title, Style: ui.TypeHeading.Merge(core.Style{FlexGrow: 1, MinWidth: core.Pt(0)})},
							ui.Button{Text: s.t("复制 JSON"), Icon: lucide.Copy, Size: ui.SizeSmall, Variant: ui.ButtonSecondary, OnPress: func() {
								cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(res.RawJSON)}}}})
								s.showNotice(ui.ToastSuccess, s.t("已复制查询结果 JSON"), fmt.Sprintf(s.t("%d 行"), len(res.Rows)))
							}},
						}})
						if len(res.Rows) == 0 {
							status = append(status, core.Text{Content: s.t("空结果集"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)})
						}
					}
					return core.View{Style: core.Style{Gap: 4}, Children: status}
				}),
			}},
			core.Scroll{TestID: "db-result-scroll", Style: ui.FillRest, Children: []core.Node{
				core.Scroll{TestID: "db-result-horizontal", Horizontal: true, Style: core.Style{MinWidth: core.Pt(0)}, Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						if res := s.dbResult.Get(); res != nil && len(res.Rows) > 0 {
							return renderDBResultTable(cx, s, colors, res)
						}
						return nil
					}),
				}},
			}},
		}}
	})
}

func renderDatabaseInspector(cx *core.Scope, s *appState, colors ui.Colors, target instanceDBTarget) core.Node {
	width := cx.Env().Window().Width
	pickTable := target.PID != 0 || width < 1550
	stackCell := target.PID != 0 || width < 1250
	masterWidth := core.Points(256)
	if pickTable {
		masterWidth = 218
	}
	if target.PID != 0 || width < 1050 {
		masterWidth = 176
	}

	// The workbench itself must not subscribe to uptime, query results or the
	// catalog. Keep each scroll mounted and update only its inner content.
	runtimeMemo := core.NewMemo(cx, func() string { return instancesStructureSignature(s.instances.Get()) })
	masterCol := core.View{
		Style:     core.Style{Width: core.Pt(masterWidth), FlexShrink: core.Shrink(0), MinHeight: core.Pt(0)},
		StyleFunc: func() core.Style { return core.Style{Background: colors.Raised()} },
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS, Padding: core.All(workspaceui.SpaceS)},
				Children: []core.Node{
					core.View{
						Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)},
						Children: []core.Node{
							workspaceui.SearchField{
								Placeholder: func() string {
									if target.PID != 0 {
										return s.t("搜索数据库")
									}
									return s.tr("slots.search.placeholder")
								}(),
								Value:    s.dbSearch.Get,
								OnChange: s.dbSearch.Set,
							},
						},
					},
					ui.IconButton{
						Label:   s.tr("slots.rescan_db"),
						Icon:    lucide.RefreshCw,
						OnPress: s.refresh,
					},
				},
			},
			hDivider(colors),
			core.Scroll{
				TestID: "db-catalog-scroll",
				Style:  ui.FillRest,
				Children: []core.Node{
					core.View{
						Style: core.Style{Padding: core.All(workspaceui.SpaceS), Gap: 2},
						Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
							_ = runtimeMemo.Get()
							return renderDBCatalogRows(cx, s, colors, target)
						})},
					},
				},
			},
		},
	}

	queryCard := core.View{
		Style: core.Style{
			CornerRadius: ui.RadiusCard,
			BorderWidth:  1,
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			Gap:          workspaceui.SpaceXS,
			Padding:      core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceM),
		},
		StyleFunc: func() core.Style { return core.Style{Background: colors.Raised(), BorderColor: colors.Border()} },
		Children: []core.Node{
			core.Input{
				Label:       s.t("只读 SQL 查询"),
				Placeholder: "SELECT * FROM table_name LIMIT 50;",
				Value:       s.dbSQL.Get,
				OnChange:    s.dbSQL.Set,
				OnSubmit:    func(string) { s.runDBSQL() },
				Style: core.Style{
					FlexGrow: 1, MinWidth: core.Pt(0), FlexBasis: core.Pt(0),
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
			ui.Button{Text: s.t("执行查询"), Icon: lucide.Play, Size: ui.SizeSmall, Variant: ui.ButtonPrimary, Disabled: func() bool { return s.selectedDB.Get() == "" }, OnPress: s.runDBSQL},
		},
	}

	var tableRail, queryContent []core.Node
	if pickTable {
		queryContent = append(queryContent, core.Dynamic(func(cx *core.Scope) core.Node {
			tables := s.dbTables.Get()
			if len(tables) == 0 {
				return nil
			}
			options := make([]ui.Option[string], 0, len(tables))
			for _, table := range tables {
				options = append(options, ui.Option[string]{Value: table, Label: table})
			}
			return ui.FormRow{Title: s.t("数据表"), Control: ui.Select[string]{Label: s.t("选择数据表"), Placeholder: s.t("自定义 SQL"), Value: s.selectedTable.Get, OnChange: s.selectDBTable, Options: options, Style: core.Style{MinWidth: core.Pt(200)}}}
		}))
	} else {
		tableRail = []core.Node{renderDBTableRail(cx, s, colors), vDivider(colors)}
	}
	queryContent = append(queryContent, queryCard, core.Text{Content: s.t("只读查询 · 拖动分隔线调整列宽，点击单元格查看详情。"), MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)})
	tableRail = append(tableRail, core.View{Style: ui.FillRest, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.All(workspaceui.SpaceM), Gap: workspaceui.SpaceS, FlexShrink: core.NoShrink}, Children: queryContent},
		renderDBResults(cx, s, colors),
	}})
	detailCol := core.View{
		Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0)},
		Children: []core.Node{
			core.View{
				Style:     core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS, Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceL)},
				StyleFunc: func() core.Style { return core.Style{Background: colors.Raised()} },
				Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
					_ = runtimeMemo.Get()
					return renderDBHeader(cx, s, colors, target)
				})},
			},
			hDivider(colors),
			core.View{
				Style:    core.Style{Direction: core.Row, FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0)},
				Children: tableRail,
			},
		},
	}

	inspectorNode := core.Dynamic(func(cx *core.Scope) core.Node {
		cell := s.dbSelectedCell.Get()
		if cell == nil {
			return nil
		}
		panel := renderDBCellInspector(cx, s, colors, *cell, stackCell)
		if stackCell {
			return core.View{Style: core.Style{FlexShrink: core.NoShrink}, Children: []core.Node{hDivider(colors), panel}}
		}
		return core.View{Style: core.Style{Direction: core.Row, FlexShrink: core.NoShrink, MinHeight: core.Pt(0)}, Children: []core.Node{vDivider(colors), panel}}
	})

	panes := []core.Node{masterCol, vDivider(colors)}
	if stackCell {
		detailCol.Children = append(detailCol.Children, inspectorNode)
	}
	panes = append(panes, detailCol)
	if !stackCell {
		panes = append(panes, inspectorNode)
	}

	return core.View{
		Style:    core.Style{Direction: core.Row, FlexGrow: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
		Children: panes,
	}
}

func renderDBResultTable(cx *core.Scope, s *appState, colors ui.Colors, res *apksim.DBQueryResult) core.Node {
	colDefaults := make([]core.Points, len(res.Columns))
	colKeys := make([]string, len(res.Columns))
	for c, col := range res.Columns {
		maxLen := len([]rune(col))
		for _, row := range res.Rows {
			text := formatDBCell(row.Values[c])
			if idx := strings.IndexByte(text, '\n'); idx >= 0 {
				text = text[:idx]
			}
			if n := len([]rune(text)); n > maxLen {
				maxLen = n
			}
		}
		w := core.Points(maxLen*7 + 24)
		if w < 88 {
			w = 88
		}
		if w > 320 {
			w = 320
		}
		colDefaults[c] = w
		colKeys[c] = fmt.Sprintf("%d:%s", c, col)
	}

	const idxWidth core.Points = 44
	headerPanels := make([]base.ResizablePanel, 0, len(res.Columns))
	for c, col := range res.Columns {
		colName := col
		defW := colDefaults[c]
		headerPanels = append(headerPanels, base.ResizablePanel{
			Size:    func() core.Points { return s.getDBColWidth(colKeys[c], defW) + 1 },
			MinSize: 73, MaxSize: 721,
			TestID:   fmt.Sprintf("db-header-%d", c),
			OnResize: func(sz core.Points) { s.setDBColWidth(colKeys[c], sz-1) },
			Children: []core.Node{
				core.View{
					Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Padding: core.Symmetric(7, workspaceui.SpaceS)},
					Children: []core.Node{
						core.Text{Content: colName, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: ui.Colored(colors.Text)},
					},
				},
			},
		})
	}

	headerRow := core.View{
		Style:     core.Style{Direction: core.Row, AlignItems: core.AlignStretch},
		StyleFunc: func() core.Style { return core.Style{Background: colors.Surface()} },
		Children: []core.Node{
			core.View{
				Style: core.Style{Width: core.Pt(idxWidth), FlexShrink: core.Shrink(0), Padding: core.Symmetric(7, workspaceui.SpaceS)},
				Children: []core.Node{
					core.Text{Content: "#", MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: ui.Colored(colors.Muted)},
				},
			},
			vDivider(colors),
			ui.ResizablePanelGroup{
				Axis:        base.Horizontal,
				HandleLabel: s.t("调整列宽"),
				Panels:      headerPanels,
				StyleFunc: func() core.Style {
					var total core.Points
					for c, key := range colKeys {
						total += s.getDBColWidth(key, colDefaults[c]) + 1
					}
					return core.Style{Width: core.Pt(total), FlexBasis: core.Pt(total), FlexShrink: core.NoShrink}
				},
			},
		},
	}

	tableRows := make([]core.Node, 0, len(res.Rows)*2+1)
	tableRows = append(tableRows, headerRow)
	kit := workspaceui.ColorsOf(cx)

	for rIdx, row := range res.Rows {
		rowNum := rIdx
		tableRows = append(tableRows, hDivider(colors))
		cells := make([]core.Node, 0, len(res.Columns)*2+1)
		cells = append(cells, core.View{
			Style: core.Style{Width: core.Pt(idxWidth), FlexShrink: core.Shrink(0), Padding: core.Symmetric(6, workspaceui.SpaceS)},
			Children: []core.Node{
				core.Text{Content: fmt.Sprintf("%d", rIdx+1), MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			},
		})
		for c, col := range res.Columns {
			colName := col
			defW := colDefaults[c]
			raw := row.Values[c]
			isNull := raw == nil
			valText := formatDBCell(raw)
			textColor := colors.Text
			if isNull {
				textColor = colors.Muted
			}
			cells = append(cells, vDivider(colors))
			cells = append(cells, core.View{
				TestID: fmt.Sprintf("db-cell-%d-%d", rowNum, c),
				Style:  core.Style{FlexShrink: core.Shrink(0)},
				StyleFunc: func() core.Style {
					st := core.Style{
						Width:       core.Pt(s.getDBColWidth(colKeys[c], defW)),
						Padding:     core.Symmetric(6, workspaceui.SpaceS),
						BorderWidth: 0,
						BorderColor: core.Transparent,
					}
					if sel := s.dbSelectedCell.Get(); sel != nil && sel.RowIndex == rowNum && sel.ColumnIndex == c {
						st.Background = kit.Selected()
						st.BorderWidth = 1
						st.BorderColor = colors.Accent()
						st.Padding = core.Symmetric(5, workspaceui.SpaceS-1)
					}
					return st
				},
				OnPress: func(core.PressEvent) {
					rowJSON, _ := tryPrettyJSON(string(row.JSON))
					s.dbSelectedCell.Set(&dbSelectedCell{
						RowIndex:    rowNum,
						ColumnIndex: c,
						Column:      colName,
						Value:       valText,
						IsNull:      isNull,
						RowJSON:     rowJSON,
					})
				},
				Children: []core.Node{
					core.Text{
						Content:   valText,
						MaxLines:  2,
						Style:     core.Style{FontSize: 12},
						StyleFunc: ui.Colored(textColor),
					},
				},
			})
		}
		isAlt := rIdx%2 == 1
		tableRows = append(tableRows, core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignStretch},
			StyleFunc: func() core.Style {
				if isAlt {
					return core.Style{Background: colors.Surface()}
				}
				return core.Style{Background: colors.Raised()}
			},
			Children: cells,
		})
	}

	return core.View{Style: core.Style{Gap: 0}, Children: tableRows}
}

func renderDBCellInspector(cx *core.Scope, s *appState, colors ui.Colors, cell dbSelectedCell, stacked bool) core.Node {
	formatted, isJSON := tryPrettyJSON(cell.Value)
	valBadge := ui.Badge{Text: fmt.Sprintf(s.t("%d 字符"), len([]rune(cell.Value))), Variant: ui.BadgeNeutral}
	if isJSON {
		valBadge = ui.Badge{Text: s.t("JSON 已格式化"), Variant: ui.BadgeAccent}
	} else if cell.IsNull {
		valBadge = ui.Badge{Text: "NULL", Variant: ui.BadgeNeutral}
	}

	panelStyle := core.Style{Width: core.Pt(300), FlexShrink: core.NoShrink, MinHeight: core.Pt(0)}
	if stacked {
		panelStyle = core.Style{Height: core.Pt(210), MinHeight: core.Pt(0), FlexShrink: core.NoShrink}
	}
	return core.View{
		Style:     panelStyle,
		StyleFunc: func() core.Style { return core.Style{Background: colors.Surface()} },
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS, Padding: core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceM)},
				Children: []core.Node{
					core.View{
						Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2},
						Children: []core.Node{
							core.Text{Content: cell.Column, MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: ui.Colored(colors.Text)},
							core.Text{Content: fmt.Sprintf(s.t("行 #%d"), cell.RowIndex+1), MaxLines: 1, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
						},
					},
					valBadge,
					ui.IconButton{
						Label: s.t("关闭详情面板"),
						Icon:  lucide.X,
						OnPress: func() {
							s.dbSelectedCell.Set(nil)
						},
					},
				},
			},
			hDivider(colors),
			core.Scroll{
				Style: ui.FillRest,
				Children: []core.Node{
					core.View{
						Style: core.Style{Padding: core.All(workspaceui.SpaceM), Gap: workspaceui.SpaceM},
						Children: []core.Node{
							core.View{
								Style: core.Style{CornerRadius: ui.RadiusCard, BorderWidth: 1, Gap: 0},
								StyleFunc: func() core.Style {
									return core.Style{Background: colors.Raised(), BorderColor: colors.Border()}
								},
								Children: []core.Node{
									core.View{
										Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(6, workspaceui.SpaceS)},
										Children: []core.Node{
											core.Text{Content: s.t("单元格内容"), Style: ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: ui.Colored(colors.Muted)},
											core.View{Style: core.Style{FlexGrow: 1}},
											ui.Button{
												Text:    s.t("复制值"),
												Icon:    lucide.Copy,
												Size:    ui.SizeSmall,
												Variant: ui.ButtonSecondary,
												OnPress: func() {
													cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(cell.Value)}}}})
													s.showNotice(ui.ToastSuccess, s.t("已复制单元格内容"), cell.Column)
												},
											},
										},
									},
									hDivider(colors),
									core.View{
										Style: core.Style{Padding: core.All(workspaceui.SpaceS)},
										Children: []core.Node{
											core.Text{
												Content:    formatted,
												Selectable: core.SelectableOn,
												Style:      core.Style{FontSize: 12},
												StyleFunc: func() core.Style {
													if cell.IsNull {
														return core.Style{Color: colors.Muted()}
													}
													return core.Style{Color: colors.Text()}
												},
											},
										},
									},
								},
							},
							core.View{
								Style: core.Style{CornerRadius: ui.RadiusCard, BorderWidth: 1, Gap: 0},
								StyleFunc: func() core.Style {
									return core.Style{Background: colors.Raised(), BorderColor: colors.Border()}
								},
								Children: []core.Node{
									core.View{
										Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(6, workspaceui.SpaceS)},
										Children: []core.Node{
											core.Text{Content: s.t("整行 JSON"), Style: ui.TypeCaption.Merge(core.Style{FontWeight: ui.Semibold}), StyleFunc: ui.Colored(colors.Muted)},
											core.View{Style: core.Style{FlexGrow: 1}},
											ui.Button{
												Text:    s.t("复制整行"),
												Icon:    lucide.Copy,
												Size:    ui.SizeSmall,
												Variant: ui.ButtonSecondary,
												OnPress: func() {
													cx.WriteClipboardItems([]core.ClipboardItem{{Representations: []core.ClipboardRepresentation{{Type: "text/plain", Data: []byte(cell.RowJSON)}}}})
													s.showNotice(ui.ToastSuccess, s.t("已复制整行 JSON"), fmt.Sprintf(s.t("行 #%d"), cell.RowIndex+1))
												},
											},
										},
									},
									hDivider(colors),
									core.View{
										Style: core.Style{Padding: core.All(workspaceui.SpaceS)},
										Children: []core.Node{
											core.Text{
												Content:    cell.RowJSON,
												Selectable: core.SelectableOn,
												Style:      core.Style{FontSize: 12},
												StyleFunc:  ui.Colored(colors.Text),
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func tryPrettyJSON(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return raw, false
	}
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var buf bytes.Buffer
		if err := json.Indent(&buf, []byte(trimmed), "", "  "); err == nil {
			return buf.String(), true
		}
	}
	if idx := strings.Index(raw, ">>>"); idx >= 0 {
		prefix := raw[:idx+3]
		payload := strings.TrimSpace(raw[idx+3:])
		if strings.HasPrefix(payload, "{") || strings.HasPrefix(payload, "[") {
			var buf bytes.Buffer
			if err := json.Indent(&buf, []byte(payload), "", "  "); err == nil {
				return prefix + "\n" + buf.String(), true
			}
		}
	}
	return raw, false
}

func formatDBCell(v any) string {
	if v == nil {
		return "NULL"
	}
	s := fmt.Sprintf("%v", v)
	return strings.ReplaceAll(s, "\r\n", "\n")
}

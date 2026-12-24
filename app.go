package main

import (
	"fmt"

	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func Root(cx *core.Scope) core.Node {
	_ = workspaceui.Apply(cx)
	workspaceui.KeepWindow(cx, 680, 520)
	s := newAppState(cx)

	shell := workspaceui.Shell{
		Brand:    "apksim",
		Selected: s.section.Get,
		Navigate: func(id string) {
			s.launchSheetOpen.Set(false)
			s.section.Set(id)
		},
		Sections: func() []ui.SidebarSection {
			return []ui.SidebarSection{
				{
					Title: "工作台",
					Items: []ui.SidebarItem{
						{ID: navApps, Text: "应用", Content: workspaceui.NavLabel{Icon: lucide.LayoutGrid, Text: "应用", Count: len(s.apps.Get())}},
						{ID: navInstances, Text: "实例", Content: workspaceui.NavLabel{Icon: lucide.Layers, Text: "实例", Count: len(s.instances.Get()), Unread: len(s.instances.Get()) > 0}},
						{ID: navMirror, Text: "流媒体服务", Content: workspaceui.NavLabel{Icon: lucide.Server, Text: "流媒体服务", Unread: s.serveRunning.Get()}},
					},
				},
				{
					Title: "系统",
					Items: []ui.SidebarItem{
						{ID: navSlots, Text: "数据槽", Content: workspaceui.NavLabel{Icon: lucide.Database, Text: "数据槽", Count: len(s.slots.Get()) + len(s.databases.Get())}},
						{ID: navSettings, Text: "设置", Content: workspaceui.NavLabel{Icon: lucide.Settings, Text: "设置"}},
					},
				},
			}
		},
		SidebarFooter: []core.Node{
			workspaceui.ConnectionItem{
				Tone: connectionTone(s.env.ApksimPath != ""),
				Text: func() string {
					if s.env.Version != "" {
						return s.env.Version
					}
					if s.env.ApksimPath == "" {
						return "未检测到 apksim"
					}
					return "apksim 就绪"
				},
			},
		},
		Header: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				title := sectionTitle(s)
				return core.Text{Content: title, MaxLines: 1, Style: ui.TypeTitle}
			}),
		},
		Actions: []core.Node{
			core.Show{
				When: s.launchSheetOpen.Get,
				Then: func(*core.Scope) core.Node {
					return ui.Button{
						Text:    "返回",
						Icon:    lucide.ArrowLeft,
						Size:    ui.SizeSmall,
						Variant: ui.ButtonSecondary,
						OnPress: func() { s.launchSheetOpen.Set(false) },
					}
				},
			},
			core.Show{
				When: func() bool { return !s.launchSheetOpen.Get() },
				Then: func(*core.Scope) core.Node {
					return ui.Button{
						Text:    "导入 APK",
						Icon:    lucide.Plus,
						Size:    ui.SizeSmall,
						Variant: ui.ButtonPrimary,
						OnPress: func() { s.openLaunchSheet("general") },
					}
				},
			},
			ui.IconButton{
				Label:   "刷新实例与数据槽",
				Icon:    lucide.RefreshCw,
				OnPress: s.refresh,
			},
			core.Show{
				When: func() bool { return s.selectedInstance() != nil },
				Then: func(*core.Scope) core.Node {
					return ui.IconButton{
						Label: "停止当前选中实例",
						Icon:  lucide.Square,
						OnPress: func() {
							if inst := s.selectedInstance(); inst != nil {
								s.requestStop(*inst)
							}
						},
					}
				},
			},
		},
		Inspector: &workspaceui.Inspector{
			Icon:  lucide.PanelRight,
			Title: "详情与多开",
			Open:  true,
			Available: func() bool {
				return !s.launchSheetOpen.Get() && s.section.Get() == navApps && s.selectedApp() != nil
			},
			Content: func(cx *core.Scope) core.Node {
				return renderAppInspector(cx, s)
			},
		},
		Content: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				if s.launchSheetOpen.Get() {
					return renderLaunchView(cx, s)
				}
				switch s.section.Get() {
				case navInstances:
					return renderInstancesView(cx, s)
				case navMirror:
					return renderMirrorView(cx, s)
				case navSlots:
					return renderSlotsView(cx, s)
				case navSettings:
					return renderSettingsView(cx, s)
				default:
					return renderAppsView(cx, s)
				}
			}),
		},
	}

	noticeNode := core.Show{
		When: func() bool { return s.notice.Get() != nil },
		Then: func(*core.Scope) core.Node {
			n := s.notice.Get()
			if n == nil {
				return nil
			}
			return workspaceui.Notice{
				Kind:      n.Kind,
				Title:     n.Title,
				Detail:    n.Detail,
				OnDismiss: func() { s.notice.Set(nil) },
			}
		},
	}

	confirmNode := ui.AlertDialog{
		Open: func() bool { return s.confirm.Get() != nil },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				s.confirm.Set(nil)
			}
		},
		TitleFunc: func() string {
			if c := s.confirm.Get(); c != nil {
				return c.Title
			}
			return ""
		},
		DescriptionFunc: func() string {
			if c := s.confirm.Get(); c != nil {
				return c.Description
			}
			return ""
		},
		StyleFunc: workspaceui.DialogPanel(cx),
		Actions: []ui.AlertAction{
			{Text: "取消", Variant: ui.ButtonSecondary, Role: core.AlertCancel},
			{
				TextFunc: func() string {
					if c := s.confirm.Get(); c != nil && c.ActionLabel != "" {
						return c.ActionLabel
					}
					return "确认"
				},
				Variant: ui.ButtonDanger,
				Role:    core.AlertDestructive,
				Default: true,
				OnPress: func() {
					if c := s.confirm.GetUntracked(); c != nil && c.Run != nil {
						run := c.Run
						s.confirm.Set(nil)
						run()
					}
				},
			},
		},
	}

	dropOverlay := core.Show{
		When: s.dragActive.Get,
		Then: func(cx *core.Scope) core.Node {
			colors := ui.ColorsOf(cx)
			return core.View{
				Style: core.Style{
					Padding:     core.Symmetric(workspaceui.SpaceS, workspaceui.SpaceL),
					BorderWidth: 1,
				},
				StyleFunc: func() core.Style {
					kit := workspaceui.ColorsOf(cx)
					return core.Style{Background: kit.Selected(), BorderColor: colors.Accent()}
				},
				Children: []core.Node{
					workspaceui.Banner{
						Tone: workspaceui.Accent,
						Icon: lucide.Upload,
						Text: "松开以打开启动配置并执行 compat 预检",
					},
				},
			}
		},
	}

	return core.View{
		Style:           core.Style{FlexGrow: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
		OnFileDragEnter: func() { s.dragActive.Set(true) },
		OnFileDragLeave: func() { s.dragActive.Set(false) },
		OnFileDrop:      s.handleFileDrop,
		Children: []core.Node{
			dropOverlay,
			core.View{
				Style:    core.Style{FlexGrow: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
				Children: []core.Node{workspaceui.Frame(shell, noticeNode, confirmNode)},
			},
		},
	}
}

func connectionTone(ok bool) workspaceui.Tone {
	if ok {
		return workspaceui.Success
	}
	return workspaceui.Danger
}

func sectionTitle(s *appState) string {
	if s.launchSheetOpen.Get() {
		return "启动配置与预检"
	}
	switch s.section.Get() {
	case navInstances:
		if inst := s.selectedInstance(); inst != nil {
			return fmt.Sprintf("实例 · PID %d (%s)", inst.PID, inst.APKName)
		}
		return "实例工作台"
	case navMirror:
		return "流媒体服务"
	case navSlots:
		return "数据槽"
	case navSettings:
		return "环境与外观设置"
	default:
		return "应用管理"
	}
}

func main() { nsgo.Run(Root) }

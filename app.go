package main

import (
	"github.com/dengwenyu/apksim-gui/internal/surfaceview"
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
	return renderApp(cx, newAppState(cx))
}

func renderApp(cx *core.Scope, s *appState) core.Node {
	navigate := func(id string) {
		s.launchSheetOpen.Set(false)
		s.setSection(id)
	}

	cx.OnKey("mod+1", func() { navigate(navApps) })
	cx.OnKey("mod+2", func() { navigate(navInstances) })
	cx.OnKey("mod+3", func() { navigate(navMirror) })
	cx.OnKey("mod+4", func() { navigate(navSlots) })
	cx.OnKey("mod+5", func() { navigate(navSettings) })
	cx.OnKey("mod+,", func() { navigate(navSettings) })
	cx.OnKey("mod+a", s.handleLogModA)
	cx.OnKey("escape", func() {
		if s.launchSheetOpen.Get() {
			s.launchSheetOpen.Set(false)
		}
	})

	shell := workspaceui.Shell{
		Brand:    "apksim",
		Selected: s.section.Get,
		Navigate: navigate,
		Sections: func() []ui.SidebarSection {
			return []ui.SidebarSection{
				{
					Title: s.tr("nav.section.workspace"),
					Items: []ui.SidebarItem{
						{ID: navApps, Text: s.tr("nav.apps"), Content: workspaceui.NavLabel{Icon: lucide.LayoutGrid, Text: s.tr("nav.apps"), Count: len(s.apps.Get())}},
						{ID: navInstances, Text: s.tr("nav.instances"), Content: workspaceui.NavLabel{Icon: lucide.Layers, Text: s.tr("nav.instances"), Count: len(s.instances.Get()), Unread: len(s.instances.Get()) > 0}},
						{ID: navMirror, Text: s.tr("nav.mirror"), Content: workspaceui.NavLabel{Icon: lucide.Server, Text: s.tr("nav.mirror"), Unread: s.serveRunning.Get()}},
					},
				},
				{
					Title: s.tr("nav.section.system"),
					Items: []ui.SidebarItem{
						{ID: navSlots, Text: s.tr("nav.slots"), Content: workspaceui.NavLabel{Icon: lucide.Database, Text: s.tr("nav.slots"), Count: len(s.slots.Get()) + len(s.databases.Get())}},
						{ID: navSettings, Text: s.tr("nav.settings"), Content: workspaceui.NavLabel{Icon: lucide.Settings, Text: s.tr("nav.settings")}},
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
						return s.tr("status.apksim_missing")
					}
					return s.tr("status.apksim_ready")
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
						Text:    s.tr("action.back"),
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
						Text:    s.tr("action.import_apk"),
						Icon:    lucide.Plus,
						Size:    ui.SizeSmall,
						Variant: ui.ButtonPrimary,
						OnPress: func() { s.openLaunchSheet("general") },
					}
				},
			},
			core.Show{
				When: func() bool { return s.launchSheetOpen.Get() || s.section.Get() == navApps || s.section.Get() == navInstances },
				Then: func(*core.Scope) core.Node {
					return ui.Button{
						Text: s.t("启动记录"),
						Icon: lucide.Clock,
						Size: ui.SizeSmall,
						Variant: ui.ButtonSecondary,
						OnPress: func() { s.launchHistoryOpen.Set(true) },
					}
				},
			},
			ui.IconButton{
				Label:   s.tr("action.refresh"),
				Icon:    lucide.RefreshCw,
				OnPress: s.refresh,
			},
			core.Show{
				When: func() bool { return s.selectedInstance() != nil },
				Then: func(*core.Scope) core.Node {
					return ui.IconButton{
						Label: s.tr("action.stop_selected"),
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
			Title: s.tr("inspector.apps_title"),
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
			{Text: s.tr("action.cancel"), Variant: ui.ButtonSecondary, Role: core.AlertCancel},
			{
				TextFunc: func() string {
					if c := s.confirm.Get(); c != nil && c.ActionLabel != "" {
						return c.ActionLabel
					}
					return s.tr("action.confirm")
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
						Text: s.tr("drop.overlay"),
					},
				},
			}
		},
	}

	noteDialogNode := ui.Dialog{
		Open: func() bool { return s.noteDialogKey.Get() != "" },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				s.noteDialogKey.Set("")
			}
		},
		OnConfirm: s.saveNoteDialog,
		TitleFunc: func() string {
			return s.tr("note.dialog.title")
		},
		DescriptionFunc: func() string {
			if lbl := s.noteDialogLabel.Get(); lbl != "" {
				return lbl
			}
			return s.noteDialogKey.Get()
		},
		StyleFunc: workspaceui.DialogPanel(cx),
		Children: []core.Node{
			core.Input{
				Label:       s.tr("note.dialog.label"),
				Placeholder: s.tr("note.dialog.placeholder"),
				Value:       s.noteDialogText.Get,
				OnChange:    s.noteDialogText.Set,
				OnSubmit:    func(string) { s.saveNoteDialog() },
				Style: core.Style{
					Height:       core.Pt(ui.ButtonHeight),
					CornerRadius: ui.RadiusControl,
					BorderWidth:  1,
					Padding:      core.Symmetric(0, workspaceui.SpaceS),
				},
				StyleFunc: func() core.Style {
					colors := ui.ColorsOf(cx)
					return core.Style{Background: colors.Field(), BorderColor: colors.FieldBorder(), Color: colors.Text()}
				},
			},
		},
		Footer: []core.Node{
			ui.Button{Text: s.tr("action.cancel"), Variant: ui.ButtonSecondary, OnPress: func() { s.noteDialogKey.Set("") }},
			ui.Button{Text: s.tr("action.save_note"), Variant: ui.ButtonPrimary, OnPress: s.saveNoteDialog},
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
				Children: []core.Node{workspaceui.Frame(shell, noticeNode, confirmNode, noteDialogNode, renderLaunchHistory(cx, s))},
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
		return s.tr("title.launch")
	}
	switch s.section.Get() {
	case navInstances:
		if inst := s.selectedInstance(); inst != nil {
			return s.trf("title.instance_detail", inst.PID, inst.APKName)
		}
		return s.tr("title.instances")
	case navMirror:
		return s.tr("title.mirror")
	case navSlots:
		return s.tr("title.slots")
	case navSettings:
		return s.tr("title.settings")
	default:
		return s.tr("title.apps")
	}
}

func main() {
	options := append([]nsgo.Option{nsgo.WindowSize(1180, 760)}, surfaceview.Options()...)
	nsgo.Run(Root, options...)
}

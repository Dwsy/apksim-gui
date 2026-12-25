package main

import (
	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderSettingsView(cx *core.Scope, s *appState) core.Node {
	val := func(v string) func() string {
		return func() string {
			if v == "" {
				return s.tr("settings.env.not_detected")
			}
			return v
		}
	}
	aotStatus := func() string {
		if s.env.HasAOTCache {
			return s.tr("settings.env.aot_ready")
		}
		return s.tr("settings.env.aot_missing")
	}
	droidsimStatus := func() string {
		if s.env.AndroidCLIPath == "" {
			return s.tr("settings.env.droidsim_no_cli")
		}
		if !s.env.HasDroidsimPack {
			return s.tr("settings.env.droidsim_no_pack")
		}
		return s.tr("settings.env.droidsim_ready")
	}

	return core.Scroll{
		Style: ui.FillRest,
		Children: []core.Node{
			core.View{
				Style: core.Style{Padding: core.All(workspaceui.SpaceL), Gap: workspaceui.SpaceM},
				Children: []core.Node{
					workspaceui.InspectorGroup(s.tr("settings.appearance"),
						workspaceui.AppearanceChoice{
							Value:    s.appearance.Get,
							OnChange: s.setAppearance,
						},
					),
					ui.FormSection{
						Title: s.tr("settings.language"),
						Children: []core.Node{
							ui.FormRow{
								Icon:   lucide.Globe,
								Title:  s.tr("settings.language.title"),
								Detail: s.tr("settings.language.detail"),
								Control: ui.Select[string]{
									Label:    s.tr("settings.language.title"),
									Value:    s.uiLocale.Get,
									OnChange: s.setLocale,
									Style:    core.Style{MinWidth: core.Pt(200)},
									Options: []ui.Option[string]{
										{Value: LocaleZhCN, Label: s.tr("settings.language.zh")},
										{Value: LocaleEn, Label: s.tr("settings.language.en")},
									},
								},
							},
						},
					},
					ui.FormSection{
						Title:  s.tr("settings.perf.title"),
						Footer: s.tr("settings.perf.footer"),
						Children: []core.Node{
							ui.FormRow{
								Icon:   lucide.Activity,
								Title:  s.tr("settings.perf.toggle_title"),
								Detail: s.tr("settings.perf.toggle_detail"),
								Control: ui.Switch{
									Label:    s.tr("settings.perf.toggle_title"),
									Checked:  s.perfMonitor.Get,
									OnChange: s.setPerfMonitor,
								},
							},
						},
					},
					core.Dynamic(func(cx *core.Scope) core.Node {
						notes := s.sortedInstanceNotes()
						rows := make([]core.Node, 0, len(notes))
						for _, item := range notes {
							e := item
							rows = append(rows, ui.FormRow{
								Icon:   lucide.Pencil,
								Title:  e.Note,
								Detail: e.Key,
								Control: core.View{
									Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS},
									Children: []core.Node{
										ui.IconButton{
											Label: s.tr("action.edit_note") + " " + e.Key,
											Icon:  lucide.Pencil,
											OnPress: func() {
												s.openNoteEditor(e.Key, e.Key)
											},
										},
										ui.IconButton{
											Label: s.tr("action.delete_note") + " " + e.Key,
											Icon:  lucide.Trash,
											OnPress: func() {
												s.deleteInstanceNote(e.Key)
											},
										},
									},
								},
							})
						}
						if len(rows) == 0 {
							rows = append(rows, ui.FormRow{
								Icon:   lucide.Info,
								Title:  s.tr("settings.notes.empty_title"),
								Detail: s.tr("settings.notes.empty_detail"),
							})
						}
						return ui.FormSection{
							Title:    s.tr("settings.notes.title"),
							Footer:   s.tr("settings.notes.footer"),
							Children: rows,
						}
					}),
					workspaceui.InspectorGroup(s.tr("settings.env.title"),
						workspaceui.InspectorRow(s.tr("settings.env.version"), val(s.env.Version)),
						workspaceui.InspectorRow(s.tr("settings.env.path"), val(s.env.ApksimPath)),
						workspaceui.InspectorRow(s.tr("settings.env.scripts_dir"), val(s.env.ScriptsDir)),
						workspaceui.InspectorRow(s.tr("settings.env.adb_path"), val(s.env.AdbPath)),
						workspaceui.InspectorRow(s.tr("settings.env.state_dir"), val(s.env.StateDir)),
						workspaceui.InspectorRow(s.tr("settings.env.aot_cache"), aotStatus),
						workspaceui.InspectorRow(s.tr("settings.env.android_cli"), val(s.env.AndroidCLIPath)),
						workspaceui.InspectorRow(s.tr("settings.env.droidsim_engine"), droidsimStatus),
					),
					workspaceui.Banner{
						Tone: workspaceui.Neutral,
						Icon: lucide.ShieldCheck,
						Text: s.tr("settings.security.banner"),
					},
				},
			},
		},
	}
}

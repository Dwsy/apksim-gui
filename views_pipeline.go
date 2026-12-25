package main

import (
	"fmt"
	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"path/filepath"
)

func renderPipeline(cx *core.Scope, s *appState, steps []pipelineStep) core.Node {
	colors := ui.ColorsOf(cx)
	kit := workspaceui.ColorsOf(cx)
	pills := make([]core.Node, 0, len(steps))
	var failedErrs []string

	for _, st := range steps {
		iconFn := lucide.Circle
		tone := workspaceui.Neutral
		ink := colors.Muted
		switch st.State {
		case stepRunning:
			iconFn = lucide.LoaderCircle
			tone = workspaceui.Accent
			ink = colors.Accent
		case stepDone:
			iconFn = lucide.CircleCheck
			tone = workspaceui.Success
			ink = colors.Up
		case stepFailed:
			iconFn = lucide.CircleX
			tone = workspaceui.Danger
			ink = colors.Danger
			if st.Error != "" {
				failedErrs = append(failedErrs, s.t(st.Title)+": "+st.Error)
			}
		case stepSkipped:
			iconFn = lucide.CircleSlash
		}

		localTone := tone
		pills = append(pills, core.View{
			Style: core.Style{
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          4,
				Padding:      core.Symmetric(3, workspaceui.SpaceS),
				CornerRadius: ui.RadiusControl,
				BorderWidth:  1,
			},
			StyleFunc: func() core.Style {
				return core.Style{Background: kit.Fill(localTone), BorderColor: kit.Line(localTone)}
			},
			Children: []core.Node{
				ui.Icon(iconFn, 13, ink),
				core.Text{Content: s.t(st.Title), MaxLines: 1, Style: ui.TypeCaption},
			},
		})
	}

	nodes := []core.Node{
		core.View{
			Role:     core.RoleGroup,
			Label:    s.t("启动流程"),
			Style:    core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS},
			Children: pills,
		},
	}
	for _, msg := range failedErrs {
		nodes = append(nodes, core.Text{
			Content:    msg,
			Selectable: core.SelectableOn,
			Style:      ui.TypeCaption,
			StyleFunc:  ui.Colored(colors.Danger),
		})
	}
	return core.View{Style: core.Style{Gap: workspaceui.SpaceXS}, Children: nodes}
}

func renderLaunchAttemptStrip(cx *core.Scope, s *appState, a launchAttempt) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: "launch-attempt-strip",
		Style:  core.Style{Gap: workspaceui.SpaceXS},
		Children: []core.Node{
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS},
				Children: []core.Node{
					core.Text{Content: launchAttemptTitle(a), MaxLines: 1, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1}), StyleFunc: ui.Colored(colors.Muted)},
					ui.IconButton{Icon: lucide.Clock, Label: s.t("启动记录"), Size: 22, OnPress: func() { s.launchHistoryOpen.Set(true) }},
					ui.IconButton{Icon: lucide.X, Label: s.t("关闭启动提示"), Size: 22, OnPress: func() { s.dismissLaunch(a.ID) }},
				},
			},
			renderPipeline(cx, s, a.Steps),
		},
	}
}

func launchAttemptTitle(a launchAttempt) string {
	label := filepath.Base(a.APK)
	if a.PID > 0 {
		label += fmt.Sprintf(" · PID %d", a.PID)
	}
	return label
}

func renderLaunchHistory(cx *core.Scope, s *appState) core.Node {
	return ui.Dialog{
		Open:         s.launchHistoryOpen.Get,
		OnOpenChange: func(open bool, _ base.Reason) { s.launchHistoryOpen.Set(open) },
		TitleFunc:    func() string { return s.t("启动记录") },
		DescriptionFunc: func() string {
			return s.t("最近 30 次已结束的启动及正在进行的启动。关闭提示不会删除记录。")
		},
		Style:     core.Style{Width: core.Pt(540)},
		StyleFunc: workspaceui.DialogPanel(cx),
		Children: []core.Node{
			core.Scroll{
				Style: core.Style{MaxHeight: core.Pt(380), MinHeight: core.Pt(100)},
				Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						colors := ui.ColorsOf(cx)
						var rows []core.Node
						for _, a := range s.launchAttempts.Get() {
							label, badge := "正在启动实例", ui.BadgeAccent
							switch a.Status {
							case launchReady:
								label, badge = "首帧已就绪", ui.BadgeSuccess
							case launchFailed:
								label, badge = "启动失败", ui.BadgeDanger
							case launchTimedOut:
								label, badge = "启动等待超时", ui.BadgeWarn
							}
							prefix := a.SlotPrefix
							if prefix == "" {
								prefix = "default / instance-N"
							}
							body := []core.Node{
								core.View{
									Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceS},
									Children: []core.Node{
										core.Text{Content: launchAttemptTitle(a), MaxLines: 1, Style: ui.TypeBody.Merge(core.Style{FontWeight: ui.Semibold, FlexGrow: 1, MinWidth: core.Pt(0)})},
										ui.Badge{Text: s.t(label), Variant: badge},
									},
								},
								core.Text{Content: a.StartedAt.Local().Format("01-02 15:04:05") + " · " + s.t("槽前缀: ") + prefix, Selectable: core.SelectableOn, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
							}
							if a.Status != launchReady {
								body = append(body, renderPipeline(cx, s, a.Steps))
							}
							if len(rows) > 0 {
								rows = append(rows, hDivider(colors))
							}
							rows = append(rows, core.View{Style: core.Style{Padding: core.Symmetric(workspaceui.SpaceS, 0), Gap: workspaceui.SpaceXS}, Children: body})
						}
						if len(rows) == 0 {
							rows = append(rows, core.Text{Content: s.t("暂无启动记录"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)})
						}
						return core.View{Children: rows}
					}),
				},
			},
		},
		Footer: []core.Node{
			ui.Button{Text: s.t("关闭启动记录"), Variant: ui.ButtonSecondary, OnPress: func() { s.launchHistoryOpen.Set(false) }},
		},
	}
}

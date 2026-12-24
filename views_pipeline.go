package main

import (
	"github.com/frostyard/frostui/workspaceui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func hasActiveOrFailedPipeline(steps []pipelineStep) bool {
	for _, st := range steps {
		if st.State == stepRunning || st.State == stepFailed {
			return true
		}
	}
	return false
}

func renderPipeline(cx *core.Scope, steps []pipelineStep) core.Node {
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
				failedErrs = append(failedErrs, st.Title+": "+st.Error)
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
				core.Text{Content: st.Title, MaxLines: 1, Style: ui.TypeCaption},
			},
		})
	}

	nodes := []core.Node{
		core.View{
			Role:     core.RoleGroup,
			Label:    "启动流程",
			Style:    core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: workspaceui.SpaceXS},
			Children: pills,
		},
	}
	for _, msg := range failedErrs {
		nodes = append(nodes, core.Text{
			Content:    msg,
			MaxLines:   2,
			Selectable: core.SelectableOn,
			Style:      ui.TypeCaption,
			StyleFunc:  ui.Colored(colors.Danger),
		})
	}
	return core.View{Style: core.Style{Gap: workspaceui.SpaceXS}, Children: nodes}
}

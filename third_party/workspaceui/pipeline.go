package workspaceui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// PipelineState is where a step of a Pipeline stands.
type PipelineState uint8

const (
	// PipelineReady waits for a run.
	PipelineReady PipelineState = iota
	// PipelineQueued is in the run, after the steps before it.
	PipelineQueued
	// PipelineRunning runs now.
	PipelineRunning
	// PipelineDone ended well.
	PipelineDone
	// PipelineFailed ended with an error.
	PipelineFailed
	// PipelineHeld waits for a person's confirmation.
	PipelineHeld
	// PipelineSkipped was left out of this run.
	PipelineSkipped
)

// Words is the state as a person reads it. A value outside the seven states
// reads as Ready.
func (s PipelineState) Words() string {
	switch s {
	case PipelineQueued:
		return "Queued"
	case PipelineRunning:
		return "Running"
	case PipelineDone:
		return "Done"
	case PipelineFailed:
		return "Failed"
	case PipelineHeld:
		return "Held"
	case PipelineSkipped:
		return "Skipped"
	default:
		return "Ready"
	}
}

// icon is the state's mark, nil for Running, which shows NSGo's spinner
// instead. Each state has its own, so the shape says the state too.
func (s PipelineState) icon() func() *core.SVG {
	switch s {
	case PipelineQueued:
		return lucide.Clock
	case PipelineDone:
		return lucide.CircleCheck
	case PipelineFailed:
		return lucide.CircleX
	case PipelineHeld:
		return lucide.CirclePause
	case PipelineSkipped:
		return lucide.CircleSlash
	case PipelineRunning:
		return nil
	default:
		return lucide.Circle
	}
}

// testID names the state's mark in a test.
func (s PipelineState) testID() string {
	return "pipeline-icon-" + s.Words()
}

// PipelineStep is one item of a stage: a package, a file, an app.
type PipelineStep struct {
	Title string
	// Detail is a line under the title; empty leaves it out.
	Detail string
	// Error is a failed step's message, shown under the title and the
	// detail; empty leaves it out.
	Error string
	State PipelineState
}

// PipelineStage is one group of a run: a source of work, as an account or a
// host.
type PipelineStage struct {
	Title string
	Steps []PipelineStep
}

// Pipeline shows the stages of one run side by side, each a named list of
// its steps, left to right. A step shows its state in words and with its own
// mark, NSGo's spinner while it runs; a failed step shows its error there.
// The run is a group named "Pipeline" for assistive technology unless Label
// names it. It draws what it is given: it runs nothing and calls nothing.
type Pipeline struct {
	// Label names the run for assistive technology; empty is "Pipeline".
	Label string
	// Stages are shown in their order, and each stage's steps in theirs.
	Stages []PipelineStage
	// Progress is the run's overall fraction, 0 to 1, or nil for none: 0
	// is a bar at its start, not an absent one. A value outside 0 to 1 is
	// clamped.
	Progress *float32
}

func (p Pipeline) label() string {
	if p.Label == "" {
		return "Pipeline"
	}
	return p.Label
}

func (p Pipeline) Render(cx *core.Scope) core.Node {
	var children []core.Node
	if p.Progress != nil {
		fraction := *p.Progress
		fraction = min(1, max(0, fraction))
		children = append(children, ui.Progress{Label: "Overall progress", TestID: "pipeline-progress",
			Value: func() float32 { return fraction * 100 }})
	}
	stages := make([]core.Node, 0, len(p.Stages))
	for _, stage := range p.Stages {
		stages = append(stages, pipelineStageView(stage))
	}
	if len(stages) > 0 {
		children = append(children, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignStart, Gap: SpaceM}, Children: stages})
	}
	return core.View{Role: core.RoleGroup, Label: p.label(), TestID: "pipeline",
		Style: core.Style{Gap: SpaceS, Width: core.Pct(100)}, Children: children}
}

// pipelineStageView is one stage: its title, then its steps as a list named
// by the title.
func pipelineStageView(stage PipelineStage) core.Node {
	steps := stage.Steps
	list := ui.List{TestID: "pipeline-stage", Count: func() int { return len(steps) },
		EstimatedSize: 44, Gap: 2, Style: core.Style{Width: core.Pt(240), MaxWidth: core.Pct(100)},
		Row: func(cx *core.Scope, row core.ListRow) core.Node {
			return pipelineStepView(cx, steps[row.Index()])
		}}
	// The stage is the named group, so its title is not read twice: the
	// visible line is not an element of its own.
	return core.View{Role: core.RoleGroup, Label: stage.Title, Style: core.Style{Gap: SpaceXS}, Children: []core.Node{
		// Hidden from assistive technology: the group above already carries it.
		core.View{AccessibilityElementsHidden: func() bool { return true }, Children: []core.Node{
			core.Text{Content: stage.Title, Style: ui.TypeLabel},
		}},
		list,
	}}
}

// pipelineStepLabel is what assistive technology reads for a step: its
// state, its title, and the detail and error when they are there.
func pipelineStepLabel(step PipelineStep) string {
	label := step.State.Words() + ", " + step.Title
	if step.Detail != "" {
		label += ". " + step.Detail
	}
	if step.State == PipelineFailed && step.Error != "" {
		label += ". " + step.Error
	}
	return label
}

// pipelineStepView is one step: its state's mark, the state in words, the
// title, and the detail and error under it. The mark is decorative, so the
// list row's label says the state once.
func pipelineStepView(cx *core.Scope, step PipelineStep) core.Node {
	colors := ui.ColorsOf(cx)
	ink := func() core.Color {
		switch step.State {
		case PipelineRunning:
			return colors.Accent()
		case PipelineDone:
			return colors.Up()
		case PipelineFailed:
			return colors.Danger()
		case PipelineHeld:
			return colors.Warn()
		}
		return colors.Muted()
	}
	var mark core.Node
	if icon := step.State.icon(); icon != nil {
		mark = core.Icon{TestID: step.State.testID(), SVG: icon(),
			Style: core.Style{Width: core.Pt(14), Height: core.Pt(14)}, StyleFunc: func() core.Style { return core.Style{Color: ink()} }}
	} else {
		mark = ui.Spinner{Size: 14, TestID: "pipeline-spinner"}
	}
	lines := []core.Node{core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: SpaceXS}, Children: []core.Node{
		mark,
		core.Text{Content: step.State.Words(), Style: ui.TypeCaption, StyleFunc: ui.Colored(ink)},
		core.Text{Content: step.Title, MaxLines: 1, Style: ui.TypeLabel.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)})},
	}}}
	if step.Detail != "" {
		lines = append(lines, core.Text{Content: step.Detail, MaxLines: 2, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)})
	}
	// A step's error belongs to a failed step: a state moves on while a
	// stale message stays behind, and it must not be shown once it has.
	if step.State == PipelineFailed && step.Error != "" {
		lines = append(lines, core.Text{Content: step.Error, MaxLines: 3, TestID: "pipeline-error", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Danger)})
	}
	// One element for the step, named for it: what it draws is one child
	// hidden from assistive technology. GTK honours ElementsHidden and has no
	// grouping (NSGo's Linux backend), so the label is what a reader hears,
	// once, and the marks, words and spinner under it are not read again.
	// The list row takes no label of its own either.
	return core.View{TestID: "pipeline-step", Accessible: true, Label: pipelineStepLabel(step),
		Style: core.Style{Padding: core.Symmetric(4, 6), Width: core.Pct(100)}, Children: []core.Node{
			core.View{AccessibilityElementsHidden: func() bool { return true },
				Style: core.Style{Gap: 2, Width: core.Pct(100)}, Children: lines},
		}}
}

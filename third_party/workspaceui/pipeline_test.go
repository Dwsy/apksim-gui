package workspaceui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// pipelineOf starts a pipeline in a box wide enough for one stage.
func pipelineOf(t *testing.T, p Pipeline) *nsgotest.App {
	t.Helper()
	return themed(t, false, 900, func(*core.Scope) core.Node { return p })
}

// geometry is what a mark draws, without the colors a state tints it with, so
// a test compares the glyph itself.
func geometry[T any](ops []T) string {
	var b strings.Builder
	for _, op := range ops {
		v := reflect.ValueOf(op)
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			switch t.Field(i).Name {
			case "Color", "Gradient", "Dash", "Mesh", "Sampling", "Composite", "ImageIndex", "Text", "Font":
				continue
			}
			fmt.Fprintf(&b, "%s=%v;", t.Field(i).Name, v.Field(i).Interface())
		}
		b.WriteString("\n")
	}
	return b.String()
}

// glyphGeometry renders a glyph the test names and digests what it draws.
func glyphGeometry(t *testing.T, glyph func() *core.SVG) string {
	t.Helper()
	app := themed(t, false, 100, func(*core.Scope) core.Node {
		return core.Icon{SVG: glyph(), TestID: "ref-mark", Style: core.Style{Width: core.Pt(14), Height: core.Pt(14)}}
	})
	return geometry(app.Find("id:ref-mark").Ops)
}

// TestPipelineStepShowsItsStateInWords checks each of the seven states against
// its own literal words and glyph: the word is visible, the mark is that
// glyph drawn, and Running shows NSGo's spinner instead.
func TestPipelineStepShowsItsStateInWords(t *testing.T) {
	cases := []struct {
		state PipelineState
		words string
		glyph func() *core.SVG
	}{
		{PipelineReady, "Ready", lucide.Circle},
		{PipelineQueued, "Queued", lucide.Clock},
		{PipelineDone, "Done", lucide.CircleCheck},
		{PipelineFailed, "Failed", lucide.CircleX},
		{PipelineHeld, "Held", lucide.CirclePause},
		{PipelineSkipped, "Skipped", lucide.CircleSlash},
	}
	shapes := map[string]string{}
	for _, tc := range cases {
		t.Run(tc.words, func(t *testing.T) {
			app := pipelineOf(t, Pipeline{Stages: []PipelineStage{{Title: "Packages", Steps: []PipelineStep{
				{Title: "maild", State: tc.state},
			}}}})
			if !app.Exists("id:pipeline-step >> text:" + tc.words) {
				t.Errorf("the step does not show %q", tc.words)
			}
			mark := app.Find("id:pipeline-icon-" + tc.words)
			if got, want := geometry(mark.Ops), glyphGeometry(t, tc.glyph); got != want {
				t.Errorf("the %q mark is not %s drawn", tc.words, glyphName(tc.glyph))
			}
			shapes[geometry(mark.Ops)] = tc.words
		})
	}
	t.Run("Running", func(t *testing.T) {
		app := pipelineOf(t, Pipeline{Stages: []PipelineStage{{Title: "Packages", Steps: []PipelineStep{
			{Title: "maild", State: PipelineRunning},
		}}}})
		if !app.Exists("id:pipeline-step >> text:Running") {
			t.Error("the running step does not say Running")
		}
		app.Find("id:pipeline-spinner")
		if app.Exists("id:pipeline-icon-Running") {
			t.Error("the running step draws a still mark as well as the spinner")
		}
	})
	if len(shapes) != len(cases) {
		t.Errorf("the still states share a mark: %v", shapes)
	}
}

// glyphName names a glyph for a failure message.
func glyphName(glyph func() *core.SVG) string {
	for name, g := range map[string]func() *core.SVG{
		"Circle": lucide.Circle, "Clock": lucide.Clock, "CircleCheck": lucide.CircleCheck,
		"CircleX": lucide.CircleX, "CirclePause": lucide.CirclePause, "CircleSlash": lucide.CircleSlash,
	} {
		if reflect.ValueOf(g).Pointer() == reflect.ValueOf(glyph).Pointer() {
			return name
		}
	}
	return "another glyph"
}

// TestPipelineIsNamedPipeline checks the run's accessible name, "Pipeline"
// unless the caller names it, and a stage's list named by the stage.
func TestPipelineIsNamedPipeline(t *testing.T) {
	for _, tc := range []struct {
		name  string
		label string
		want  string
	}{
		{"default", "", "Pipeline"},
		{"named", "Update run", "Update run"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := pipelineOf(t, Pipeline{Label: tc.label, Stages: []PipelineStage{{Title: "Packages", Steps: []PipelineStep{
				{Title: "maild", State: PipelineDone},
			}}}})
			if !app.Exists("role:group " + tc.want) {
				t.Fatalf("no group named %q", tc.want)
			}
			if !app.Exists("role:group " + tc.want + " >> label:Packages") {
				t.Errorf("the run does not hold the stage's list")
			}
		})
	}
}

// TestPipelineRowsAreInTheAccessibilityTree checks that a reader hears a row's
// state, title, detail and, for a failed step, its error.
func TestPipelineRowsAreInTheAccessibilityTree(t *testing.T) {
	app := pipelineOf(t, Pipeline{Stages: []PipelineStage{{Title: "Packages", Steps: []PipelineStep{
		{Title: "maild", Detail: "0.12.0", Error: "exit status 1", State: PipelineFailed},
		{Title: "web", Detail: "0.12.0", State: PipelineDone},
	}}}})
	if !app.Exists("label:Failed, maild. 0.12.0. exit status 1") {
		t.Error("the failed row is not in the accessibility tree with its state, title, detail and error")
	}
	if !app.Exists("label:Done, web. 0.12.0") {
		t.Error("a done row is not in the accessibility tree with its state, title and detail")
	}
}

// TestPipelineShowsTheFailedStepsError checks a failed step's error text, with
// the detail too when the caller supplies both.
func TestPipelineShowsTheFailedStepsError(t *testing.T) {
	app := pipelineOf(t, Pipeline{Stages: []PipelineStage{{Title: "Packages", Steps: []PipelineStep{
		{Title: "maild", Detail: "0.12.0", Error: "exit status 1", State: PipelineFailed},
	}}}})
	if !app.Exists("id:pipeline-step >> text:exit status 1") || !app.Exists("id:pipeline-step >> text:0.12.0") {
		t.Error("the failed step does not show its error and detail")
	}
}

// TestPipelineHidesAStaleError checks that an error left behind on a step that
// moved on is neither drawn nor read, since the state says it is not failed.
func TestPipelineHidesAStaleError(t *testing.T) {
	for _, state := range []PipelineState{PipelineDone, PipelineRunning, PipelineQueued} {
		t.Run(state.Words(), func(t *testing.T) {
			app := pipelineOf(t, Pipeline{Stages: []PipelineStage{{Title: "Packages", Steps: []PipelineStep{
				{Title: "maild", Error: "exit status 1", State: state},
			}}}})
			if app.Exists("id:pipeline-error") || app.Exists("id:pipeline-step >> text:exit status 1") {
				t.Error("a step that is not failed shows its stale error")
			}
			if app.Exists("label:" + state.Words() + ", maild. exit status 1") {
				t.Error("a step that is not failed reads its stale error")
			}
			if !app.Exists("label:" + state.Words() + ", maild") {
				t.Errorf("the row is not read as %q", state.Words()+", maild")
			}
		})
	}
}

// hiddenBelow reports whether v has an ElementsHidden ancestor under root, so
// assistive technology does not reach it on a backend without grouping.
func hiddenBelow(v, root *nsgotest.View) bool {
	for p := v.Parent; p != nil && p != root; p = p.Parent {
		if p.Props.ElementsHidden {
			return true
		}
	}
	return false
}

// withinView reports whether v sits inside ancestor.
func withinView(v, ancestor *nsgotest.View) bool {
	for p := v.Parent; p != nil; p = p.Parent {
		if p == ancestor {
			return true
		}
	}
	return false
}

func TestPipelineStepsAreOneElementEach(t *testing.T) {
	half := float32(0.5)
	app := pipelineOf(t, Pipeline{Progress: &half, Stages: []PipelineStage{{Title: "Packages", Steps: []PipelineStep{
		{Title: "web", Detail: "0.12.0", State: PipelineRunning},
		{Title: "maild", Detail: "0.12.0", Error: "exit status 1", State: PipelineFailed},
	}}}})

	for _, tc := range []struct {
		name    string
		visible []string
	}{
		{"Running, web. 0.12.0", []string{"text:Running", "text:web", "text:0.12.0", "id:pipeline-spinner"}},
		{"Failed, maild. 0.12.0. exit status 1", []string{"text:Failed", "text:maild", "text:0.12.0", "text:exit status 1"}},
	} {
		step := app.Find("label:" + tc.name)
		if step.Props.Accessible != core.AccessibleYes {
			t.Errorf("%s is not one accessible element: %v", tc.name, step.Props.Accessible)
		}
		// Everything the step draws sits under an ElementsHidden ancestor:
		// GTK honours that and has no grouping, so this is what keeps the
		// parts from being read after the step's own name.
		for _, visible := range tc.visible {
			found := app.Query("label:" + tc.name + " >> " + visible)
			if len(found) == 0 {
				t.Errorf("%s is not inside %s", visible, tc.name)
				continue
			}
			for _, v := range found {
				if !hiddenBelow(v, step) {
					t.Errorf("%s in %s is reachable: no ElementsHidden ancestor below the step", visible, tc.name)
				}
			}
		}
	}
	// No second element is named after a part alone: a list row's own label
	// used to repeat it.
	for _, name := range []string{"Running", "web", "Failed", "maild", "0.12.0", "exit status 1"} {
		if n := len(app.Query("label:" + name)); n != 0 {
			t.Errorf("%d elements are named %q alone, want the step to own its name", n, name)
		}
	}
	// The run's bar is outside every step and still named for a reader.
	// The steps' drawn parts sit under an ElementsHidden ancestor on
	// purpose, so only the step's own name is read; the bar is the
	// opposite: a named element a reader reaches on its own, so nothing
	// above it may hide it.
	outside := 0
	for _, bar := range app.Query("role:progressbar") {
		if withinView(bar, app.Find("label:Running, web. 0.12.0")) || withinView(bar, app.Find("label:Failed, maild. 0.12.0. exit status 1")) {
			continue
		}
		outside++
		if bar.Props.Label != "Overall progress" || bar.Props.TestID != "pipeline-progress" || bar.Props.ElementsHidden {
			t.Errorf("the bar outside the steps is %q (id %q, hidden %v), want the run's named progress",
				bar.Props.Label, bar.Props.TestID, bar.Props.ElementsHidden)
		}
		// The bar's own flag is not enough: a hidden ancestor would hide
		// it too, so walk its whole parent chain, up to and including the
		// app's root, the last view with no parent.
		for p := bar.Parent; p != nil; p = p.Parent {
			if p.Props.ElementsHidden {
				t.Errorf("the overall progress bar sits under a hidden ancestor (kind %v, id %q), so a reader cannot reach it",
					p.Kind, p.Props.TestID)
			}
		}
	}
	if outside != 1 {
		t.Errorf("%d bars outside the steps, want the run's one", outside)
	}
	if !app.Exists("role:group Packages >> label:Running, web. 0.12.0") {
		t.Error("the step is not inside the named stage group")
	}
}

// TestPipelineOverallProgressIsOptional checks the bar: none when no fraction
// is given, a named native one at half for 0.5, and a bar at its start for an
// explicit zero, which is not the same as absent.
func TestPipelineOverallProgressIsOptional(t *testing.T) {
	pipeline := func(p *float32) *nsgotest.App {
		return pipelineOf(t, Pipeline{Progress: p, Stages: []PipelineStage{{Title: "Packages", Steps: []PipelineStep{
			{Title: "maild", State: PipelineRunning},
		}}}})
	}
	if app := pipeline(nil); app.Exists("id:pipeline-progress") {
		t.Error("a pipeline without a fraction shows a bar")
	}
	half := float32(0.5)
	app := pipeline(&half)
	bar := app.Find("id:pipeline-progress")
	if bar.Props.Role != core.RoleProgressBar || bar.Props.Label != "Overall progress" {
		t.Fatalf("the bar is not a named native progress: role %v, label %q", bar.Props.Role, bar.Props.Label)
	}
	if got := bar.Props.Value.Now; got != 50 {
		t.Errorf("the bar is at %v, want 50", got)
	}
	zero := float32(0)
	if app := pipeline(&zero); !app.Exists("id:pipeline-progress") {
		t.Error("an explicit zero shows no bar, which is not the same as absent")
	}
	over := float32(2)
	if app := pipeline(&over); app.Find("id:pipeline-progress").Props.Value.Now != 100 {
		t.Error("a fraction over 1 is not clamped to 100")
	}
	under := float32(-0.5)
	if app := pipeline(&under); app.Find("id:pipeline-progress").Props.Value.Now != 0 {
		t.Error("a fraction under 0 is not clamped to 0")
	}
}

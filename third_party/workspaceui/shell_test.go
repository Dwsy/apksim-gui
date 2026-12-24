package workspaceui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func testShell(widths PaneWidths, navigated *[]string) func(*core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		selected := core.NewSignal(cx, "inbox")
		return Shell{
			Brand: "Example",
			Sections: func() []ui.SidebarSection {
				return []ui.SidebarSection{{Title: "Places", Items: []ui.SidebarItem{
					{ID: "inbox", Text: "Inbox"}, {ID: "archive", Text: "Archive"},
				}}}
			},
			Selected: selected.Get,
			Navigate: func(id string) { selected.Set(id); *navigated = append(*navigated, id) },
			Header:   []core.Node{core.Text{ContentFunc: selected.Get, TestID: "title"}},
			Content:  []core.Node{core.Text{Content: "Body", TestID: "body"}},
			Widths:   widths,
		}
	}
}

// TestShellKeepsItsNavigationWidth pins the widths apps save and restore:
// the default, a saved width, and the clamp of a saved width out of range.
func TestShellKeepsItsNavigationWidth(t *testing.T) {
	for _, tc := range []struct {
		name  string
		saved core.Points
		want  core.Points
	}{
		{"default", 0, 246},
		{"saved", 260, 260},
		{"too narrow", 40, 180},
		{"too wide", 900, 420},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var navigated []string
			app := nsgotest.Start(t, testShell(PaneWidths{Navigation: tc.saved}, &navigated), nsgotest.Size(1200, 800))
			if got := app.Find("sidebar-panel").Frame.Size.Width; got != tc.want {
				t.Errorf("navigation width = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestShellNavigates checks that a wide shell shows the navigation beside
// the content and reports the chosen destination.
func TestShellNavigates(t *testing.T) {
	var navigated []string
	app := nsgotest.Start(t, testShell(PaneWidths{}, &navigated), nsgotest.Size(1200, 800))
	app.Find("body")
	app.Press("sidebar-panel >> text:Archive")
	if len(navigated) != 1 || navigated[0] != "archive" {
		t.Fatalf("navigated %q, want archive", navigated)
	}
	if got := app.Find("title").Text; got != "archive" {
		t.Fatalf("the header shows %q, want the chosen destination", got)
	}
}

// TestCompactShellPaintsItsGround holds the one-pane layout to the theme's
// ground and text color in both appearances. Without a ground of its own a
// dark appearance drew its light text on the window's white.
func TestCompactShellPaintsItsGround(t *testing.T) {
	for _, tc := range []struct {
		name       string
		appearance core.Appearance
		look       look
	}{{"dark", core.AppearanceDark, frostyard}, {"light", core.AppearanceLight, frostyardLight}} {
		t.Run(tc.name, func(t *testing.T) {
			var navigated []string
			shell := testShell(PaneWidths{}, &navigated)
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				if err := Apply(cx); err != nil {
					t.Errorf("Apply: %v", err)
				}
				cx.SetAppearance(tc.appearance)
				return shell(cx)
			}, nsgotest.Size(600, 800))
			style := app.Find("compact-shell").Style
			if style.Background != tc.look.background {
				t.Errorf("the compact shell's ground is %#08x, want %#08x", uint32(style.Background), uint32(tc.look.background))
			}
			if got := app.Find("body").TextStyle.Color; got != tc.look.text {
				t.Errorf("a text in the compact shell is %#08x, want %#08x", uint32(got), uint32(tc.look.text))
			}
		})
	}
}

// TestShellNamesTheAppWhereNoTitleBarDoes checks the brand at the head of
// the navigation. A headless window has no system title bar; a Linux
// desktop window has one, and the shell leaves the name to it, which only a
// run on that target shows.
func TestShellNamesTheAppWhereNoTitleBarDoes(t *testing.T) {
	var navigated []string
	app := nsgotest.Start(t, testShell(PaneWidths{}, &navigated), nsgotest.Size(1200, 800))
	if !app.Exists("sidebar-panel >> text:Example") {
		t.Error("the navigation's head does not name the app in a window with no system title bar")
	}
}

// TestCompactShellClosesNavigationAfterAChoice checks the narrow layout:
// the content alone, the navigation on its button, and the content again
// once a destination is chosen.
func TestCompactShellClosesNavigationAfterAChoice(t *testing.T) {
	var navigated []string
	app := nsgotest.Start(t, testShell(PaneWidths{}, &navigated), nsgotest.Size(600, 800))
	app.Find("body")
	if app.Exists("text:Archive") {
		t.Fatal("a compact shell shows its navigation before its button is pressed")
	}
	app.Press("role:button Navigation")
	app.Press("text:Archive")
	if len(navigated) != 1 || navigated[0] != "archive" {
		t.Fatalf("navigated %q, want archive", navigated)
	}
	app.Find("body")
	if app.Exists("text:Archive") {
		t.Fatal("the navigation stays open after a choice")
	}
}

// awayAction is the button that takes the shell away, for a fixture given a
// signal; without one there is no button, so no nil signal can be set.
func awayAction(shown *core.Signal[bool]) []core.Node {
	if shown == nil {
		return nil
	}
	return []core.Node{ui.Button{Label: "Away", OnPress: func() { shown.Set(false) }}}
}

// widthSavingShell is a shell that keeps the widths it reports and, when
// asked, makes room for both rails and can be taken away.
func widthSavingShell(widths PaneWidths, saves *[]PaneWidths, shown *core.Signal[bool]) func(*core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		return core.Dynamic(func(*core.Scope) core.Node {
			if shown != nil && !shown.Get() {
				return core.Text{Content: "away", TestID: "away"}
			}
			return Shell{
				Brand: "App",
				Sections: func() []ui.SidebarSection {
					return []ui.SidebarSection{{Title: "Places", Items: []ui.SidebarItem{{ID: "inbox", Text: "Inbox"}}}}
				},
				Selected: func() string { return "inbox" },
				Navigate: func(string) {},
				Content:  []core.Node{core.Text{Content: "Body", TestID: "body"}},
				Actions:  awayAction(shown),
				Widths:   widths,
				OnWidthsChange: func(w PaneWidths) {
					*saves = append(*saves, w)
				},
				Inspector: &Inspector{Title: "Details", Open: true, Content: func(*core.Scope) core.Node {
					return core.Text{Content: "inspector content", TestID: "inspector"}
				}},
				Auxiliary: &Inspector{Title: "Related", Content: func(*core.Scope) core.Node {
					return core.Text{Content: "aux content", TestID: "aux"}
				}},
			}
		})
	}
}

// TestShellRestoresTheInspectorWidth pins the right panel's default and its
// clamp of a saved width: 300 by default, at least 240, at most 420.
func TestShellRestoresTheInspectorWidth(t *testing.T) {
	for _, tc := range []struct {
		name  string
		saved core.Points
		want  core.Points
	}{
		{"default", 0, 300},
		{"nonpositive", -5, 300},
		{"too narrow", 100, 240},
		{"saved", 260, 260},
		{"too wide", 900, 420},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var saves []PaneWidths
			app := nsgotest.Start(t, widthSavingShell(PaneWidths{Inspector: tc.saved}, &saves, nil), nsgotest.Size(1600, 900))
			if got := app.Find("id:inspector").Bounds().Size.Width; got != tc.want {
				t.Errorf("inspector width = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestShellRestoresTheAuxiliaryWidth pins the auxiliary panel's default and
// its clamp of a saved width: 510 by default, at least 340.
func TestShellRestoresTheAuxiliaryWidth(t *testing.T) {
	for _, tc := range []struct {
		name  string
		saved core.Points
		want  core.Points
	}{
		{"default", 0, 510},
		{"nonpositive", -5, 510},
		{"too narrow", 100, 340},
		{"saved", 400, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var saves []PaneWidths
			app := nsgotest.Start(t, widthSavingShell(PaneWidths{Auxiliary: tc.saved}, &saves, nil), nsgotest.Size(1600, 900))
			app.Press("label:Related")
			app.Settle()
			if got := app.Find("id:aux").Bounds().Size.Width; got != tc.want {
				t.Errorf("auxiliary width = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestShellClampsEachPaneAtItsLimits drags every resize control past its range
// in a window with room for it: the navigation stops at 180 and 420, the
// right panel at 240 and 420, and the auxiliary panel at 340 and 900.
func TestShellClampsEachPaneAtItsLimits(t *testing.T) {
	var saves []PaneWidths
	app := nsgotest.Start(t, widthSavingShell(PaneWidths{}, &saves, nil), nsgotest.Size(2400, 1000))
	app.WaitFor("id:inspector", 3*time.Second)
	app.Press("label:Related")
	app.Settle()

	navWidth := func() core.Points { return app.Find("sidebar-panel").Frame.Size.Width }
	inspectorWidth := func() core.Points { return app.Find("id:inspector").Bounds().Size.Width }
	auxWidth := func() core.Points { return app.Find("id:aux").Bounds().Size.Width }

	for _, step := range []struct {
		name   string
		handle string
		drag   core.Points
		width  func() core.Points
		want   core.Points
	}{
		{"navigation at its widest", "label:Resize navigation", 900, navWidth, 420},
		{"navigation at its narrowest", "label:Resize navigation", -900, navWidth, 180},
		{"right panel at its widest", "label:Resize right panel", -900, inspectorWidth, 420},
		{"right panel at its narrowest", "label:Resize right panel", 900, inspectorWidth, 240},
		{"auxiliary at its widest", "label:Resize Related", -900, auxWidth, 900},
		{"auxiliary at its narrowest", "label:Resize Related", 900, auxWidth, 340},
	} {
		t.Run(step.name, func(t *testing.T) {
			app.Drag(step.handle, core.Point{X: step.drag})
			app.Settle()
			if got := step.width(); got != step.want {
				t.Errorf("%s: width = %v, want %v", step.name, got, step.want)
			}
		})
	}
}

// TestShellSavesEveryPaneAfterOneDrag pins the saved snapshot: one save after
// a drag, 200 ms later, naming all three panes' widths.
func TestShellSavesEveryPaneAfterOneDrag(t *testing.T) {
	var saves []PaneWidths
	app := nsgotest.Start(t, widthSavingShell(PaneWidths{}, &saves, nil), nsgotest.Size(1600, 900))
	app.WaitFor("id:inspector", 3*time.Second)

	app.Drag("label:Resize navigation", core.Point{X: 40})
	app.Settle()
	app.Advance(200 * time.Millisecond)

	want := PaneWidths{Navigation: 286, Inspector: 300, Auxiliary: 510}
	if len(saves) != 1 || saves[0] != want {
		t.Errorf("saved %v, want one snapshot %+v", saves, want)
	}
}

// TestShellSavesAtTheTwoHundredMillisecondBoundary pins the debounce boundary
// on the app's own clock: the step arms the timer as it reports the width, so
// 199 ms later nothing is saved and the next millisecond saves once.
func TestShellSavesAtTheTwoHundredMillisecondBoundary(t *testing.T) {
	var saves []PaneWidths
	app := nsgotest.Start(t, widthSavingShell(PaneWidths{}, &saves, nil), nsgotest.Size(1600, 900))
	app.WaitFor("id:inspector", 3*time.Second)

	app.AccessibilityAction("label:Resize right panel", core.ActionDecrement)
	app.Settle()
	app.Advance(199 * time.Millisecond)
	if len(saves) != 0 {
		t.Fatalf("saved %v before the 200 ms boundary", saves)
	}
	app.Advance(1 * time.Millisecond)
	want := PaneWidths{Navigation: 246, Inspector: 310, Auxiliary: 510}
	if len(saves) != 1 || saves[0] != want {
		t.Errorf("saved %v, want one snapshot %+v at the boundary", saves, want)
	}
}

// TestShellHoldsOneSaveAcrossSamePaneSteps pins one debounce for one pane: two
// assistive steps on the right panel's handle, 100 ms apart, make one save at
// 200 ms after the second step, and the first step's own deadline saves
// nothing.
func TestShellHoldsOneSaveAcrossSamePaneSteps(t *testing.T) {
	var saves []PaneWidths
	app := nsgotest.Start(t, widthSavingShell(PaneWidths{}, &saves, nil), nsgotest.Size(1600, 900))
	app.WaitFor("id:inspector", 3*time.Second)

	// A screen reader's step is a drag of 10 points: the right panel goes
	// 300 -> 310 -> 320.
	app.AccessibilityAction("label:Resize right panel", core.ActionDecrement)
	app.Settle()
	app.Advance(100 * time.Millisecond)
	app.AccessibilityAction("label:Resize right panel", core.ActionDecrement)
	app.Settle()

	// 200 ms after the first step, which is 100 ms after the second: the
	// first step's own deadline has come, and the moved one has not.
	app.Advance(100 * time.Millisecond)
	if len(saves) != 0 {
		t.Fatalf("saved %v at the first step's deadline, want nothing while the second step's deadline stands", saves)
	}
	// Just before the second step's deadline, still nothing.
	app.Advance(99 * time.Millisecond)
	if len(saves) != 0 {
		t.Fatalf("saved %v 1 ms before the second step's deadline", saves)
	}

	app.Advance(1 * time.Millisecond)
	want := PaneWidths{Navigation: 246, Inspector: 320, Auxiliary: 510}
	if len(saves) != 1 || saves[0] != want {
		t.Errorf("saved %v, want one snapshot %+v 200 ms after the second step", saves, want)
	}
}

// TestShellFlushesAPendingSaveWhenItGoesAway pins the unmount flush: a drag
// whose 200 ms has not passed is saved when the shell is taken away.
func TestShellFlushesAPendingSaveWhenItGoesAway(t *testing.T) {
	var saves []PaneWidths
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return widthSavingShell(PaneWidths{}, &saves, core.NewSignal(cx, true))(cx)
	}, nsgotest.Size(1600, 900))
	app.WaitFor("id:inspector", 3*time.Second)

	app.Drag("label:Resize right panel", core.Point{X: -15})
	app.Settle()
	app.Press("label:Away")
	app.Settle()

	want := PaneWidths{Navigation: 246, Inspector: 315, Auxiliary: 510}
	if len(saves) != 1 || saves[0] != want {
		t.Errorf("saved %v, want the pending %+v flushed as the shell goes away", saves, want)
	}
}

// TestShellSavesNothingForTheWidthItHas pins that a drag which leaves a pane
// at its width saves nothing.
func TestShellSavesNothingForTheWidthItHas(t *testing.T) {
	var saves []PaneWidths
	app := nsgotest.Start(t, widthSavingShell(PaneWidths{}, &saves, nil), nsgotest.Size(1600, 900))
	app.WaitFor("id:inspector", 3*time.Second)

	app.Drag("label:Resize right panel")
	app.Settle()
	app.Advance(200 * time.Millisecond)

	if len(saves) != 0 {
		t.Errorf("saved %v, want nothing for a drag that changed no width", saves)
	}
}

// TestShellReportsTheClampedSavedWidth pins that an out-of-range saved width
// is the pane's range that is kept, not the saved number: a later drag reports
// the clamped value.
func TestShellReportsTheClampedSavedWidth(t *testing.T) {
	for _, tc := range []struct {
		name  string
		saved core.Points
		want  core.Points
	}{
		{"too narrow", 100, 240},
		{"too wide", 900, 420},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var saves []PaneWidths
			app := nsgotest.Start(t, widthSavingShell(PaneWidths{Inspector: tc.saved}, &saves, nil), nsgotest.Size(1600, 900))
			app.WaitFor("id:inspector", 3*time.Second)

			app.Drag("label:Resize navigation", core.Point{X: 40})
			app.Settle()
			app.Advance(200 * time.Millisecond)

			if len(saves) != 1 || saves[0].Inspector != tc.want {
				t.Errorf("saved %v, want the inspector width %v", saves, tc.want)
			}
		})
	}
}

// TestShellRestoresADefaultNavigationForANonpositiveWidth pins the saved
// navigation width's fallback: a zero or negative value restores the default.
func TestShellRestoresADefaultNavigationForANonpositiveWidth(t *testing.T) {
	for _, saved := range []core.Points{0, -5} {
		var navigated []string
		app := nsgotest.Start(t, testShell(PaneWidths{Navigation: saved}, &navigated), nsgotest.Size(1200, 800))
		if got := app.Find("sidebar-panel").Frame.Size.Width; got != 246 {
			t.Errorf("navigation width for a saved %v = %v, want the default 246", saved, got)
		}
	}
}

// TestShellHoldsOneSaveAcrossPanes pins one debounce for both panes: an
// assistive step moves the navigation, 100 ms later another moves the right
// panel, and the first change's own 200 ms passes without a save. One snapshot
// arrives 200 ms after the second step, holding both new widths. A timer for
// each pane would save twice instead.
func TestShellHoldsOneSaveAcrossPanes(t *testing.T) {
	var saves []PaneWidths
	app := nsgotest.Start(t, widthSavingShell(PaneWidths{}, &saves, nil), nsgotest.Size(1600, 900))
	app.WaitFor("id:inspector", 3*time.Second)

	// A screen reader's step is a drag of 10 points: the navigation widens to
	// 256 and the right panel to 310.
	app.AccessibilityAction("label:Resize navigation", core.ActionIncrement)
	app.Settle()
	app.Advance(100 * time.Millisecond)
	app.AccessibilityAction("label:Resize right panel", core.ActionDecrement)
	app.Settle()

	// 200 ms after the first step, which is 100 ms after the second: the
	// first step's own deadline has come, and the moved one has not.
	app.Advance(100 * time.Millisecond)
	if len(saves) != 0 {
		t.Fatalf("saved %v at the first step's deadline, want nothing while the second step's deadline stands", saves)
	}

	app.Advance(100 * time.Millisecond)
	want := PaneWidths{Navigation: 256, Inspector: 310, Auxiliary: 510}
	if len(saves) != 1 || saves[0] != want {
		t.Errorf("saved %v, want one snapshot %+v 200 ms after the second step", saves, want)
	}
}

// TestShellClampsASavedAuxiliaryWidth pins the auxiliary panel's greatest
// width for a saved value beyond it: the save reports the limit, not the saved
// number, while the panel's own laid-out width depends on the window.
func TestShellClampsASavedAuxiliaryWidth(t *testing.T) {
	var saves []PaneWidths
	app := nsgotest.Start(t, widthSavingShell(PaneWidths{Auxiliary: 2000}, &saves, nil), nsgotest.Size(1600, 900))
	app.WaitFor("id:inspector", 3*time.Second)

	app.Drag("label:Resize navigation", core.Point{X: 40})
	app.Settle()
	app.Advance(200 * time.Millisecond)

	want := PaneWidths{Navigation: 286, Inspector: 300, Auxiliary: 900}
	if len(saves) != 1 || saves[0] != want {
		t.Errorf("saved %v, want the auxiliary width clamped to %v", saves, want)
	}
}

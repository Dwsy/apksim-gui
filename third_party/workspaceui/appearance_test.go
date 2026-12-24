package workspaceui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

// TestAppearanceChoiceLabelStylesAcrossSwitches holds the tabs' real styles
// through light -> dark -> light: the unselected label is the kit's light
// alpha in the light appearance and NSGo's 0.6 in the dark one, the selected
// label keeps NSGo's full text colour, and OnChange hears each press. A
// stable view ID shows the tested tab was not remounted; the test asserts the
// selection and the callbacks, and measures no focus.
func TestAppearanceChoiceLabelStylesAcrossSwitches(t *testing.T) {
	var changes []core.Appearance
	var textColor core.Color
	var dark bool
	started := false
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		if err := Apply(cx); err != nil {
			t.Errorf("Apply: %v", err)
		}
		// The app starts light, as an app sets its saved choice; a later render
		// must not reset the appearance the person chose.
		if !started {
			started = true
			cx.SetAppearance(core.AppearanceLight)
		}
		chosen := core.NewSignal(cx, core.AppearanceSystem)
		return Frame(
			AppearanceChoice{Value: chosen.Get, OnChange: func(a core.Appearance) {
				chosen.Set(a)
				changes = append(changes, a)
			}},
			core.Dynamic(func(cx *core.Scope) core.Node {
				// The appearance shown and its text colour, read each render.
				textColor, dark = ui.ColorsOf(cx).Text(), cx.Dark()
				return core.Text{TestID: "probe", Content: "probe"}
			}),
		)
	}, nsgotest.Size(700, 300))

	// A view under the tabs reports the colors of the appearance shown.
	app.Find("role:tab System")
	tab := func(name string) *nsgotest.View { return app.Find("role:tab " + name) }
	labelColor := func(name string) core.Color {
		t.Helper()
		for _, v := range tab(name).Children {
			if v.Text == name {
				return v.TextStyle.Color
			}
		}
		t.Fatalf("the %s tab has no label text", name)
		return 0
	}

	lightAlpha := func(text core.Color) core.Color { return ui.Alpha(text, appearanceLabelAlphaLight) }
	darkAlpha := func(text core.Color) core.Color { return ui.Alpha(text, 0.6) }

	// wantNames are the tabs that must show the alpha; the chosen one must show
	// NSGo's full text colour.
	check := func(when string, alpha func(core.Color) core.Color, chosenTab, label string) {
		t.Helper()
		if got, want := labelColor(chosenTab), textColor; got != want {
			t.Errorf("%s: the chosen %s label is %#08x, want NSGo's text colour %#08x", when, chosenTab, uint32(got), uint32(want))
		}
		if got, want := labelColor(label), alpha(textColor); got != want {
			t.Errorf("%s: the unselected %s label is %#08x, want %#08x", when, label, uint32(got), uint32(want))
		}
	}

	app.Find("id:probe")
	lightID := tab("Light").ID
	if dark {
		t.Fatal("the app starts light")
	}
	check("light", lightAlpha, "System", "Light")

	app.Press("role:tab Dark")
	app.Settle()
	app.Advance(time.Millisecond)
	if !dark {
		t.Fatal("pressing Dark did not show the dark appearance")
	}
	if !tab("Dark").Props.Selected {
		t.Errorf("after pressing Dark it is not the selected tab")
	}
	// A stable view ID across the switch shows the tested tab was not
	// remounted. The test asserts the selection and the callbacks; it measures
	// no focus.
	if got := tab("Light").ID; got != lightID {
		t.Errorf("the Light tab was rebuilt by the appearance switch (%v, was %v)", got, lightID)
	}
	check("dark", darkAlpha, "Dark", "System")
	if got, want := labelColor("Light"), darkAlpha(textColor); got != want {
		t.Errorf("dark: the other unselected Light label is %#08x, want %#08x", uint32(got), uint32(want))
	}

	app.Press("role:tab Light")
	app.Settle()
	app.Advance(time.Millisecond)
	if dark {
		t.Fatal("pressing Light did not show the light appearance")
	}
	if !tab("Light").Props.Selected {
		t.Errorf("after pressing Light it is not the selected tab")
	}
	check("light again", lightAlpha, "Light", "System")

	if len(changes) != 2 || changes[0] != core.AppearanceDark || changes[1] != core.AppearanceLight {
		t.Errorf("OnChange heard %v, want [Dark Light]", changes)
	}
}

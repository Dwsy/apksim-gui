package workspaceui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// AppearanceChoice is the setting that shows an app light, dark or as the
// system does: a segmented control of the three. A press shows the choice
// at once (Scope.SetAppearance) and then calls OnChange, where the app
// saves it. At its start an app sets a saved choice itself, with
// SetAppearance, after Apply.
//
// The light appearance gives the unselected label the kit's alpha
// (appearanceLabelAlphaLight) instead of NSGo's 0.6: at 0.6 the rendered label
// measured 3.70 to 4.17:1 on the segmented track, under WCAG AA's 4.5:1 for
// this text (frostui#93). The dark appearance keeps NSGo's 0.6, whose track is
// dark enough already.
type AppearanceChoice struct {
	// Value is the appearance chosen; nil is the system's.
	Value    func() core.Appearance
	OnChange func(core.Appearance)
}

// appearanceLabelAlphaLight is the unselected label's opacity in the light
// appearance; see AppearanceChoice.
const appearanceLabelAlphaLight = 0.72

func (a AppearanceChoice) Render(cx *core.Scope) core.Node {
	chosen := func() core.Appearance {
		if a.Value == nil {
			return core.AppearanceSystem
		}
		return a.Value()
	}
	// Each label colours itself, so the colour follows the appearance shown and
	// the tab that is chosen: the selected label keeps NSGo's full text colour,
	// an unselected one takes the kit's light alpha or NSGo's 0.6 in the dark
	// appearance. A TabStyle cannot do this: it is a static style, so it keeps
	// the colour of the appearance it was built in after a switch.
	option := func(value core.Appearance, label string) ui.Option[core.Appearance] {
		return ui.Option[core.Appearance]{Value: value, Label: label, Content: core.Dynamic(func(cx *core.Scope) core.Node {
			return core.Text{Content: label, MaxLines: 1, StyleFunc: func() core.Style {
				text := ui.ColorsOf(cx).Text()
				if chosen() == value {
					return core.Style{Color: text}
				}
				alpha := float32(0.6)
				if !cx.Dark() {
					alpha = appearanceLabelAlphaLight
				}
				return core.Style{Color: ui.Alpha(text, alpha)}
			}}
		})}
	}
	return ui.Tabs[core.Appearance]{
		Variant: ui.TabsSegmented, Label: "Appearance",
		Options: []ui.Option[core.Appearance]{
			option(core.AppearanceSystem, "System"),
			option(core.AppearanceLight, "Light"),
			option(core.AppearanceDark, "Dark"),
		},
		Value: chosen,
		OnChange: func(chosen core.Appearance) {
			cx.SetAppearance(chosen)
			if a.OnChange != nil {
				a.OnChange(chosen)
			}
		},
	}
}

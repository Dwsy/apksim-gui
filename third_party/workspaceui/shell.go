// Package workspaceui composes NSGo's themed controls into a reusable workspace.
// Applications supply destinations, content and actions. All colors follow the current theme.
package workspaceui

import (
	"runtime"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// dockedWidth is the least width of a window that shows the right panel
// beside the content; a narrower one shows it in the content's place.
const dockedWidth core.Points = 1000

// Shell shows a resizable navigation sidebar and a content pane. On compact
// windows the navigation can take the full width and closes after a selection.
type Shell struct {
	Brand                                                  string
	Header, Actions, SidebarHeader, SidebarFooter, Content []core.Node
	Sections                                               func() []ui.SidebarSection
	Selected                                               func() string
	Navigate                                               func(string)
	// Disclose handles branch rows without navigating away or closing the compact rail.
	Disclose       func(id string) bool
	Inspector      *Inspector
	Auxiliary      *Inspector
	Widths         PaneWidths
	OnWidthsChange func(PaneWidths)
}

// Inspector supplies contextual content for the shell's optional right panel.
// Available controls which destinations offer it. Content is built on demand.
type Inspector struct {
	Icon      func() *core.SVG
	Title     string
	Available func() bool
	Content   func(*core.Scope) core.Node
	// Open is whether the panel shows as the shell opens, in a window
	// wide enough to dock it. OnOpenChange hears a person open and close
	// it with its button: an app keeps the panel's state with them. What
	// the shell closes by itself is not told: a panel no longer
	// available, or one the auxiliary panel takes the room of.
	Open         bool
	OnOpenChange func(bool)
}

type PaneWidths struct{ Navigation, Inspector, Auxiliary core.Points }

// paneLimits are one pane's default width and the range it resizes within.
// The same three numbers serve the width restored from the app's saved value
// and the control's own default and limits, so they cannot drift apart.
type paneLimits struct{ defaultWidth, min, max core.Points }

var (
	navigationLimits = paneLimits{defaultWidth: 246, min: 180, max: 420}
	inspectorLimits  = paneLimits{defaultWidth: 300, min: 240, max: 420}
	auxiliaryLimits  = paneLimits{defaultWidth: 510, min: 340, max: 900}
)

// width restores a saved width: the pane's default when none is kept, and the
// nearest end of its range otherwise.
func (l paneLimits) width(saved core.Points) core.Points {
	if saved <= 0 {
		return l.defaultWidth
	}
	return min(l.max, max(l.min, saved))
}

func (s Shell) Render(cx *core.Scope) core.Node {
	compact := core.NewMemo(cx, func() bool { return cx.Env().Window().Width < 720 }).Get
	open := core.NewSignal(cx, !compact())
	cx.Effect(func() { open.Set(!compact()) })
	width := core.NewSignal(cx, navigationLimits.width(s.Widths.Navigation))
	rightWidth := core.NewSignal(cx, inspectorLimits.width(s.Widths.Inspector))
	auxWidth := core.NewSignal(cx, auxiliaryLimits.width(s.Widths.Auxiliary))
	var cancel func() bool
	save := func() {
		cancel = nil
		if s.OnWidthsChange != nil {
			s.OnWidthsChange(PaneWidths{Navigation: width.GetUntracked(), Inspector: rightWidth.GetUntracked(), Auxiliary: auxWidth.GetUntracked()})
		}
	}
	resize := func(signal *core.Signal[core.Points]) func(core.Points) {
		return func(w core.Points) {
			if w == signal.GetUntracked() {
				return
			}
			signal.Set(w)
			if s.OnWidthsChange == nil {
				return
			}
			if cancel != nil {
				cancel()
			}
			cancel = cx.AfterFunc(200*time.Millisecond, save)
		}
	}
	cx.Cleanup(func() {
		if cancel != nil {
			cancel()
			save()
		}
	})
	auxOpen := core.NewSignal(cx, false)
	// A panel kept open opens only where it docks: in a narrower window
	// it would open over the content.
	rightOpen := core.NewSignal(cx, s.Inspector != nil && s.Inspector.Open && cx.Env().Window().Width >= dockedWidth)
	available := core.NewMemo(cx, func() bool { return s.Inspector != nil && (s.Inspector.Available == nil || s.Inspector.Available()) })
	sideBySide := core.NewMemo(cx, func() bool { return cx.Env().Window().Width >= dockedWidth })
	bothRails := core.NewMemo(cx, func() bool { return cx.Env().Window().Width >= 1550 })
	// When the window gets too narrow for both inspectors, keep the file
	// preview open beside its conversation.
	cx.Effect(func() {
		if !bothRails.Get() && rightOpen.Get() && auxOpen.Get() {
			rightOpen.Set(false)
		}
	})
	var lastDestination string
	cx.Effect(func() {
		destination := ""
		if s.Selected != nil {
			destination = s.Selected()
		}
		// Opening a related session from a full-width inspector should show
		// its conversation. A docked inspector can follow the selection.
		if !available.Get() || (destination != lastDestination && !sideBySide.GetUntracked()) {
			rightOpen.Set(false)
			auxOpen.Set(false)
		}
		lastDestination = destination
	})
	cx.OnBackPress(func() bool {
		if auxOpen.Get() {
			auxOpen.Set(false)
			return true
		}
		if !rightOpen.Get() {
			return false
		}
		rightOpen.Set(false)
		return true
	})
	// Keep the conversation, draft, and scroll position when a narrow window
	// displays the inspector in the space normally occupied by the content.
	center := core.NewHolder(cx, func(*core.Scope) core.Node { return core.View{Style: ui.FillRest, Children: s.Content} })
	nav := ui.Sidebar{SectionsFunc: s.Sections, Selected: s.Selected, OnSelect: func(id string) {
		if s.Disclose != nil && s.Disclose(id) {
			return
		}
		s.Navigate(id)
		if compact() {
			open.Set(false)
		}
	}}
	return core.Dynamic(func(*core.Scope) core.Node {
		actions := s.Actions
		content := center.Place()
		hasPanel := available.Get()
		docked := hasPanel && sideBySide.Get()
		setDetails := func(open bool) {
			if open && !bothRails.GetUntracked() {
				auxOpen.Set(false)
			}
			if open != rightOpen.GetUntracked() && s.Inspector != nil && s.Inspector.OnOpenChange != nil {
				s.Inspector.OnOpenChange(open)
			}
			rightOpen.Set(open)
		}
		if hasPanel && s.Auxiliary != nil && (s.Auxiliary.Available == nil || s.Auxiliary.Available()) {
			aux := s.Auxiliary
			actions = append(append([]core.Node{}, actions...), ui.IconButton{Label: aux.Title, Icon: aux.Icon, Selected: auxOpen.Get, Tint: func() core.Color {
				colors := ui.ColorsOf(cx)
				if auxOpen.Get() {
					return colors.Accent()
				}
				return colors.Text()
			}, OnPress: func() {
				if compact() {
					open.Set(false)
				}
				if !bothRails.GetUntracked() {
					rightOpen.Set(false)
				}
				auxOpen.Set(!auxOpen.Get())
			}})
			content = core.Show{When: auxOpen.Get, Then: func(*core.Scope) core.Node {
				panel := core.Dynamic(aux.Content)
				if !docked {
					return panel
				}
				return ui.ResizablePanelGroup{Style: ui.FillRest, HandleLabel: "Resize " + aux.Title, Panels: []base.ResizablePanel{
					{MinSize: 280, Children: []core.Node{center.Place()}},
					{Size: auxWidth.Get, MinSize: auxiliaryLimits.min, MaxSize: auxiliaryLimits.max, OnResize: resize(auxWidth), Children: []core.Node{panel}},
				}}
			}, Else: func(*core.Scope) core.Node { return center.Place() }}
		}
		if hasPanel && !docked {
			actions = append(append([]core.Node{}, actions...), ui.IconButton{Label: s.Inspector.Title, Icon: lucide.PanelRight, OnPress: func() {
				if compact() {
					open.Set(false)
				}
				setDetails(!rightOpen.Get())
			}})
			mainContent := content
			content = core.Show{When: rightOpen.Get, Then: func(*core.Scope) core.Node { return core.Dynamic(s.Inspector.Content) }, Else: func(*core.Scope) core.Node { return mainContent }}
		}
		if compact() {
			buttons := []core.Node{ui.Button{Label: "Navigation", Icon: lucide.PanelLeft, Variant: ui.ButtonGhost, OnPress: func() { rightOpen.Set(false); auxOpen.Set(false); open.Set(!open.Get()) }}}
			heading := core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: s.Header}
			buttons = append(buttons, heading)
			buttons = append(buttons, actions...)
			navContent := append([]core.Node{}, s.SidebarHeader...)
			navContent = append(navContent, nav)
			navContent = append(navContent, s.SidebarFooter...)
			// The one pane paints its own ground: NSGo's shell does it in a wide
			// window, and without one a dark appearance shows its light text on
			// the window's white.
			colors := ui.ColorsOf(cx)
			return core.View{TestID: "compact-shell", Style: ui.FillRest, StyleFunc: func() core.Style {
				return core.Style{Background: colors.Background(), Color: colors.Text()}
			}, Children: []core.Node{core.View{Style: core.Style{Direction: core.Row, Gap: 4, AlignItems: core.AlignCenter}, Children: buttons}, core.Show{When: open.Get, Then: func(*core.Scope) core.Node { return core.Scroll{Style: ui.FillRest, Children: navContent} }, Else: func(*core.Scope) core.Node { return content }}}}
		}
		shell := ui.SidebarShell{
			Variant: ui.SidebarShellInset, DefaultWidth: navigationLimits.defaultWidth, MinWidth: navigationLimits.min, MaxWidth: navigationLimits.max,
			Open: open.Get, OnOpenChange: open.Set, Width: width.Get, OnWidthChange: resize(width),
			ToggleLabel: "Navigation", ResizeLabel: "Resize navigation",
			SidebarActions: s.brand(cx),
			Sidebar:        append(append([]core.Node{}, s.SidebarHeader...), nav), SidebarFooter: s.SidebarFooter,
			Header: s.Header, Actions: actions, Content: []core.Node{content},
		}
		if docked {
			shell.Right = []core.Node{core.Dynamic(s.Inspector.Content)}
			shell.RightHeader = []core.Node{core.Text{Content: s.Inspector.Title, Style: ui.TypeTitle}}
			shell.RightToggleLabel = s.Inspector.Title
			shell.RightResizeLabel = "Resize right panel"
			shell.RightOpen, shell.OnRightOpenChange = rightOpen.Get, setDetails
			shell.RightWidth, shell.OnRightWidthChange = rightWidth.Get, resize(rightWidth)
			shell.RightDefaultWidth, shell.RightMinWidth, shell.RightMaxWidth = inspectorLimits.defaultWidth, inspectorLimits.min, inspectorLimits.max
		}
		// GTK drops its resize borders along with a hidden title bar.
		// Render the standard shell, then restore system decorations on Linux.
		node := shell.Render(cx)
		if systemTitleBar(cx) {
			desktop.SetTitleBar(cx, desktop.TitleBarDefault, 0)
		}
		return node
	})
}

// systemTitleBar reports whether the window keeps the system's title bar,
// which names the app: on Linux, in a desktop window (ADR-0014).
func systemTitleBar(cx *core.Scope) bool {
	return runtime.GOOS == "linux" && desktop.IsAvailable(cx)
}

// brand is the app's name at the head of the navigation, where no system
// title bar shows it.
func (s Shell) brand(cx *core.Scope) []core.Node {
	if s.Brand == "" || systemTitleBar(cx) {
		return nil
	}
	return []core.Node{core.Text{Content: s.Brand, Style: ui.TypeTitle}}
}

// Page gives settings, forms and detail screens a readable measure on a wide window.
func Page(children ...core.Node) core.Node {
	return core.Scroll{Style: ui.FillRest, Children: []core.Node{core.View{
		Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(920), AlignSelf: core.AlignCenter, Padding: core.All(20), Gap: 14}, Children: children,
	}}}
}

func Row(children ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 8}, Children: children}
}

func Stack(children ...core.Node) core.Node {
	return core.View{Style: core.Style{Gap: 8}, Children: children}
}

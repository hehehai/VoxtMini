package main

// The kit's side panels (ui_kit.go): an inline column beside the page when
// it fits, else a drawer under the header.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/icons"
)

// ---- Side panels ----

// pageWidth is the width of the page beside the sidebar (or the rail).
func (a *app) pageWidth() float32 { return a.pageWidthOf(ui.Current()) }

func (a *app) pageWidthOf(c *ui.Context) float32 {
	t := c.Theme()
	w := c.Size().Get().Width
	side := a.sideW
	if a.railMode() {
		side = px(t, railWidth)
	}
	return w - side
}

// sidePanel shows fn in a side panel w wide, at the right of the page:
// beside the main column when inline (a hairline, then a scrolling
// column; call it inside the page's body row), or else as a drawer over
// the page, under its header, which a click outside or Escape closes
// (close may be nil: then only the panel's own controls close it).
func sidePanel(key string, w float32, inline bool, label string, close func(), fn func()) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	if inline {
		ui.Box().Style(s.Width(1), s.Background(k.Line), s.NoShrink(true))
		ui.ScrollView().Key(key).Style(s.Width(w), s.NoShrink(true)).Label(label).Children(fn)
		return
	}
	ui.Overlay(func() {
		h := c.Size().Peek().Height
		panel := ui.ScrollView().Key(key+"-drawer").Style(
			s.Position(s.Absolute), s.Right(0), s.Top(titleBarHeight),
			s.Width(w), s.Height(h-titleBarHeight),
			s.Background(k.Bg), s.BorderColor(k.Line),
			s.Shadow(s.BoxShadow{X: -8, Y: 0, Blur: 24, Spread: 0, Color: s.RGBA(0, 0, 0, 0.12)}),
			s.BorderWidth(0, 0, 0, 1),
		).Label(label)
		if close != nil {
			panel.OnPressOutside(close).OverlayShortcut(0, ui.KeyEscape, close)
		}
		panel.Children(fn)
	})
}

// panelState is a page's side panel (an inspector, a list, a step's
// settings): shown beside the main column when both fit, else hidden and
// opened by its toggle as a drawer over the page.
type panelState struct {
	open, set bool // the toggle's choice, once it was used
	onChange  func()
}

// layout says whether the panel, width wide, fits beside a main column
// of at least minMain (inline), and whether it shows.
func (sp *panelState) layout(a *app, width, minMain float32) (inline, shown bool) {
	sp.onChange = a.bump
	inline = a.pageWidth()-width >= minMain
	shown = inline
	if sp.set {
		shown = sp.open
	}
	return inline, shown
}

// toggle is the panel's header button (an inspector's toggle): ic on the pressed face while the panel shows.
func (sp *panelState) toggle(ic icons.Icon, shown bool, showTip, hideTip string) {
	tip := showTip
	if shown {
		tip = hideTip
	}
	panelToggle(ic, shown, tip).OnClick(func() {
		sp.open, sp.set = !shown, true
		if sp.onChange != nil {
			sp.onChange()
		}
	})
}

// view builds the panel when it shows: sidePanel on the
// right (beside the main column, or a drawer), or the same on the left
// (call it where the panel goes in the page's row).
func (sp *panelState) view(key, label string, inline, shown, left bool, width float32, build func()) {
	c := ui.Current()
	if !shown {
		return
	}
	hide := func() {
		sp.open, sp.set = false, true
		if sp.onChange != nil {
			sp.onChange()
		}
	}
	if !left {
		sidePanel(key, width, inline, label, hide, build)
		return
	}
	t := curTheme(c)
	k := tok(t)
	if inline {
		ui.ScrollView().Key(key).Style(s.Width(width), s.NoShrink(true)).Label(label).Children(build)
		ui.Box().Style(s.Width(1), s.Background(k.Line), s.NoShrink(true))
		return
	}
	ui.Overlay(func() {
		sz := c.Size().Peek()
		panel := ui.ScrollView().Key(key+"-drawer").Style(
			s.Position(s.Absolute), s.Left(0), s.Top(titleBarHeight),
			s.Width(min(width, sz.Width-px(t, 48))),
			s.Height(sz.Height-titleBarHeight),
			s.Background(k.Bg), s.BorderColor(k.Line),
			s.Shadow(s.BoxShadow{X: 8, Y: 0, Blur: 24, Spread: 0, Color: s.RGBA(0, 0, 0, 0.12)}),
			s.BorderWidth(0, 1, 0, 0),
		).Label(label)
		panel.OnPressOutside(hide).OverlayShortcut(0, ui.KeyEscape, hide)
		panel.Children(build)
	})
}

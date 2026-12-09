package main

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/icons"
)

// TestButtonHeights: the kit's text buttons — ink, secondary, ghost, with
// or without an icon, record — stand the same height, so a row of them
// lines up (an empty state's "Load sample" beside "Add the first line").
func TestButtonHeights(t *testing.T) {
	var els []ui.Element
	var hs []float32
	names := []string{"ui.Button", "primary", "primaryIcon", "secondaryIcon", "ghost", "ghostIcon", "dropButton", "record"}
	view := func() {
		c := ui.Current()
		th := *c.Theme()
		styleTheme(&th)
		c.SetTheme(&th)
		els = els[:0]
		ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
			els = append(els,
				ui.Button("Secondary").Key("a"),
				primaryButton("Primary"),
				primaryIconButton(icons.Play, "Primary icon"),
				secondaryIconButton(icons.Refresh, "Secondary icon"),
				ghostButton("Ghost"),
				ghostIconButton(icons.Refresh, "Ghost icon"),
				dropButton(icons.Refresh, "Drop"),
				recordButton("Record"),
			)
		})
		hs = hs[:0]
		for _, e := range els {
			hs = append(hs, e.Bounds().H) // the last frame's layout
		}
	}
	for _, scale := range []float32{1, 1.25} {
		tt := ui.NewTester(view, 1200, 200)
		tt.SetScale(scale)
		tt.Frame()
		tt.Frame()
		tt.Frame()
		want := hs[0]
		for i, h := range hs {
			if h != want {
				t.Errorf("scale %v: %s is %.1f high, ui.Button %.1f", scale, names[i], h, want)
			}
		}
	}
}

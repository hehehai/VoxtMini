package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
)

// The chosen page's item, the sidebar focused by a click on it and the
// pointer over it (then pressed), keeps the pressed grey: MyGo 1.0 paints
// a chosen item in the theme's Accent then, which the sidebar's theme sets
// to the text's colour (a white pill with white text in the dark, a black
// one in the light: threads/205).
func TestSidebarChosenUnderThePointer(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a, _, tt := newTestApp(t)
		tt.Resize(800, 520)
		tt.SetDark(dark)
		a.navigate("/history")
		frames(tt)
		n, ok := tt.AccessByRole(ui.RoleTreeItem, i18n.T("History"))
		if !ok {
			t.Fatalf("no History item: %q", firstTexts(tt))
		}
		mid := ui.Point{X: n.Bounds.X + n.Bounds.W/2, Y: n.Bounds.Y + n.Bounds.H/2}
		tt.ClickAt(mid) // the sidebar's focus
		tt.MoveTo(mid)  // the pointer over it
		frames(tt)
		check := func(when string) {
			img := tt.Image()
			sx := float32(img.Bounds().Dx()) / 800
			r, g, b, _ := img.At(int((n.Bounds.X+n.Bounds.W-6)*sx), int(mid.Y*sx)).RGBA()
			want := tok(&ui.Theme{Dark: dark}).Pressed
			got := [3]int{int(r >> 8), int(g >> 8), int(b >> 8)}
			for i, w := range [3]uint8{want.R, want.G, want.B} {
				if d := got[i] - int(w); d > 10 || d < -10 {
					t.Errorf("dark %v, %s: the chosen item's ground is %v, want the pressed grey %v", dark, when, got, [3]uint8{want.R, want.G, want.B})
					break
				}
			}
		}
		check("focused, under the pointer")
		tt.PressButton(mid, 0, 1)
		frames(tt)
		check("pressed")
		tt.ReleaseButton(mid, 0)
	}
}

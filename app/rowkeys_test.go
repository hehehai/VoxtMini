package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// macOS without Full Keyboard Access (its default, and a Tester's on a
// Mac only): a click gives a button no keyboard (MyGo since cb7f17704,
// as AppKit). The keys that act on a row clicked must still reach it:
// the row takes the keyboard itself (History), or the list holding it
// takes them (the logs).
func noFullKeyboardAccess(tt *ui.Tester) {
	tt.SetPreferences(ui.Preferences{TextScale: 1, FullKeyboardAccess: false})
}

func TestHistoryRowKeysWithoutFullKeyboardAccess(t *testing.T) {
	a, _, tt := newTestApp(t)
	noFullKeyboardAccess(tt)
	seedHistory(t, a)
	seedMenuHistory(t, a)
	a.navigate("/history")
	click(t, tt, "Let's move the design review to Thursday afternoon.")
	tt.Key(ui.Cmd, ui.KeyC)
	frames(tt)
	if got := tt.Clipboard(); got != "Let's move the design review to Thursday afternoon.\nI'll send the new agenda tonight." {
		t.Errorf("⌘C after a click copied %q", got)
	}
	tt.Key(0, ui.KeyBackspace)
	frames(tt)
	if !a.hist.delAsk || a.hist.delID != histInserted {
		t.Errorf("⌫ after a click asked %v for %q", a.hist.delAsk, a.hist.delID)
	}
}

func TestLogLinesKeysWithoutFullKeyboardAccess(t *testing.T) {
	a, tt := logsApp(t, 6)
	noFullKeyboardAccess(tt)
	clickLine(t, tt, 0, 4)
	tt.Key(ui.Cmd, ui.KeyC)
	frames(tt)
	if got, want := tt.Clipboard(), formatted(a, 4); got != want {
		t.Errorf("⌘C after a click:\n%s\nwant\n%s", got, want)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	frames(tt)
	if got, want := tt.Clipboard(), formatted(a, 1, 2, 3, 4, 5, 6); got != want {
		t.Errorf("⌘A ⌘C after a click:\n%s\nwant\n%s", got, want)
	}
}

package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/session"
)

// MyGo 1.0 makes a Dynamic's elements anew: what the window shows many
// times a second or every minute (a try's levels and time, a download's
// progress, the history's relative times) must not make the page anew,
// or an open menu closes and a word being composed in a field goes
// (live.go).

// opened returns the texts an action showed (an open menu's options).
func opened(tt *ui.Tester, act func()) []string {
	before := tt.Texts()
	act()
	frames(tt)
	var out []string
	for _, s := range tt.Texts() {
		if !slices.Contains(before, s) {
			out = append(out, s)
		}
	}
	return out
}

// stillShows fails unless every text of want still shows.
func stillShows(t *testing.T, tt *ui.Tester, what string, want []string) {
	t.Helper()
	if len(want) == 0 {
		t.Fatalf("%s: nothing opened", what)
	}
	for _, s := range want {
		if !has(tt, s) {
			t.Errorf("%s: %q went (the menu closed): %q", what, s, firstTexts(tt))
		}
	}
}

func TestTryKeepsAMenuOpen(t *testing.T) {
	a, tt := trTester(t)
	readyModels(a)
	frames(tt)
	rec := trySnapshot(a, session.Recording)
	a.sessionChanged(rec)
	frames(tt)
	menu := opened(tt, func() {
		if err := tt.Click(i18n.T("Speech model for Transcribe")); err != nil {
			t.Fatal(err)
		}
	})
	revs := a.rev.Peek()
	// The levels and the live text move, and the time goes on.
	for i := range 8 {
		s := rec // the same session: its start does not move
		s.Rev = a.sess.Rev + 1
		s.Levels = append(slices.Clone(rec.Levels[1:]), float64(i)/8)
		s.Partial = rec.Partial + " at four"
		a.sessionChanged(s)
		tt.Advance(250 * time.Millisecond)
		frames(tt)
	}
	if a.rev.Peek() != revs {
		t.Errorf("the try's live parts bumped the window %d times", a.rev.Peek()-revs)
	}
	stillShows(t, tt, "a try recording", menu)
	if !has(tt, "so the meeting moves to Thursday at four") {
		t.Errorf("the live text did not follow: %q", firstTexts(tt))
	}
}

func TestMinuteKeepsAMenuOpen(t *testing.T) {
	a, _, tt := newTestApp(t)
	seedHistory(t, a)
	a.navigate("/history")
	frames(tt)
	click(t, tt, "History settings")
	menu := opened(tt, func() {
		if err := tt.Click(i18n.T("Keep entries for")); err != nil {
			t.Fatal(err)
		}
	})
	tt.Advance(3 * time.Minute)
	frames(tt)
	stillShows(t, tt, "the history's minute", menu)
}

func TestComposingSurvivesRefreshes(t *testing.T) {
	a, _, tt := newTestApp(t)
	seedHistory(t, a)
	a.navigate("/history")
	// A shortcut's session records meanwhile.
	s := trySnapshot(a, session.Recording)
	s.Try = false
	a.sessionChanged(s)
	frames(tt)
	if err := tt.Focus(i18n.T("Search the history")); err != nil {
		t.Fatal(err)
	}
	tt.Compose("hui", 3)
	// Every minute, and the session's live parts.
	tt.Advance(2 * time.Minute)
	for range 4 {
		s.Levels = append(s.Levels[1:], 0.5)
		s.Rev = a.sess.Rev + 1
		a.sessionChanged(s)
		frames(tt)
	}
	if !tt.Focused(i18n.T("Search the history")) {
		t.Fatal("the search lost the keyboard")
	}
	tt.Type("会")
	frames(tt)
	if a.hist.query != "会" {
		t.Errorf("composed %q into the search, want 会", a.hist.query)
	}
}

func TestDownloadProgressIsLive(t *testing.T) {
	was := map[string]models.Status{"m": {Downloading: true, Done: 10, Total: 100}}
	now := map[string]models.Status{"m": {Downloading: true, Done: 40, Total: 100}}
	if !progressOnly(was, now) {
		t.Error("bytes only: not progress")
	}
	now["m"] = models.Status{Installed: true, Done: 100, Total: 100}
	if progressOnly(was, now) {
		t.Error("installed: progress only")
	}
	if !liveOnly(session.Snapshot{ID: "a", Levels: []float64{1}}, session.Snapshot{ID: "a", Rev: 2, Levels: []float64{2}, Partial: "x"}) {
		t.Error("levels and live text: not live only")
	}
	if liveOnly(session.Snapshot{ID: "a", State: session.Recording}, session.Snapshot{ID: "a", State: session.Composing}) {
		t.Error("a new state: live only")
	}
}

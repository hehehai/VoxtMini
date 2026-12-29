package main

// Text fields while the window is made anew. A Dynamic over a.rev makes
// its elements again on every bump (live.go). MyGo then gives the focus to
// the new field (not in a dialog, a layer of its own), but its caret starts
// at the end of the text, and the word an input method composes is gone.
// So:
//   - a field made in place of one that still shows takes its selection
//     and its focus over (newTextField): a Dynamic makes the new elements
//     before the old ones go;
//   - the window's parts follow heldRev, not a.rev: it stays where it is
//     while a field of the window composes, and moves on once that ends.
// Fields are told apart by the signal they edit, so a field's signal must
// outlive a bump: bindSig's, or one kept in the page's or dialog's state,
// not one made in the view.

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// textElement is what ui.TextInputElement and ui.TextAreaElement share.
type textElement interface {
	Focused() bool
	AutoFocus(...ui.FocusOptions) ui.Element
	Composing() bool
	TextSelection() (start, end int)
}

// textField is a text field that shows.
type textField struct {
	textElement
	c     *ui.Context // its window
	first bool        // it took no other's place
	// The element's SetTextSelection and ReplaceText. replace is an edit
	// as the user's: OnChange runs, and the caret goes after s.
	sel     func(start, end int)
	replace func(start, end int, s string)
}

// textFields are the text fields that show, in every window, by the
// signal they edit; each leaves with its element (OnCleanup). Main thread
// only.
var textFields = map[*ui.Signal[string]]*textField{}

// newTextField notes f as value's field, with the selection and the focus
// of the one it takes the place of, if any. (TextSelection does not tell
// which end the caret is at: a selection made backwards goes on from its
// other end.)
func newTextField(value *ui.Signal[string], f *textField) {
	f.c = ui.Current()
	was := textFields[value]
	f.first = was == nil || was.c != f.c
	if !f.first {
		start, end := was.TextSelection()
		at, _ := f.TextSelection() // a new field's caret: the text's end
		// Selecting scrolls to the caret: where nobody types, only for a
		// caret somebody put there.
		focused := ui.Untrack(was.Focused)
		if focused || start != at || end != at {
			f.sel(start, end)
		}
		if focused {
			f.AutoFocus(ui.FocusOptions{PreventScroll: true})
		}
	}
	textFields[value] = f
	ui.OnCleanup(func() {
		if textFields[value] == f {
			delete(textFields, value)
		}
	})
}

// opensFocused says whether the field of value, just made, is to take the
// focus (AutoFocus), as the one its dialog opens in: when it is new, or
// while no field of the window has the focus. The one it takes the place
// of may have gone before the frame that would have focused it; and one
// made anew must not take the focus from another field typed in.
func opensFocused(value *ui.Signal[string]) bool {
	f := textFields[value]
	if f == nil || f.first {
		return true
	}
	for _, o := range textFields {
		if o.c == f.c && ui.Untrack(o.Focused) {
			return false
		}
	}
	return true
}

// forgetFields makes the fields of values start afresh as they are made
// next: the same fields, now of something else (another group).
func forgetFields(values ...*ui.Signal[string]) {
	for _, v := range values {
		delete(textFields, v)
	}
}

// composingIn says whether an input method composes in a field of c's
// window.
func composingIn(c *ui.Context) bool {
	for _, f := range textFields {
		if f.c == c && ui.Untrack(f.Composing) {
			return true
		}
	}
	return false
}

// composeCheck is how often an update held by a composition looks whether
// it ended. Composing's readers would be told, but not of what macOS's
// input methods do: MyGo's SetMarkedText, which begins a composition there
// and gives it up, changes it without a word to them.
const composeCheck = 100 * time.Millisecond

// holdRev makes heldRev, in the main window's view: a.rev as the window's
// parts follow it, held while an input method composes in one of its
// fields. It looks as the parts are about to update, not in bump: a word
// composed over a selection first deletes it, a change that bumps, and
// composes right after.
func (a *app) holdRev() {
	c := ui.Current()
	var shown uint64
	var stop func() // the check's timer, while an update is held
	var check func()
	check = func() {
		stop = nil
		if composingIn(c) {
			stop = c.After(composeCheck, check)
			return
		}
		a.bump()
	}
	a.heldRev = ui.NewMemo(func() uint64 {
		rev := a.rev.Get()
		if composingIn(c) {
			if stop == nil {
				stop = c.After(composeCheck, check)
			}
			return shown
		}
		if stop != nil {
			stop()
			stop = nil
		}
		shown = rev
		return shown
	})
}

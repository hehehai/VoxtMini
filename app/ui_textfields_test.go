package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/appctx"
	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/knobs"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/providers"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

// fieldCase is a text field somewhere in the main window: open shows it,
// text reads what the app has of it.
type fieldCase struct {
	name, label string
	open        func(t *testing.T) (*app, *ui.Tester)
	text        func(a *app) string
}

func sceneGroup(t *testing.T) (*app, *ui.Tester) {
	a, _, tt := aeTester(t)
	a.setRules(sampleRules())
	a.aePage.sel = "g-code"
	a.bump()
	frames(tt)
	return a, tt
}

func groupOf(a *app, id string) appctx.Group {
	for _, g := range a.aeRules.Groups {
		if g.ID == id {
			return g
		}
	}
	return appctx.Group{}
}

func editingTranscribe(t *testing.T) (*app, *ui.Tester) {
	a, tt := trTester(t)
	click(t, tt, "Edit")
	return a, tt
}

func taskPrompt(a *app) string {
	return a.fui(hotkey.Transcribe).prompt(compose.LayerTask).text
}

func fieldCases() []fieldCase {
	term := func(t *testing.T) (*app, *ui.Tester) {
		a, _, tt := newTestApp(t)
		a.navigate("/dictionary")
		a.openTerm(store.Term{Term: "VoxtMini", Aliases: []string{"Vox Tunew"}, Note: "ours"})
		frames(tt)
		return a, tt
	}
	return []fieldCase{
		{"scene prompt", "Scene prompt of the group", sceneGroup, func(a *app) string { return groupOf(a, "g-code").Prompt }},
		{"group name", "Group name", sceneGroup, func(a *app) string { return groupOf(a, "g-code").Name }},
		{"prompt editor", "Prompt for Task", editingTranscribe, taskPrompt},
		{"term dialog, its first field", "Term as written", term, func(a *app) string { return a.dv.edit.name.Peek() }},
		{"term dialog, another field", "Aliases of the term", term, func(a *app) string { return a.dv.edit.aliases.Peek() }},
		{"term dialog, a text area", "Note on the term", term, func(a *app) string { return a.dv.edit.note.Peek() }},
		{"service dialog", "Endpoint", func(t *testing.T) (*app, *ui.Tester) {
			a, _, tt := newTestApp(t)
			a.navigate("/models")
			frames(tt)
			a.openProviderDialog(providers.LLM, "deepseek")
			frames(tt)
			return a, tt
		}, func(a *app) string { return a.rmDlg.endpoint }},
		{"model dialog", "Max output tokens", func(t *testing.T) (*app, *ui.Tester) {
			a, _, tt := newTestApp(t)
			a.navigate("/models")
			a.openModelSettings(models.LLMBalanced)
			frames(tt)
			return a, tt
		}, func(a *app) string { return a.modelSet.vals[knobs.MaxTokens].Peek() }},
		{"history search", "Search the history", func(t *testing.T) (*app, *ui.Tester) {
			a, _, tt := newTestApp(t)
			a.navigate("/history")
			frames(tt)
			return a, tt
		}, func(a *app) string { return a.hist.query }},
		{"logs filter", "Filter the logs", func(t *testing.T) (*app, *ui.Tester) {
			a, _, tt := newTestApp(t)
			a.navigate("/logs")
			frames(tt)
			return a, tt
		}, func(a *app) string { return a.logsQuery }},
	}
}

// focus clicks into the field.
func (fc fieldCase) focus(t *testing.T, tt *ui.Tester) {
	t.Helper()
	in, ok := tt.AccessByRole(ui.RoleTextField, fc.label)
	if !ok {
		t.Fatalf("no field %q in %q", fc.label, firstTexts(tt))
	}
	tt.ClickAt(ui.Point{X: in.Bounds.X + in.Bounds.W/2, Y: in.Bounds.Y + in.Bounds.H/2})
	frames(tt)
}

// set puts text into the field, as typed, with the caret at its start.
func (fc fieldCase) set(t *testing.T, a *app, tt *ui.Tester, text string) {
	t.Helper()
	fc.focus(t, tt)
	tt.Command("selectAll")
	tt.Type(text)
	frames(tt)
	if got := fc.text(a); got != text {
		t.Fatalf("set %q, got %q", text, got)
	}
	for range len([]rune(text)) {
		tt.Key(0, ui.KeyLeft)
	}
}

func (fc fieldCase) want(t *testing.T, a *app, want string) {
	t.Helper()
	if got := fc.text(a); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// eachField runs fn over every field, each in an app of its own.
func eachField(t *testing.T, fn func(t *testing.T, fc fieldCase, a *app, tt *ui.Tester)) {
	for _, fc := range fieldCases() {
		t.Run(fc.name, func(t *testing.T) {
			a, tt := fc.open(t)
			fn(t, fc, a, tt)
		})
	}
}

func typeKeys(tt *ui.Tester, s string) {
	for _, r := range s {
		tt.Type(string(r))
		frames(tt)
	}
}

// TestFieldKeepsCaret: the window made anew leaves the caret and the
// selection of the field typed in where they were (issue #57: abcdef typed
// at the start of a scene prompt gave "a…bcdef"): after each key, whose
// change makes the page anew, and after an update from elsewhere.
func TestFieldKeepsCaret(t *testing.T) {
	eachField(t, func(t *testing.T, fc fieldCase, a *app, tt *ui.Tester) {
		fc.set(t, a, tt, "12345")
		typeKeys(tt, "678")
		fc.want(t, a, "67812345") // at the start
		tt.Key(0, ui.KeyRight)
		tt.Key(0, ui.KeyRight)
		for _, s := range []string{"0", "9"} { // in the middle
			a.bump()
			frames(tt)
			tt.Type(s)
		}
		fc.want(t, a, "6781209345")
		tt.Key(ui.Shift, ui.KeyRight)
		tt.Key(ui.Shift, ui.KeyRight)
		a.bump()
		frames(tt)
		a.bump()
		frames(tt)
		tt.Type("7") // over the selection
		fc.want(t, a, "678120975")
		a.bump()
		frames(tt)
		tt.Key(0, ui.KeyBackspace)
		fc.want(t, a, "67812095")
	})
}

// TestDialogOpensInItsField: the term dialog opens with the focus in its
// first field, also when the window updates again before its first frame.
func TestDialogOpensInItsField(t *testing.T) {
	for _, updates := range []int{0, 1, 3} {
		a, _, tt := newTestApp(t)
		a.navigate("/dictionary")
		frames(tt)
		a.openTerm(store.Term{Term: "VoxtMini"})
		for range updates {
			a.bump()
		}
		frames(tt)
		tt.Type("!")
		if got := a.dv.edit.name.Peek(); got != "VoxtMini!" {
			t.Errorf("%d updates: typed into something else: %q", updates, got)
		}
	}
}

// TestTextFieldsLeave: the fields' register holds no more than what shows.
func TestTextFieldsLeave(t *testing.T) {
	eachField(t, func(t *testing.T, fc fieldCase, a *app, tt *ui.Tester) {
		was := len(textFields)
		for range 5 {
			a.bump()
			frames(tt)
		}
		if n := len(textFields); n != was {
			t.Errorf("%d fields kept, %d before the updates", n, was)
		}
		tt.Close()
		if n := len(textFields); n != 0 {
			t.Errorf("%d fields kept after the window closed", n)
		}
	})
}

// marked reports whether an input method composes in the focused field.
func marked(tt *ui.Tester) bool {
	in := tt.TextInputState()
	if in.Client == nil {
		return false
	}
	_, ok := in.Client.MarkedRange()
	return ok
}

// TestComposeSurvivesUpdates: a word being composed (Pinyin) is not
// thrown away by an update of the window, which waits for its end and is
// not lost; also when the word replaces a selection, whose deletion is a
// change that updates the window itself.
func TestComposeSurvivesUpdates(t *testing.T) {
	eachField(t, func(t *testing.T, fc fieldCase, a *app, tt *ui.Tester) {
		fc.set(t, a, tt, "12345")
		tt.Key(0, ui.KeyRight)
		tt.Key(ui.Shift, ui.KeyRight)
		for i, s := range []string{"n", "ni", "ni'h", "ni'hao"} {
			tt.Compose(s, len(s))
			a.bump()
			frames(tt)
			tt.Advance(time.Second)
			if !marked(tt) {
				t.Fatalf("the composition went at %q (%d)", s, i)
			}
		}
		fc.want(t, a, "1345")
		tt.Type("67") // the word chosen (digits: a number field takes them)
		frames(tt)
		tt.Type("8")
		fc.want(t, a, "1678345")
	})
}

// markBy composes s through the window's text client, as macOS does
// (setMarkedText:): MyGo tells nobody that it began or was given up.
func markBy(tt *ui.Tester, s string) {
	tt.TextInputState().Client.SetMarkedText(nil, s, ui.TextInputRange{Start: len(s), End: len(s)})
	frames(tt)
}

// TestHeldUpdateShows: the update a composition held shows once it ends:
// committed, given up, or gone with its page.
func TestHeldUpdateShows(t *testing.T) {
	const news = "App enhancement is off."
	for _, tc := range []struct {
		name string
		end  func(a *app, tt *ui.Tester)
	}{
		{"committed", func(a *app, tt *ui.Tester) { tt.TextInputState().Client.ReplaceText(nil, "你") }},
		{"given up", func(a *app, tt *ui.Tester) { markBy(tt, "") }},
		{"the focus left", func(a *app, tt *ui.Tester) { tt.Focus("Group name") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := sceneGroup(t)
			tt.Focus("Scene prompt of the group")
			markBy(tt, "ni")
			a.updateSettings(func(s *settings.Settings) { s.AppEnhancement.Enabled = false })
			if has(tt, news) || !marked(tt) {
				t.Fatalf("not held: composing %v", marked(tt))
			}
			tt.Advance(time.Second)
			if has(tt, news) || !marked(tt) {
				t.Fatalf("not held for long: composing %v", marked(tt))
			}
			tc.end(a, tt)
			tt.Advance(time.Second)
			if !has(tt, news) {
				t.Error("the update is lost")
			}
		})
	}
	t.Run("the page left", func(t *testing.T) {
		a, tt := sceneGroup(t)
		tt.Focus("Scene prompt of the group")
		markBy(tt, "ni")
		a.bump()
		frames(tt)
		a.navigate("/home")
		frames(tt)
		tt.Advance(time.Second)
		rev := a.rev.Peek()
		a.bump()
		a.navigate("/app-enhancement")
		a.updateSettings(func(s *settings.Settings) { s.AppEnhancement.Enabled = false })
		if !has(tt, news) || a.rev.Peek() == rev {
			t.Error("updates stay held after the field went")
		}
	})
}

// TestPromptCaret: the prompt editor's own updates: the first edit (the
// layer becomes the user's own), and the save a moment after the last key.
func TestPromptCaret(t *testing.T) {
	a, tt := editingTranscribe(t)
	def := taskPrompt(a)
	tt.Focus("Prompt for Task")
	for range len([]rune(def)) {
		tt.Key(0, ui.KeyLeft)
	}
	typeKeys(tt, "abc")
	a.savePrompts() // the timer's
	frames(tt)
	typeKeys(tt, "def")
	if got := taskPrompt(a); got != "abcdef"+def {
		t.Errorf("got %q", got)
	}
	// A variable goes in at the caret, which is then after it.
	click(t, tt, "Insert {{USER_MAIN_LANGUAGE}}")
	click(t, tt, "Insert {{USER_MAIN_LANGUAGE}}")
	tt.Focus("Prompt for Task")
	typeKeys(tt, "!")
	two := strings.Repeat("{{USER_MAIN_LANGUAGE}}", 2)
	if got := taskPrompt(a); got != "abcdef"+two+"!"+def {
		t.Errorf("after two variables: %q", got)
	}
	// Reset: the built-in text, and a variable goes to its end.
	click(t, tt, "Reset Task to default")
	click(t, tt, "Insert {{USER_MAIN_LANGUAGE}}")
	if got := taskPrompt(a); got != def+"{{USER_MAIN_LANGUAGE}}" {
		t.Errorf("after Reset: %q", got)
	}
}

// TestFieldTextFromElsewhere: a text the app changes under the caret (a
// group edited over MCP) keeps the caret within it; a field shown anew
// starts at the end of its text, as ever.
func TestFieldTextFromElsewhere(t *testing.T) {
	a, tt := sceneGroup(t)
	fc := fieldCases()[0]
	fc.set(t, a, tt, "12345")
	tt.Key(0, ui.KeyRight)
	a.updateGroup("g-code", func(g *appctx.Group) { g.Prompt = "12345 and more" })
	frames(tt)
	tt.Type("X")
	fc.want(t, a, "1X2345 and more")
	a.updateGroup("g-code", func(g *appctx.Group) { g.Prompt = "" })
	frames(tt)
	tt.Type("new")
	fc.want(t, a, "new")
	tt.Key(0, ui.KeyLeft)

	a.aePage.sel = "g-chat" // another group in the same fields
	a.bump()
	frames(tt)
	tt.Focus(fc.label)
	tt.Type("!")
	if got, want := groupOf(a, "g-chat").Prompt, sampleRules().Groups[0].Prompt+"!"; got != want {
		t.Errorf("another group: %q", got)
	}
	tt.Key(0, ui.KeyLeft)
	a.navigate("/home")
	frames(tt)
	a.navigate("/app-enhancement")
	frames(tt)
	tt.Focus(fc.label)
	tt.Type("?")
	if got := groupOf(a, "g-chat").Prompt; !strings.HasSuffix(got, "!?") {
		t.Errorf("the page shown again: %q", got)
	}
}

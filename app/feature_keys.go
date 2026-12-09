package main

// A feature page's shortcuts, its first card (feature_page.go): its rows of
// shortcuts with their triggers, choosing or typing a chord, and Transcribe's
// paste-the-last-result row. Keys another ActNow app uses too say so
// under the row, as they are chosen or typed; saving stays allowed.

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// keyRow is a shortcut's controls.
type keyRow struct {
	sel    string // the select's label
	custom bool   // "Custom" chosen: the keys are typed
	text   string // the typed keys
	trig   int    // 0 tap, 1 double tap, 2 long press
	edited bool   // the typed keys are not saved yet
}

// keyPresets are the shortcuts the selects offer, in the grammar of
// internal/hotkey: the defaults first (the ActNow family's, right
// Option), then fn's (Auralink's defaults, for those without it), a key
// combo that works without Accessibility, and two mouse buttons (the
// forward one is typed: MouseForward). No more than ten: a longer list
// scrolls in the popup. Right Control is left out: Mac laptops'
// keyboards have none; so are right ⇧ and ⌃⌥ Space (macOS's input
// source switch), which are typed.
var keyPresets = []string{
	"RightOption", "RightOption+Shift", "Control+RightOption",
	"RightCommand",
	"Fn", "Fn+Shift", "Fn+Control",
	"Option+Space",
	hotkey.MouseMiddle, hotkey.MouseBack,
}

// triggers are the settings' triggers in the segmented control's order.
var triggers = []string{settings.TriggerTap, settings.TriggerDouble, settings.TriggerLong}

func triggerIndex(t string) int {
	if i := slices.Index(triggers, t); i >= 0 {
		return i
	}
	return 0
}

// ---- Shortcuts ----

// featureSync sets a feature's shortcut controls from the settings when
// they changed elsewhere (or the language did: the labels are
// translated).
func (a *app) featureSync(feature string) {
	u := a.fui(feature)
	seen := a.featureKeysKey(feature)
	if seen == u.seen {
		return
	}
	u.seen = seen
	hs := hotkey.HotkeysOf(a.prefs.Features, feature)
	u.rows = make([]keyRow, len(hs))
	for i, h := range hs {
		u.rows[i] = keyRow{sel: chordLabel(h.Keys), text: h.Keys, trig: triggerIndex(h.Trigger)}
	}
	pl := a.prefs.Features.PasteLast.Keys
	u.paste = keyRow{sel: chordLabel(pl), text: pl}
	if pl == "" {
		u.paste.sel = i18n.T("Off")
	}
}

func (a *app) featureKeysKey(feature string) string {
	f := a.prefs.Features
	return fmt.Sprint(hotkey.HotkeysOf(f, feature), f.PasteLast, i18n.Locale())
}

// chordLabel is the select's label of keys: the preset they are, or their
// own glyphs.
func chordLabel(keys string) string {
	if p := presetOf(keys); p != "" {
		return uitext.HotkeyText(p)
	}
	return uitext.HotkeyText(keys)
}

// presetOf is the preset keys are, "" for none.
func presetOf(keys string) string {
	c, err := hotkey.Parse(keys)
	if err != nil {
		return ""
	}
	for _, p := range keyPresets {
		if pc, _ := hotkey.Parse(p); pc.Equal(c) {
			return p
		}
	}
	return ""
}

// keyOptions are a select's options for a binding whose keys are cur:
// the presets, cur when it is none of them, then "Custom" (and "Off"
// first with off). byLabel maps each label to its keys.
func keyOptions(cur string, off bool) (opts []string, byLabel map[string]string) {
	byLabel = map[string]string{}
	if off {
		opts = append(opts, i18n.T("Off"))
		byLabel[i18n.T("Off")] = ""
	}
	for _, p := range keyPresets {
		l := uitext.HotkeyText(p)
		opts = append(opts, l)
		byLabel[l] = p
	}
	if cur != "" && presetOf(cur) == "" {
		l := uitext.HotkeyText(cur)
		if _, dup := byLabel[l]; !dup {
			opts = append(opts, l)
			byLabel[l] = cur
		}
	}
	opts = append(opts, i18n.T("Custom"))
	return opts, byLabel
}

// setHotkeys changes a feature's shortcuts with fn, on the settings' own
// copy.
func (a *app) setHotkeys(feature string, resync bool, fn func(hs []settings.Hotkey) []settings.Hotkey) {
	a.updateSettings(func(s *settings.Settings) {
		hs := &s.Features.Transcribe.Hotkeys
		switch feature {
		case hotkey.Translate:
			hs = &s.Features.Translate.Hotkeys
		case hotkey.Rewrite:
			hs = &s.Features.Rewrite.Hotkeys
		}
		*hs = fn(slices.Clone(*hs))
	})
	u := a.fui(feature)
	if resync {
		u.seen = ""
	} else {
		u.seen = a.featureKeysKey(feature) // the controls already show it
	}
}

// newHotkey is the shortcut "Add a shortcut" adds: the first preset no
// feature uses.
func newHotkey(f settings.Features) settings.Hotkey {
	for _, p := range keyPresets {
		pc, _ := hotkey.Parse(p)
		used := false
		for _, feat := range append(slices.Clone(hotkey.Features), hotkey.PasteLast) {
			for _, h := range hotkey.HotkeysOf(f, feat) {
				if hc, err := hotkey.Parse(h.Keys); err == nil && hc.Overlaps(pc) {
					used = true
				}
			}
		}
		if !used {
			return settings.Hotkey{Keys: p, Trigger: settings.TriggerTap}
		}
	}
	return settings.Hotkey{Keys: keyPresets[0], Trigger: settings.TriggerDouble}
}

// featureAddKey is "Add a shortcut", in the feature page's header: the
// shortcuts are the page's first card, without a title of their own.
func (a *app) featureAddKey(feature string) {
	quietButton(icons.Add, i18n.T("Add a shortcut")).Key(uitext.FeaturePrefix(feature) + "-add-key").OnClick(func() {
		h := newHotkey(a.prefs.Features)
		a.setHotkeys(feature, true, func(hs []settings.Hotkey) []settings.Hotkey { return append(hs, h) })
	})
}

func (a *app) featureShortcuts(feature string) {
	c := ui.Current()
	t := curTheme(c)
	p := uitext.FeaturePrefix(feature)
	u := a.fui(feature)
	a.featureSync(feature)
	if !a.hotkeys.Installed {
		notice(p+"-no-tap", noticeWarn,
			i18n.T("Without Accessibility, only plain key combos work."),
			i18n.T("fn, a single modifier, mouse buttons, double taps and long presses need Accessibility; ⌃⌥⇧⌘ with a key works without it."), func() {
				ui.Button(i18n.T("Open Permissions")).Key(p + "-open-perms").OnClick(func() {
					a.navigate("/settings/permissions")
				})
			}, nil)
	}
	problems := uitext.HotkeyProblems(a.prefs.Features, feature)
	card().Key(p + "-keys-card").Style(style.Gap(px(t, sp2))).Children(func() {
		hs := hotkey.HotkeysOf(a.prefs.Features, feature)
		if len(hs) == 0 {
			if feature == hotkey.Transcribe {
				caption(i18n.T("No shortcut: start from the menu bar, or add one."))
			} else {
				caption(i18n.T("No shortcut: add one to use this feature."))
			}
		}
		for i := range hs {
			if i >= len(u.rows) {
				break
			}
			if i > 0 {
				ui.Box().Style(style.Height(1), style.Background(tok(t).Line), style.NoShrink(true))
			}
			a.keyRowView(feature, i, hs[i], problems[i])
		}
	})
	switch feature {
	case hotkey.Transcribe:
		a.trPasteRow()
	}
}

// keyRowView is the i-th shortcut: its keys, its trigger, a mark when it
// needs Accessibility, Remove; the typed keys when custom; its problems.
func (a *app) keyRowView(feature string, i int, h settings.Hotkey, problems []string) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	r := &a.fui(feature).rows[i]
	n := i + 1
	ui.Column().Key(fmt.Sprintf("%s-key-%d", uitext.FeaturePrefix(feature), i)).Style(style.Gap(px(t, 6))).Children(func() {
		ui.Row().Style(style.Gap(px(t, sp2)), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Wrap(true), style.Gap(px(t, sp2)), style.Align(style.Center), style.Grow(1), style.MinWidth(0)).Children(func() {
				opts, byLabel := keyOptions(h.Keys, false)
				if !slices.Contains(opts, r.sel) {
					r.sel = chordLabel(h.Keys)
				}
				if r.custom {
					r.sel = i18n.T("Custom")
				}
				selSig := bindSig(a, &r.sel)
				ui.Select(selSig, opts).Key("sel").Label(i18n.T("Keys of shortcut %d", n)).Style(style.Width(px(t, 180)), style.Shrink(1), style.MinWidth(px(t, 120))).OnChange(func() {
					r.sel = selSig.Get()
					a.chooseKeys(feature, i, r, byLabel)
					a.bump()
				})
				tips := []string{
					i18n.T("Press to start, press again to stop."),
					i18n.T("Press twice quickly to start; once more to stop."),
					i18n.T("Record while you hold the keys; release to stop."),
				}
				trigSig := bindSig(a, &r.trig)
				segmentedSome(trigSig, []string{i18n.T("Tap"), i18n.T("Double tap"), i18n.T("Long press")}, nil, tips).
					Key("trig").
					Label(i18n.T("Trigger of shortcut %d", n)).
					OnChange(func() {
						idx := trigSig.Get()
						r.trig = idx
						trig := triggers[idx]
						a.setHotkeys(feature, false, func(hs []settings.Hotkey) []settings.Hotkey {
							if i < len(hs) {
								hs[i].Trigger = trig
							}
							return hs
						})
					})
			})
			if hotkey.NeedsTap(h) {
				col := k.Text3
				if !a.hotkeys.Installed {
					col = k.Warning
				}
				iconMark(icons.Accessibility, col, i18n.T("Works only while VoxtMini may use Accessibility."))
			}
			iconButton(icons.TrashBinMinimalistic, i18n.T("Remove shortcut %d", n)).Key("rm").OnClick(func() {
				a.setHotkeys(feature, true, func(hs []settings.Hotkey) []settings.Hotkey {
					if i < len(hs) {
						hs = slices.Delete(hs, i, i+1)
					}
					return hs
				})
			})
		})
		if r.custom {
			a.customKeys(r, i18n.T("Custom keys of shortcut %d", n), func(keys string) {
				a.setHotkeys(feature, false, func(hs []settings.Hotkey) []settings.Hotkey {
					if i < len(hs) {
						hs[i].Keys = keys
					}
					return hs
				})
			})
		}
		problemLines(problems)
		textSig := bindSig(a, &r.text)
		ui.Dynamic(func() {
			_ = textSig.Get()
			a.usedByView(recordedKeys(*r, h.Keys)) // settings_shortcuts_family.go: another app's keys
		})
	})
}

// recordedKeys are the keys a shortcut's controls show: the typed ones
// while they parse, else saved.
func recordedKeys(r keyRow, saved string) string {
	if r.custom && r.edited {
		if ch, err := hotkey.Parse(r.text); err == nil {
			return ch.String()
		}
	}
	return saved
}

// chooseKeys applies a choice of a feature's i-th shortcut select.
func (a *app) chooseKeys(feature string, i int, r *keyRow, byLabel map[string]string) {
	if r.sel == i18n.T("Custom") {
		r.custom = true
		if hs := hotkey.HotkeysOf(a.prefs.Features, feature); i < len(hs) {
			r.text = hs[i].Keys
		}
		a.bump()
		return
	}
	keys, ok := byLabel[r.sel]
	if !ok {
		return
	}
	r.custom, r.text = false, keys
	a.setHotkeys(feature, false, func(hs []settings.Hotkey) []settings.Hotkey {
		if i < len(hs) {
			hs[i].Keys = keys
		}
		return hs
	})
}

// customKeys is the field for typed keys: they are saved (in canonical
// spelling) on Return or when the field loses the focus, if they parse;
// until then it says why not. Not on every key: on the way to
// "Control+Option+K" the field says "Control", a shortcut of its own.
func (a *app) customKeys(r *keyRow, label string, save func(keys string)) {
	c := ui.Current()
	t := curTheme(c)
	textSig := bindSig(a, &r.text)
	commit := func() {
		ch, err := hotkey.Parse(r.text)
		if r.edited && err == nil {
			r.edited = false
			r.text = ch.String()
			textSig.Set(r.text)
			save(r.text)
		}
	}
	in := ui.TextInput(textSig).Placeholder("Control+Option+Space").OnChange(func() {
		r.text = textSig.Get()
		r.edited = true
	}).OnSubmit(commit)
	in.Key("custom").Label(label).Style(style.Font("monospace"), style.MaxWidth(px(t, 360))).OnFocus(func(focused bool) {
		if !focused {
			commit()
		}
	})
	ui.Dynamic(func() {
		txt := textSig.Get()
		_, err := hotkey.Parse(txt)
		switch {
		case err != nil:
			warnLine(uitext.ParseErrorText(err))
		case r.edited:
			caption(i18n.T("Press Return to use %s.", uitext.HotkeyText(txt)))
		default:
			caption(i18n.T("Modifiers first, then one key or mouse button: Fn, RightCommand, Control+Option+Space, MouseMiddle."))
		}
	})
}

// problemLines are a binding's problems, in the warning colour.
func problemLines(problems []string) {
	for _, p := range problems {
		warnLine(p)
	}
}

// warnLine is a caption in the warning colour, with its icon.
func warnLine(text string) {
	c := ui.Current()
	t := c.Theme()
	k := tok(t)
	ui.Row().Style(style.Gap(px(t, 4)), style.Align(style.Start)).Children(func() {
		ui.Icon(icons.DangerTriangle.Linear).Style(style.Width(px(t, 14)), style.Height(px(t, 14)), style.TextColor(k.Warning), style.NoShrink(true), style.Margin(px(t, 1), 0, 0, 0))
		ui.Text(text).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Warning), style.Grow(1), style.MinWidth(0))
	})
}

// trPasteRow is "Paste the last result": its keys only (always a tap).
func (a *app) trPasteRow() {
	c := ui.Current()
	t := curTheme(c)
	r := &a.fui(hotkey.Transcribe).paste
	cur := a.prefs.Features.PasteLast.Keys
	problems := uitext.HotkeyProblems(a.prefs.Features, hotkey.PasteLast)[0]
	ui.Column().Key("tr-paste").Style(style.Gap(px(t, 6))).Children(func() {
		settingRow("tr-paste-row", i18n.T("Paste the last result"), "", func() {
			opts, byLabel := keyOptions(cur, true)
			if !slices.Contains(opts, r.sel) {
				r.sel = chordLabel(cur)
			}
			if r.custom {
				r.sel = i18n.T("Custom")
			}
			selSig := bindSig(a, &r.sel)
			ui.Select(selSig, opts).Key("tr-paste-sel").Label(i18n.T("Keys to paste the last result")).Style(style.Width(px(t, 180))).OnChange(func() {
				r.sel = selSig.Get()
				if r.sel == i18n.T("Custom") {
					r.custom, r.text = true, cur
					a.bump()
					return
				}
				keys, ok := byLabel[r.sel]
				if !ok {
					return
				}
				r.custom, r.text = false, keys
				a.setPasteLast(keys)
			})
		})
		if r.custom {
			a.customKeys(r, i18n.T("Custom keys to paste the last result"), a.setPasteLast)
		}
		problemLines(problems)
		a.usedByView(recordedKeys(*r, cur))
	})
}

func (a *app) setPasteLast(keys string) {
	a.updateSettings(func(s *settings.Settings) {
		s.Features.PasteLast = settings.Hotkey{Keys: keys, Trigger: settings.TriggerTap}
	})
	u := a.fui(hotkey.Transcribe)
	u.seen = a.featureKeysKey(hotkey.Transcribe)
}

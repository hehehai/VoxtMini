package main

// Settings → General (shell_settings.go): the app's language, the main and
// other languages, whether a result stays on the clipboard, the menu bar,
// the Dock and opening at login.

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/lang"
	"github.com/hehehai/VoxtMini/internal/session"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

func (a *app) generalSettings() {
	c := ui.Current()
	t := curTheme(c)
	sectionTitle(i18n.T("Languages"))
	settingRow("language", i18n.T("App language"), i18n.T("Follow the system: English when the system's language is not supported."), func() {
		opts := languageOptions()
		sig := bindSig(a, &a.settingsForm.language)
		ui.Select(sig, opts).Key("language-select").Label(i18n.T("App language")).Style(style.Width(px(t, 220))).OnChange(func() {
			a.settingsForm.language = sig.Peek()
			tag := ""
			if i := slices.Index(opts, a.settingsForm.language); i > 0 {
				tag = i18n.Supported()[i-1]
			}
			a.updateSettings(func(s *settings.Settings) { s.General.Language = tag })
		})
	})
	a.languageFamilyLine() // family_shared_view.go
	settingRow("main-language", i18n.T("Main language"), i18n.T("Clean-up keeps your text in it. Translate turns it into English, or Chinese when this is English."), func() {
		opts := mainLanguageOptions()
		sig := bindSig(a, &a.settingsForm.mainLanguage)
		ui.Select(sig, opts).Key("main-language-select").Label(i18n.T("Main language")).Style(style.Width(px(t, 220))).OnChange(func() {
			a.settingsForm.mainLanguage = sig.Peek()
			code := ""
			if i := slices.Index(opts, a.settingsForm.mainLanguage); i > 0 {
				code = mainLanguages[i-1]
			}
			a.setMainLanguage(code)
		})
	})
	a.otherLanguagesRow()

	sectionTitle(i18n.T("Output"))
	settingRow("keep-result", i18n.T("Keep the result on the clipboard"), i18n.T("Off: the clipboard gets back what it held before."), func() {
		sig := bindSig(a, &a.settingsForm.keepResult)
		ui.Switch(sig, "").Key("keep-result-switch").Label(i18n.T("Keep the result on the clipboard")).OnChange(func() {
			on := sig.Peek()
			a.settingsForm.keepResult = on
			a.updateSettings(func(s *settings.Settings) { s.General.RestoreClipboard = !on })
		})
	})

	sectionTitle(i18n.T("Menu bar, Dock and login"))
	g := a.prefs.General
	// One of the two icons stays on (settings.normalize): the other's
	// switch is locked on, with a note saying why.
	menuNote, dockNote := "", ""
	if !g.ShowInDock {
		menuNote = i18n.T("Required while the Dock icon is off.")
	}
	if !g.MenuBar {
		dockNote = i18n.T("Required while the menu bar icon is off.")
	}
	settingRowNote("menu-bar", i18n.T("Show in the menu bar"), menuNote, func() {
		sig := bindSig(a, &a.settingsForm.menuBar)
		ui.Switch(sig, "").Key("menu-bar-switch").Label(i18n.T("Show in the menu bar")).Disabled(!g.ShowInDock).OnChange(func() {
			on := sig.Peek()
			a.settingsForm.menuBar = on
			a.updateSettings(func(s *settings.Settings) { s.General.MenuBar = on })
		})
	})
	settingRow("close-to-tray", i18n.T("Keep running when the window closes"), "", func() {
		sig := bindSig(a, &a.settingsForm.closeToTray)
		ui.Switch(sig, "").Key("close-to-tray-switch").Label(i18n.T("Keep running when the window closes")).Disabled(!g.MenuBar && !g.ShowInDock).OnChange(func() {
			on := sig.Peek()
			a.settingsForm.closeToTray = on
			a.updateSettings(func(s *settings.Settings) { s.General.CloseToTray = on })
		})
	})
	settingRowNoteTip("show-in-dock", i18n.T("Show icon in Dock"), i18n.T("Off: the icon shows only while the window is open."), dockNote, func() {
		sig := bindSig(a, &a.settingsForm.showInDock)
		ui.Switch(sig, "").Key("show-in-dock-switch").Label(i18n.T("Show icon in Dock")).Disabled(!g.MenuBar).OnChange(func() {
			on := sig.Peek()
			a.settingsForm.showInDock = on
			a.updateSettings(func(s *settings.Settings) { s.General.ShowInDock = on })
		})
	})
	settingRow("open-at-login", i18n.T("Open at login"), "", func() {
		sig := bindSig(a, &a.settingsForm.openAtLogin)
		ui.Switch(sig, "").Key("open-at-login-switch").Label(i18n.T("Open at login")).OnChange(func() {
			on := sig.Peek()
			a.settingsForm.openAtLogin = on
			a.updateSettings(func(s *settings.Settings) { s.General.LaunchAtLogin = on })
		})
	})

	sectionTitle(i18n.T("Getting started"))
	a.onboardingRow() // onboarding.go
}

// setMainLanguage sets the main language (a lang code, "" = the app's)
// and takes it off the other languages.
func (a *app) setMainLanguage(code string) {
	a.updateSettings(func(s *settings.Settings) {
		s.General.MainLanguage = code
		s.General.OtherLanguages = withoutLanguage(s.General.OtherLanguages, session.MainLanguage(*s, i18n.Locale()))
	})
}

// otherLanguagesRow is General → Other languages: the languages the user
// mixes in, as chips with ×, and Add (a menu of the languages left).
func (a *app) otherLanguagesRow() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	main := lang.Canonical(session.MainLanguage(a.prefs, i18n.Locale()))
	others := withoutLanguage(a.prefs.General.OtherLanguages, main)
	settingRow("other-languages", i18n.T("Other languages"), i18n.T("Clean-up leaves words in these languages as they are."), func() {
		for _, code := range others {
			code := code
			label := uitext.LangLabel(code)
			ui.Row().Key("other-lang-"+code).Style(style.Gap(px(t, 2)), style.Align(style.Center), style.Padding(px(t, 2), px(t, 2), px(t, 2), px(t, 10)), style.Radius(px(t, radiusControl)), style.Background(k.Hover), style.NoShrink(true)).Children(func() {
				ui.Text(label).Style(style.FontSize(px(t, fsCaption)), style.SingleLine(true))
				b := ui.ButtonBase().Key("remove").Style(
					style.Width(px(t, 20)), style.Height(px(t, 20)),
					style.Align(style.Center), style.Justify(style.Center),
					style.Radius(px(t, radiusChip)),
					style.Hover(style.Background(k.Pressed)),
				).Label(i18n.T("Remove %s", label)).Tooltip(i18n.T("Remove"))
				b.Children(func() {
					ui.Icon(icons.Close.Linear).Style(style.Width(px(t, 12)), style.Height(px(t, 12)), style.TextColor(k.Text2))
				})
				b.OnClick(func() {
					a.updateSettings(func(s *settings.Settings) { s.General.OtherLanguages = withoutLanguage(s.General.OtherLanguages, code) })
				})
			})
		}
		var left []string
		for _, code := range mainLanguages {
			if lang.Canonical(code) != main && !slices.ContainsFunc(others, func(o string) bool { return lang.Canonical(o) == lang.Canonical(code) }) {
				left = append(left, code)
			}
		}
		if len(left) == 0 {
			return
		}
		dropButton(icons.Add, i18n.T("Add a language")).Style(style.NoShrink(true)).Menu(func(m *ui.Menu) {
			for _, code := range left {
				m.Item(uitext.LangLabel(code)).OnClick(func() {
					a.updateSettings(func(s *settings.Settings) {
						if !slices.Contains(s.General.OtherLanguages, code) {
							s.General.OtherLanguages = append(slices.Clone(s.General.OtherLanguages), code)
						}
					})
				})
			}
		})
	})
}

// withoutLanguage is list without code (in any spelling: "zh", "zh-Hans").
func withoutLanguage(list []string, code string) []string {
	c := lang.Canonical(code)
	return slices.DeleteFunc(slices.Clone(list), func(x string) bool { return x == code || c != "" && lang.Canonical(x) == c })
}

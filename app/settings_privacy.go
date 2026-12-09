package main

// Settings → Privacy: nothing leaves this Mac (the models run here; the
// network is for update checks and model downloads only), and what
// VoxtMini keeps here: the history, its recordings, the text in the logs.
// Where the recordings go and how long the history keeps entries are in
// the History settings dialog (history_settings.go), which a row opens.

import (
	"context"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/settings"
)

func (a *app) privacySettings() {
	c := ui.Current()
	t := curTheme(c)
	sectionTitle(i18n.T("Your data"))
	ui.Column().Key("priv-list").Style(style.Gap(px(t, sp1))).Children(func() {
		for _, s := range []string{
			i18n.T("Recordings and text stay on this Mac, unless you choose a remote service for a feature."),
			i18n.T("Online only for updates, model downloads and the remote services you choose."),
			i18n.T("The browser tab's address only picks App enhancement rules; no model sees it."),
			i18n.T("No usage data, crash reports or identifiers are collected."),
		} {
			ui.Text("• "+s).Style(style.FontSize(px(t, fsCaption)), style.TextColor(style.Palette.TextMuted))
		}
	})

	sectionTitle(i18n.T("Kept on this Mac"))
	settingRow("priv-history", i18n.T("Keep a history"), "", func() {
		sig := bindSig(a, &a.settingsForm.keepHistory)
		ui.Switch(sig, "").Key("priv-history").Label(i18n.T("Save each result")).OnChange(func() {
			on := sig.Peek()
			a.settingsForm.keepHistory = on
			a.updateSettings(func(s *settings.Settings) {
				s.Privacy.KeepHistory = on
				if !on {
					s.Privacy.KeepAudio = false
				}
			})
		})
	})
	settingRow("priv-audio", i18n.T("Keep the recordings"), i18n.T("Off: only failed recordings are kept, for 7 days, to retry."), func() {
		sig := bindSig(a, &a.settingsForm.keepAudio)
		ui.Switch(sig, "").Key("priv-audio").Label(i18n.T("Save each recording")).Disabled(!a.prefs.Privacy.KeepHistory).OnChange(func() {
			on := sig.Peek()
			a.settingsForm.keepAudio = on
			a.updateSettings(func(s *settings.Settings) { s.Privacy.KeepAudio = on })
		})
	})
	settingRow("priv-hist-settings", i18n.T("History settings"), "", func() {
		ui.Button(i18n.T("Open")).Key("priv-hist-settings").OnClick(func() {
			a.showHistorySettings()
		})
	})
	settingRow("priv-clear", i18n.T("Clear the history"), i18n.T("Recordings too. The dictionary and settings stay."), func() {
		ui.Button(i18n.T("Clear")).Key("priv-clear").OnClick(func() {
			a.clearHistoryAsk = true
			a.bump()
		})
	})

	sectionTitle(i18n.T("Logs"))
	settingRow("priv-log-text", i18n.T("Write text to the log"), i18n.T("Your words go into the log. Turn it on only to report a problem."), func() {
		sig := bindSig(a, &a.settingsForm.logText)
		ui.Switch(sig, "").Key("priv-log-text").Label(i18n.T("Log what was said")).OnChange(func() {
			on := sig.Peek()
			a.settingsForm.logText = on
			a.updateSettings(func(s *settings.Settings) { s.Privacy.LogText = on })
		})
	})
	a.clearHistoryDialog()
}

// clearHistoryDialog confirms Clear the history.
func (a *app) clearHistoryDialog() {
	c := ui.Current()
	t := curTheme(c)
	askSig := bindSig(a, &a.clearHistoryAsk)
	modal(askSig, func() {
		ui.Text(i18n.T("Clear the history?")).Style(style.FontWeight(style.Bold))
		ui.Text(i18n.T("Every transcription, translation and rewrite, and their recordings, are deleted. This cannot be undone.")).Style(style.Width(px(t, 380)))
		ui.Row().Style(style.Gap(px(t, sp2)), style.Justify(style.End)).Children(func() {
			ui.Button(i18n.T("Cancel")).Key("priv-clear-cancel").AutoFocus().OnClick(func() {
				a.clearHistoryAsk = false
				askSig.Set(false)
			})
			recordButton(i18n.T("Delete the history")).Key("priv-clear-confirm").OnClick(func() {
				a.clearHistoryAsk = false
				askSig.Set(false)
				a.clearHistory()
			})
		})
	})
}

// clearHistory deletes every history entry, in the background.
func (a *app) clearHistory() {
	h := a.lib.store.History()
	a.async(func() {
		n, err := h.DeleteAll(context.Background(), "")
		a.post(func() {
			if err != nil {
				a.toast(i18n.T("Could not clear the history: %v", err))
				return
			}
			a.toast(i18n.N(n, "Deleted %d entry", "Deleted %d entries", n))
			a.historyChanged() // history_page.go
		})
	})
}

package main

// Settings → Integrations (/settings/integrations): segmented tabs for
// MCP (settings_integrations_mcp.go) and External trigger (main toggle, URL
// sub-toggle, quick reference for voxtmini-ctl, example URL, and current
// microphones with UID copy buttons).

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/ctlbridge"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/settings"
)

const exampleTriggerURL = "voxtmini://trigger/transcribe?action=toggle&device=<uid>"

func (a *app) integrationsSettings() {
	c := ui.Current()
	t := curTheme(c)
	tabSig := bindSig(a, &a.integTab)
	segmentedFit(tabSig, i18n.T("MCP"), i18n.T("External trigger")).Key("integ-tabs").OnChange(func() {
		a.integTab = tabSig.Peek()
		a.bump()
	})
	ui.Column().Key("integ-body").Style(style.Gap(px(t, sp4))).Children(func() {
		if a.integTab == 0 {
			a.integrationsMCPTab()
		} else {
			a.integrationsTriggerTab()
		}
	})
}

func (a *app) integrationsTriggerTab() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)

	settingRow("integ-trig-on", i18n.T("Allow external apps to trigger"),
		i18n.T("Let companion apps, Shortcuts or scripts start Transcribe, Translate or Rewrite with a chosen microphone."),
		func() {
			sig := bindSig(a, &a.settingsForm.triggerEnabled)
			ui.Switch(sig, "").Key("integ-trig-on").Label(i18n.T("Allow external apps to trigger")).OnChange(func() {
				on := sig.Peek()
				a.settingsForm.triggerEnabled = on
				a.updateSettings(func(s *settings.Settings) { s.Trigger.Enabled = on })
			})
		})

	settingRow("integ-trig-url", i18n.T("Allow URL triggers"),
		i18n.T("Accept voxtmini://trigger links from other apps."),
		func() {
			sig := bindSig(a, &a.settingsForm.triggerAllowURL)
			ui.Switch(sig, "").Key("integ-trig-url").
				Label(i18n.T("Allow URL triggers")).
				Disabled(!a.prefs.Trigger.Enabled).OnChange(func() {
				on := sig.Peek()
				a.settingsForm.triggerAllowURL = on
				a.updateSettings(func(s *settings.Settings) { s.Trigger.AllowURL = &on })
			})
		})

	sectionTitle(i18n.T("Quick reference"))
	copyRefRow("integ-ctl-path", i18n.T("CLI path"), ctlbridge.CtlPath(a.resourcesDir), a.toast)
	copyRefRow("integ-url-example", i18n.T("Example URL"), exampleTriggerURL, a.toast)

	ui.Row().Style(style.Align(style.Center), style.Gap(px(t, sp2))).Children(func() {
		sectionTitle(i18n.T("Microphones"))
		ui.Spacer()
		iconButton(icons.Refresh, i18n.T("Refresh")).OnClick(func() {
			a.loadDevices()
		})
	})
	if len(a.audio.devices) == 0 {
		ui.Text(i18n.T("No microphones detected")).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text2))
		return
	}
	card().Style(style.Padding(px(t, sp2), px(t, sp3)), style.Gap(px(t, sp2))).Children(func() {
		for i, d := range a.audio.devices {
			if i > 0 {
				ui.Divider()
			}
			ui.Row().Key(fmt.Sprintf("integ-mic-%d", i)).Style(style.Align(style.Center), style.Gap(px(t, sp2))).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(px(t, 2))).Children(func() {
					label := d.Name
					if d.Default {
						label += " · " + i18n.T("Default")
					}
					truncText(label).Style(style.FontSize(px(t, fsBody)))
					truncText(d.ID).Style(style.FontSize(px(t, fsMicro)), style.TextColor(k.Text2))
				})
				ui.Button(i18n.T("Copy UID")).Key(fmt.Sprintf("integ-mic-copy-%d", i)).Style(style.NoShrink(true)).OnClick(func() {
					c.WriteClipboard(d.ID)
					a.toast(i18n.T("Copied"))
				})
			})
		}
	})
}

func copyRefRow(key, label, value string, toast func(string)) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	ui.Column().Key(key).Style(style.Gap(px(t, sp1))).Children(func() {
		caption(label)
		ui.Row().Style(style.Align(style.Center), style.Gap(px(t, sp2)), style.Padding(px(t, sp1), px(t, sp2)), style.Radius(px(t, radiusControl)), style.Background(k.Subtle), style.BorderWidth(1), style.BorderColor(k.Line)).Children(func() {
			truncText(value).Style(style.FontSize(px(t, fsMicro)), style.TextColor(k.Text2), style.Grow(1))
			ui.Button(i18n.T("Copy")).Key(key + "-copy").Style(style.NoShrink(true)).OnClick(func() {
				c.WriteClipboard(value)
				toast(i18n.T("Copied"))
			})
		})
	})
}

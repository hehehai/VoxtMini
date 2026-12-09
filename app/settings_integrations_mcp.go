package main

// Settings → Integrations → MCP tab: enable toggle with first-time privacy
// confirmation, live status & self-test, permission scopes, one-click agent
// & skill setup with diff preview, connected agents, and audit records.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/agentsetup"
	"github.com/hehehai/VoxtMini/internal/ctlbridge"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/mcp"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

func (a *app) integrationsMCPTab() {
	a.mcpMainAndStatus()
	a.mcpPermissionsCard()
	a.mcpConnectAgentsCard()
	a.mcpKnownAgentsCard()
	a.mcpAuditCard()
	a.mcpEnableConfirmDialog()
	a.mcpPreviewDialog()
}

func (a *app) mcpMainAndStatus() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)

	settingRow("integ-mcp-on", i18n.T("Enable MCP server"),
		i18n.T("Local Unix socket only; no network port is opened."),
		func() {
			sig := bindSig(a, &a.settingsForm.mcpEnabled)
			ui.Switch(sig, "").Key("integ-mcp-on").Label(i18n.T("Enable MCP server")).OnChange(func() {
				on := sig.Peek()
				if on && !a.prefs.MCP.Acknowledged {
					a.settingsForm.mcpEnabled = false
					sig.Set(false)
					a.mcpEnableAsk = true
					a.bump()
					return
				}
				a.settingsForm.mcpEnabled = on
				a.updateSettings(func(s *settings.Settings) { s.MCP.Enabled = on })
			})
		})

	on := a.prefs.MCP.Enabled
	serving := on && a.mcpSrv != nil && a.mcpSrv.Serving()
	statusColor := k.Text3
	statusText := i18n.T("Off")
	if serving {
		statusColor = k.Success
		statusText = i18n.N(
			len(a.mcpLive),
			"Running · local socket · %d agent connected",
			"Running · local socket · %d agents connected",
			len(a.mcpLive),
		)
	} else if on {
		statusColor = k.Warning
		statusText = i18n.T("Starting…")
	}

	ui.Row().Key("integ-mcp-status").Style(style.Align(style.Center), style.Gap(px(t, sp2)), style.Padding(px(t, sp2), px(t, sp3)), style.Radius(px(t, radiusControl)), style.Background(k.Subtle), style.BorderWidth(1), style.BorderColor(k.Line)).
		Children(func() {
			statusDot(statusColor)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(px(t, 2))).Children(func() {
				truncText(statusText).Style(style.FontSize(px(t, fsCaption)))
				if a.mcpTestText != "" {
					col := k.Success
					if a.mcpTestErr {
						col = k.Danger
					}
					truncText(a.mcpTestText).Style(style.FontSize(px(t, fsMicro)), style.TextColor(col))
				}
			})
			btnLabel := i18n.T("Test connection")
			if a.mcpTestBusy {
				btnLabel = i18n.T("Testing…")
			}
			ui.Button(btnLabel).Key("integ-mcp-test").Disabled(!on || a.mcpTestBusy).Style(style.NoShrink(true)).OnClick(func() {
				a.runMCPSelfTest()
			})
		})
}

func (a *app) mcpPermissionsCard() {
	c := ui.Current()
	t := curTheme(c)
	on := a.prefs.MCP.Enabled

	sectionTitle(i18n.T("Permissions"))
	card().Style(style.Padding(px(t, sp2), px(t, sp3)), style.Gap(px(t, sp2))).Children(func() {
		a.mcpPermCheck("integ-mcp-perm-read", &a.settingsForm.mcpRead,
			i18n.T("Read"),
			i18n.T("Read status, history, dictionary, app groups, models and microphones. API keys are never exposed."),
			true, nil)

		a.mcpPermCheck("integ-mcp-perm-manage", &a.settingsForm.mcpManage,
			i18n.T("Manage dictionary, history & rules"),
			i18n.T("Add, edit or delete terms, categories, app groups, or delete individual history entries."),
			!on, func(v bool) {
				a.updateSettings(func(s *settings.Settings) { s.MCP.AllowManage = v })
			})

		a.mcpPermCheck("integ-mcp-perm-local", &a.settingsForm.mcpLocalModels,
			i18n.T("Call local models"),
			i18n.T("Invoke installed local speech and language models (including Apple models) for transcription, translation, rewrite or chat."),
			!on, func(v bool) {
				a.updateSettings(func(s *settings.Settings) {
					s.MCP.AllowLocalModels = v
					if !v {
						s.MCP.AllowRemoteModels = false
					}
				})
			})

		a.mcpPermCheck("integ-mcp-perm-remote", &a.settingsForm.mcpRemoteModels,
			i18n.T("Allow remote models"),
			i18n.T("Allow agents to call configured remote model services. Audio or text will leave this Mac."),
			!on || !a.prefs.MCP.AllowLocalModels, func(v bool) {
				a.updateSettings(func(s *settings.Settings) { s.MCP.AllowRemoteModels = v })
			})

		a.mcpPermCheck("integ-mcp-perm-trigger", &a.settingsForm.mcpTrigger,
			i18n.T("Trigger recording sessions"),
			i18n.T("Start, stop, toggle or cancel a recording session and inspect session state."),
			!on, func(v bool) {
				a.updateSettings(func(s *settings.Settings) { s.MCP.AllowTrigger = v })
			})
	})
}

func (a *app) mcpPermCheck(key string, val *bool, label, tip string, disabled bool, onChange func(bool)) {
	c := ui.Current()
	t := curTheme(c)
	sig := bindSig(a, val)
	ui.Row().Key(key+"-row").Style(style.Align(style.Center), style.Gap(px(t, sp2))).Children(func() {
		ui.Checkbox(sig, "").Key(key).Label(label).Disabled(disabled).OnChange(func() {
			v := sig.Peek()
			*val = v
			if onChange != nil {
				onChange(v)
			}
		})
		labelTip(ui.Text(label).Style(style.FontSize(px(t, fsBody))), label, px(t, fsBody), 400, tip)
	})
}

func (a *app) mcpConnectAgentsCard() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)

	ui.Row().Style(style.Align(style.Center), style.Gap(px(t, sp2))).Children(func() {
		sectionTitle(i18n.T("Connect agents"))
		ui.Spacer()
		iconButton(icons.Refresh, i18n.T("Refresh")).OnClick(func() {
			a.loadMCPSetup()
		})
	})

	ctlPath := ctlbridge.CtlPath(a.resourcesDir)
	cmd := agentsetup.DefaultCommand(ctlPath)

	card().Style(style.Padding(px(t, sp2), px(t, sp3)), style.Gap(px(t, sp2))).Children(func() {
		for i, cl := range a.mcpClients {
			if i > 0 {
				ui.Divider()
			}
			status := i18n.T("Not detected")
			statusCol := k.Text3
			if cl.Configured {
				status = i18n.T("Configured")
				statusCol = k.Success
			} else if cl.Installed {
				status = i18n.T("Detected")
				statusCol = k.Text2
			}
			ui.Row().Key("integ-mcp-cl-"+cl.ID).Style(style.Align(style.Center), style.Gap(px(t, sp2))).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(px(t, 2))).Children(func() {
					truncText(cl.Name).Style(style.FontSize(px(t, fsBody)))
					truncText(status).Style(style.FontSize(px(t, fsMicro)), style.TextColor(statusCol))
				})
				addLabel := i18n.T("Add")
				if cl.Configured {
					addLabel = i18n.T("Update")
				}
				ui.Button(addLabel).Key("integ-mcp-add-" + cl.ID).Style(style.NoShrink(true)).OnClick(func() {
					a.openMCPConfigPreview(cl.ID, cl.Name, cmd)
				})
				ui.Button(i18n.T("Copy")).Key("integ-mcp-copy-" + cl.ID).Style(style.NoShrink(true)).OnClick(func() {
					c.WriteClipboard(mcpConfigSnippet(cl.ID, cmd))
					a.toast(i18n.T("Copied"))
				})
			})
		}

		if len(a.mcpClients) > 0 {
			ui.Divider()
		}
		a.mcpSkillRow()
	})
}

func (a *app) mcpSkillRow() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)

	anyInstalled, allCurrent := false, true
	var targets []agentsetup.SkillTarget
	for _, st := range a.mcpSkills {
		if st.Found || st.Installed {
			targets = append(targets, st)
		}
		if st.Installed {
			anyInstalled = true
			if !st.Current {
				allCurrent = false
			}
		} else if st.Found {
			allCurrent = false
		}
	}
	status := i18n.T("Not installed")
	statusCol := k.Text3
	btnLabel := i18n.T("Install")
	if anyInstalled && allCurrent {
		status = i18n.T("Up to date")
		statusCol = k.Success
		btnLabel = i18n.T("Reinstall")
	} else if anyInstalled {
		status = i18n.T("Update available")
		statusCol = k.Warning
		btnLabel = i18n.T("Update")
	}

	ui.Row().Key("integ-mcp-skill").Style(style.Align(style.Center), style.Gap(px(t, sp2))).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(px(t, 2))).Children(func() {
			labelTip(ui.Text(i18n.T("VoxtMini skill")).Style(style.FontSize(px(t, fsBody))),
				i18n.T("VoxtMini skill"), px(t, fsBody), 400,
				i18n.T("Installs SKILL.md so agents know how to use VoxtMini's tools cleanly."))
			truncText(status).Style(style.FontSize(px(t, fsMicro)), style.TextColor(statusCol))
		})
		ui.Button(btnLabel).Key("integ-mcp-skill-install").Style(style.NoShrink(true)).OnClick(func() {
			a.installMCPSkills(targets)
		})
	})
}

func (a *app) mcpKnownAgentsCard() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)

	sectionTitle(i18n.T("Connected agents"))
	liveSet := make(map[string]mcp.Client, len(a.mcpLive))
	for _, l := range a.mcpLive {
		liveSet[l.Key] = l
	}

	type item struct {
		key    string
		name   string
		live   bool
		grants string
	}
	seen := map[string]bool{}
	var items []item
	for _, cl := range a.prefs.MCP.Clients {
		seen[cl.Key] = true
		name := cl.App
		if name == "" {
			name = cl.Name
		}
		if name == "" {
			name = filepath.Base(cl.Path)
		}
		var gs []string
		if cl.AlwaysManage {
			gs = append(gs, i18n.T("Manage"))
		}
		if cl.AlwaysModels {
			gs = append(gs, i18n.T("Models"))
		}
		if cl.AlwaysTrigger {
			gs = append(gs, i18n.T("Trigger"))
		}
		_, live := liveSet[cl.Key]
		items = append(items, item{
			key:    cl.Key,
			name:   name,
			live:   live,
			grants: strings.Join(gs, " · "),
		})
	}
	for _, l := range a.mcpLive {
		if seen[l.Key] {
			continue
		}
		items = append(items, item{key: l.Key, name: l.Display(), live: true})
	}

	if len(items) == 0 {
		ui.Text(i18n.T("No agents connected yet.")).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text2))
		return
	}
	card().Style(style.Padding(px(t, sp2), px(t, sp3)), style.Gap(px(t, sp2))).Children(func() {
		for i, it := range items {
			if i > 0 {
				ui.Divider()
			}
			ui.Row().Key(fmt.Sprintf("integ-mcp-ag-%d", i)).Style(style.Align(style.Center), style.Gap(px(t, sp2))).Children(func() {
				if it.live {
					statusDot(k.Success)
				} else {
					statusDot(k.Text3)
				}
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(px(t, 2))).Children(func() {
					truncText(it.name).Style(style.FontSize(px(t, fsBody)))
					sub := i18n.T("Connected")
					if !it.live {
						sub = i18n.T("Allowed")
					}
					if it.grants != "" {
						sub += " · " + it.grants
					}
					truncText(sub).Style(style.FontSize(px(t, fsMicro)), style.TextColor(k.Text2))
				})
				ui.Button(i18n.T("Ask again")).Key(fmt.Sprintf("integ-mcp-ask-%d", i)).Style(style.NoShrink(true)).OnClick(func() {
					a.askAgainMCPClient(it.key)
					a.toast(i18n.T("Will ask again"))
				})
				ui.Button(i18n.T("Forget")).Key(fmt.Sprintf("integ-mcp-forget-%d", i)).Style(style.NoShrink(true)).OnClick(func() {
					a.forgetMCPClient(it.key)
				})
			})
		}
	})
}

func (a *app) mcpAuditCard() {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)

	ui.Row().Style(style.Align(style.Center), style.Gap(px(t, sp2))).Children(func() {
		sectionTitle(i18n.T("Records"))
		ui.Spacer()
		iconButton(icons.Refresh, i18n.T("Refresh")).OnClick(func() {
			a.loadMCPAudit()
		})
		ui.Button(i18n.T("Clear")).Key("integ-mcp-audit-clear").Disabled(len(a.mcpAuditRows) == 0).Style(style.NoShrink(true)).OnClick(func() {
			a.clearMCPAudit()
		})
	})

	if len(a.mcpAuditRows) == 0 {
		ui.Text(i18n.T("No records yet.")).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text2))
		return
	}

	filtSig := bindSig(a, &a.mcpAuditFilt)
	searchField("integ-mcp-audit-filter", filtSig, i18n.T("Filter by agent, tool or result"), 0).OnChange(func() {
		a.mcpAuditFilt = filtSig.Peek()
		a.bump()
	})

	q := strings.ToLower(strings.TrimSpace(a.mcpAuditFilt))
	var shown []store.MCPCall
	for _, r := range a.mcpAuditRows {
		if q != "" &&
			!strings.Contains(strings.ToLower(r.ClientName), q) &&
			!strings.Contains(strings.ToLower(r.Tool), q) &&
			!strings.Contains(strings.ToLower(r.Result), q) {
			continue
		}
		shown = append(shown, r)
		if len(shown) >= 20 {
			break
		}
	}

	card().Style(style.Padding(px(t, sp2), px(t, sp3)), style.Gap(px(t, sp1))).Children(func() {
		if len(shown) == 0 {
			ui.Text(i18n.T("No matching records.")).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text2))
			return
		}
		for i, r := range shown {
			if i > 0 {
				ui.Divider()
			}
			resCol := k.Success
			if r.Result != "ok" {
				resCol = k.Danger
			}
			ui.Row().Key(fmt.Sprintf("integ-mcp-rec-%d", i)).Style(style.Align(style.Center), style.Gap(px(t, sp2))).Children(func() {
				ui.Text(r.At.Format("15:04:05")).Style(style.FontSize(px(t, fsMicro)), style.TextColor(k.Text3), style.NoShrink(true))
				truncText(r.ClientName).Style(style.FontSize(px(t, fsCaption)), style.Width(px(t, 110)), style.NoShrink(true))
				truncText(r.Tool).Style(style.FontSize(px(t, fsCaption)), style.Grow(1), style.MinWidth(0))
				ui.Text(r.Result).Style(style.FontSize(px(t, fsMicro)), style.TextColor(resCol), style.NoShrink(true))
				ui.Textf("%d ms", r.DurationMS).Style(style.FontSize(px(t, fsMicro)), style.TextColor(k.Text3), style.NoShrink(true))
			})
		}
	})
}

func (a *app) mcpEnableConfirmDialog() {
	c := ui.Current()
	if !a.mcpEnableAsk {
		return
	}
	k := tok(curTheme(c))
	askSig := bindSig(a, &a.mcpEnableAsk)
	dialogFrame("integ-mcp-confirm", askSig, i18n.T("Enable MCP server?"), "", 440, func() {
		ui.Text(i18n.T("Data read by connected AI agents is sent to their own model providers. VoxtMini only listens on a local Unix socket and never opens a network port.")).Style(style.TextColor(k.Text2))
	}, func() {
		ui.Spacer()
		ui.Button(i18n.T("Cancel")).Key("integ-mcp-confirm-cancel").OnClick(func() {
			a.mcpEnableAsk = false
			askSig.Set(false)
			a.bump()
		})
		primaryButton(i18n.T("Enable")).Key("integ-mcp-confirm-enable").OnClick(func() {
			a.mcpEnableAsk = false
			askSig.Set(false)
			a.updateSettings(func(s *settings.Settings) {
				s.MCP.Acknowledged = true
				s.MCP.Enabled = true
			})
		})
	})
}

func (a *app) mcpPreviewDialog() {
	c := ui.Current()
	if !a.mcpPrevOpen {
		return
	}
	t := curTheme(c)
	k := tok(t)
	title := i18n.T("Configure %s", a.mcpPrevTitle)
	prevSig := bindSig(a, &a.mcpPrevOpen)
	dialogFrame("integ-mcp-preview", prevSig, title, a.mcpPrev.Path, 500, func() {
		if a.mcpPrevErr != "" {
			ui.Text(a.mcpPrevErr).Style(style.TextColor(k.Danger), style.FontSize(px(t, fsCaption)))
			return
		}
		if !a.mcpPrev.Changes {
			ui.Text(i18n.T("Already up to date.")).Style(style.TextColor(k.Text2))
			return
		}
		ui.Text(i18n.T("A backup will be saved next to the existing file.")).Style(style.FontSize(px(t, fsCaption)), style.TextColor(k.Text2))
		ui.ScrollView().Key("integ-mcp-diff-scroll").Style(style.MaxHeight(px(t, 220)), style.Padding(px(t, sp2)), style.Radius(px(t, radiusControl)), style.Background(k.Subtle), style.BorderWidth(1), style.BorderColor(k.Line)).
			Children(func() {
				ui.Text(a.mcpPrev.Diff).Style(style.FontSize(px(t, fsMicro))).Selectable()
			})
	}, func() {
		ui.Spacer()
		ui.Button(i18n.T("Cancel")).Key("integ-mcp-prev-cancel").OnClick(func() {
			a.mcpPrevOpen = false
		})
		if a.mcpPrevErr == "" && a.mcpPrev.Changes {
			primaryButton(i18n.T("Apply")).OnClick(func() {
				clientID := a.mcpPrevClient
				cmd := agentsetup.DefaultCommand(ctlbridge.CtlPath(a.resourcesDir))
				a.mcpPrevOpen = false
				a.applyMCPConfig(clientID, cmd)
			})
		}
	})
}

func (a *app) openMCPConfigPreview(clientID, name string, cmd agentsetup.Command) {
	a.mcpPrevClient = clientID
	a.mcpPrevTitle = name
	a.mcpPrevErr = ""
	a.mcpPrev = agentsetup.PreviewResult{}
	a.async(func() {
		home, err := os.UserHomeDir()
		if err != nil {
			a.post(func() {
				a.mcpPrevErr = err.Error()
				a.mcpPrevOpen = true
			})
			return
		}
		prev, err := agentsetup.Preview(home, clientID, cmd)
		a.post(func() {
			a.mcpPrev = prev
			if err != nil {
				a.mcpPrevErr = err.Error()
			}
			a.mcpPrevOpen = true
		})
	})
}

func (a *app) applyMCPConfig(clientID string, cmd agentsetup.Command) {
	a.async(func() {
		home, err := os.UserHomeDir()
		if err != nil {
			a.post(func() { a.toast(err.Error()) })
			return
		}
		_, err = agentsetup.Write(home, clientID, cmd)
		a.post(func() {
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.toast(i18n.T("Configuration updated"))
			a.loadMCPSetup()
		})
	})
}

func (a *app) installMCPSkills(targets []agentsetup.SkillTarget) {
	ver := a.version
	a.async(func() {
		home, err := os.UserHomeDir()
		if err != nil {
			a.post(func() { a.toast(err.Error()) })
			return
		}
		dirs := make([]string, 0, len(targets))
		for _, t := range targets {
			dirs = append(dirs, t.Dir)
		}
		if len(dirs) == 0 {
			dirs = []string{filepath.Join(home, ".agents", "skills", agentsetup.ServerName)}
		}
		skill := mcp.Skill(ver)
		for _, dir := range dirs {
			if err := agentsetup.InstallSkill(skill, dir); err != nil {
				a.post(func() { a.toast(err.Error()) })
				return
			}
		}
		a.post(func() {
			a.toast(i18n.T("Skill installed"))
			a.loadMCPSetup()
		})
	})
}

func mcpConfigSnippet(clientID string, cmd agentsetup.Command) string {
	if clientID == agentsetup.Codex {
		return fmt.Sprintf("[mcp_servers.voxtmini]\ncommand = %q\nargs = [%q]\n", cmd.Path, "mcp")
	}
	return fmt.Sprintf("{\n  \"mcpServers\": {\n    \"voxtmini\": {\n      \"command\": %q,\n      \"args\": [\"mcp\"]\n    }\n  }\n}\n", cmd.Path)
}

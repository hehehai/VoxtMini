package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/mcp"
	"github.com/hehehai/VoxtMini/internal/store"
)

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

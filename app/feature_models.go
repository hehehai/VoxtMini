package main

// A feature page's Models section and Transcribe's clean-up layers
// (feature_page.go).

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/local"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// ---- Models ----

func (a *app) featureModels(feature string) {
	c := ui.Current()
	t := curTheme(c)
	p := uitext.FeaturePrefix(feature)
	u := a.fui(feature)
	f := featureOf(a.prefs, feature)
	enhance := feature != hotkey.Transcribe || a.prefs.Features.Transcribe.Enhance
	// The installed local models, then the ready remote services
	// (internal/remote): a remote one only when the user picks it; not
	// those hidden on the Models page, but the current choice
	// (models_hide.go).
	allA, allL := a.installed(local.ASR), local.ForFeature(a.installed(local.LLM), feature)
	readyA, readyL := a.shownModels(allA, f.ASR), a.shownModels(allL, f.LLM)
	optsA, autoA := modelOptions(readyA, allA)
	optsL, autoL := modelOptions(readyL, allL)
	seen := strings.Join([]string{f.ASR, f.LLM, strings.Join(optsA, "\x00"), strings.Join(optsL, "\x00")}, "\x01")
	if u.svcSeen != seen {
		u.svcSeen = seen
		u.asr, u.llm = modelLabel(readyA, f.ASR, autoA), modelLabel(readyL, f.LLM, autoL)
	}
	sectionTitleTip(i18n.T("Models"), i18n.T("Automatic: the best installed local model. A remote service is used only if you choose it."))
	opened := false // one "Open Models" per page
	openModels := func() {
		if opened {
			return
		}
		opened = true
		ui.Button(i18n.T("Open Models")).Key(p + "-open-models").OnClick(func() {
			a.navigate(modelsPath)
		})
	}
	mA, okA := local.Choose(allA, f.ASR)
	mL, okL := local.Choose(allL, f.LLM)
	if !okA {
		switch feature {
		case hotkey.Translate:
			notice(p+"-no-asr", noticeInfo, i18n.T("No speech model: only selected text can be translated."), "", openModels, nil)
		case hotkey.Rewrite:
			notice(p+"-no-asr", noticeWarn, i18n.T("No speech model installed."), "", openModels, nil)
		default:
			notice(p+"-no-asr", noticeWarn, i18n.T("No speech model installed."), "", openModels, nil)
		}
	}
	if !okL {
		switch feature {
		case hotkey.Translate:
			notice(p+"-no-llm", noticeWarn, i18n.T("No language model installed."), "", openModels, nil)
		case hotkey.Rewrite:
			notice(p+"-no-llm", noticeWarn, i18n.T("No language model installed."), "", openModels, nil)
		}
	}
	var asrLabel, llmLabel string
	switch feature {
	case hotkey.Translate:
		asrLabel, llmLabel = i18n.T("Speech model for Translate"), i18n.T("Language model for Translate")
	case hotkey.Rewrite:
		asrLabel, llmLabel = i18n.T("Speech model for Rewrite"), i18n.T("Language model for Rewrite")
	default:
		asrLabel, llmLabel = i18n.T("Speech model for Transcribe"), i18n.T("Language model for Transcribe")
	}
	settingRow(p+"-asr", i18n.T("Speech recognition"), "", func() {
		asrSig := bindSig(a, &u.asr)
		ui.Select(asrSig, optsA).Key(p+"-asr-sel").Label(asrLabel).Style(style.Width(px(t, 260)), style.Shrink(1), style.MinWidth(px(t, 160))).Disabled(len(allA) == 0).OnChange(func() {
			v := asrSig.Get()
			u.asr = v
			id := modelID(optsA, readyA, v)
			a.updateSettings(func(s *settings.Settings) { setFeatureModel(s, local.ASR, feature, id) })
		})
	})
	if okA && mA.Remote {
		notice(p+"-remote-asr", noticeInfo, i18n.T("Your recordings are sent to %s to be recognised.", modelChoice(mA)), "", nil, nil)
	}
	settingRow(p+"-llm", i18n.T("Language model"), "", func() {
		llmSig := bindSig(a, &u.llm)
		ui.Select(llmSig, optsL).Key(p+"-llm-sel").Label(llmLabel).Style(style.Width(px(t, 260)), style.Shrink(1), style.MinWidth(px(t, 160))).
			Disabled(len(allL) == 0 || !enhance).OnChange(func() {
			v := llmSig.Get()
			u.llm = v
			id := modelID(optsL, readyL, v)
			a.updateSettings(func(s *settings.Settings) { setFeatureModel(s, local.LLM, feature, id) })
		})
	})
	if okL && mL.Remote && enhance {
		notice(p+"-remote-llm", noticeInfo, i18n.T("Recognised and selected text is sent to %s.", modelChoice(mL)), "", nil, nil)
	}
	if feature == hotkey.Transcribe && !okL && enhance {
		notice("tr-no-llm", noticeInfo, i18n.T("No language model: the text is typed as recognised."), "", openModels, nil)
	}
}

// modelChoice is how a select names a model: a local model's name, a
// remote service's name and model.
func modelChoice(m local.Model) string {
	if m.Remote {
		return i18n.T("%s · %s (remote)", m.Name, m.Detail)
	}
	return m.Name
}

// modelOptions are a model select's labels: "Automatic: X" (the
// recommended local model of all, hidden or not: hiding changes no
// choice), then the models of ready (the installed models and the ready
// remote services the select offers).
func modelOptions(ready, all []local.Model) (opts []string, auto string) {
	auto = i18n.T("Automatic")
	if m, ok := local.Choose(all, ""); ok {
		auto = i18n.T("Automatic: %s", m.Name)
	}
	opts = []string{auto}
	for _, m := range ready {
		opts = append(opts, modelChoice(m))
	}
	return opts, auto
}

// modelLabel is the select's label of the model id ("" automatic).
func modelLabel(ready []local.Model, id, auto string) string {
	for _, m := range ready {
		if m.ID == id {
			return modelChoice(m)
		}
	}
	return auto
}

// modelID is the id a select's label stands for, "" for automatic.
func modelID(opts []string, ready []local.Model, label string) string {
	if j := slices.Index(opts, label); j > 0 {
		return ready[j-1].ID
	}
	return ""
}

// ---- Clean-up ----

func (a *app) trEnhance() {
	sectionTitle(i18n.T("Clean-up"))
	f := &a.prefs.Features.Transcribe
	settingRow("tr-enhance", i18n.T("Clean up with a language model"),
		i18n.T("If the model fails or is slow, the recognised text is typed."), func() {
			sig := bindSig(a, &f.Enhance)
			ui.Switch(sig, "").Key("tr-enhance-switch").Label(i18n.T("Clean up with a language model")).OnChange(func() {
				on := sig.Get()
				f.Enhance = on
				a.updateSettings(func(s *settings.Settings) { s.Features.Transcribe.Enhance = on })
			})
		})
	settingRow("tr-cleanup", i18n.T("Basic clean-up"),
		i18n.T("Removes fillers, fixes punctuation, turns spoken \"comma\" or \"new line\" into marks."), func() {
			sig := bindSig(a, &f.Cleanup)
			ui.Switch(sig, "").Key("tr-cleanup-switch").Label(i18n.T("Basic clean-up")).Disabled(!f.Enhance).OnChange(func() {
				on := sig.Get()
				f.Cleanup = on
				a.updateSettings(func(s *settings.Settings) { s.Features.Transcribe.Cleanup = on })
			})
		})
	settingRow("tr-structure", i18n.T("Structure"),
		i18n.T("Lists for steps or items, paragraphs for a long text."), func() {
			sig := bindSig(a, &f.Structure)
			ui.Switch(sig, "").Key("tr-structure-switch").Label(i18n.T("Structure")).Disabled(!f.Enhance).OnChange(func() {
				on := sig.Get()
				f.Structure = on
				a.updateSettings(func(s *settings.Settings) { s.Features.Transcribe.Structure = on })
			})
		})
}

package main

import (
	"os"
	"path/filepath"

	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/omni"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// Keep the saved path for Forget even when the files have disappeared.
// Installed and the feature selectors read only the last successful check.
func (a *app) readyCustomASR() string {
	if dir := a.customReady.Load(); dir != nil {
		return *dir
	}
	return ""
}

// customASRSize is the size of the weights in dir, 0 when unknown: what
// loading them takes, as a catalogue model's size is.
func customASRSize(dir string) int64 {
	if dir == "" {
		return 0
	}
	fi, err := os.Stat(filepath.Join(dir, "model.safetensors"))
	if err != nil {
		return 0
	}
	return fi.Size()
}

// Check at startup and when returning to the app, alongside the catalogue.
func (a *app) refreshCustomASR() {
	dir := a.prefs.Models.CustomASRDir
	// A check of the same folder can keep serving it. A replacement
	// must never inherit the previous folder while validation runs.
	if dir != a.readyCustomASR() {
		a.customReady.Store(nil)
	}
	if dir == "" {
		return
	}
	a.async(func() {
		valid := omni.ValidCustomASR(dir)
		a.post(func() {
			if a.prefs.Models.CustomASRDir != dir {
				return
			}
			if valid {
				a.customReady.Store(&dir)
			} else {
				a.customReady.Store(nil)
			}
			a.checkModels()
		})
	})
}

// customASRRow links a folder in place. It never enters the family's
// downloads, claims or deletion flow.
func (a *app) customASRRow() {
	dir := a.prefs.Models.CustomASRDir
	help := i18n.T("Choose a trusted, quantized MLX Qwen3-ASR folder. Select it on a feature page to use it. Forgetting the folder keeps its files.")
	settingRowNoteTip("models-custom-asr", uitext.ModelName(models.ASRCustom), help, uitext.ShortPath(dir), func() {
		if dir != "" {
			uiButton(i18n.T("Forget folder")).Key("custom-asr-forget").OnClick(func() {
				// Sessions can ask for a model before the saved settings event arrives.
				a.customReady.Store(nil)
				a.updateSettings(func(s *settings.Settings) {
					s.Models.CustomASRDir = ""
					for _, feature := range []string{hotkey.Transcribe, hotkey.Translate, hotkey.Rewrite} {
						if f := featureSettings(s, feature); f.ASR == models.ASRCustom {
							f.ASR = ""
						}
					}
				})
			})
			return
		}
		uiButton(i18n.T("Choose folder")).Key("custom-asr-choose").Disabled(a.checkingASR).OnClick(func() {
			chooseFolder(a, i18n.T("Choose a Qwen3-ASR model folder"), i18n.T("Choose"), a.importCustomASR)
		})
	})
}

func (a *app) importCustomASR(dir string) {
	if a.checkingASR || a.prefs.Models.CustomASRDir != "" {
		return
	}
	a.checkingASR = true
	a.bump()
	a.async(func() {
		valid := omni.ValidCustomASR(dir)
		a.post(func() {
			a.checkingASR = false
			a.bump()
			if !valid {
				a.toast(i18n.T("Choose a quantized MLX Qwen3-ASR folder with config.json, model.safetensors and the tokenizer files."))
				return
			}
			a.updateSettings(func(s *settings.Settings) { s.Models.CustomASRDir = dir })
			a.toast(i18n.T("Select Custom Qwen3-ASR on a feature page to use it."))
		})
	})
}

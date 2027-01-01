package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/hehehai/VoxtMini/internal/hotkey"
	"github.com/hehehai/VoxtMini/internal/local"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/omni"
	"github.com/hehehai/VoxtMini/internal/omni/omnitest"
	"github.com/hehehai/VoxtMini/internal/settings"
)

func writeCustomASR(t *testing.T, dir string) {
	t.Helper()
	for name, data := range map[string]string{
		"config.json":           `{"model_type":"qwen3_asr","quantization":{"bits":4,"group_size":64},"thinker_config":{"audio_config":{"n_window":50},"text_config":{"hidden_size":1024}}}`,
		"tokenizer_config.json": `{"added_tokens_decoder":{"1":{}}}`,
		"model.safetensors":     "fixture", "merges.txt": "fixture", "vocab.json": "{}",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCustomASRFolder(t *testing.T) {
	log := fakeOmni(t, omnitest.Opts{})
	data := testDir(t)
	a, _, tt := newTestAppIn(t, data)
	tt.Resize(windowWidth, 3200)
	a.navigate(modelsPath + "/local")
	click(t, tt, "Advanced")
	dir := filepath.Join(t.TempDir(), "本地 ASR")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := chooseFolder
	chooseFolder = func(_ *app, _, _ string, then func(string)) { then(dir) }
	t.Cleanup(func() { chooseFolder = old })
	click(t, tt, "Choose folder")
	if a.settings.Get().Models.CustomASRDir != "" {
		t.Fatal("saved an empty folder")
	}
	writeCustomASR(t, dir)
	click(t, tt, "Choose folder")
	if a.settings.Get().Models.CustomASRDir != dir || models.ASRCustom != omni.ASRCustom {
		t.Fatal("folder was not linked to the custom model")
	}
	if _, ok := a.featureModel(local.ASR, hotkey.Transcribe); ok {
		t.Fatal("Automatic picked the custom folder")
	}
	if _, _, err := a.local.ASR(t.Context(), ""); !errors.Is(err, local.ErrNotInstalled) {
		t.Fatalf("Automatic: %v", err)
	}
	a.updateSettings(func(s *settings.Settings) { s.Features.Transcribe.ASR = models.ASRCustom })
	if m, ok := a.featureModel(local.ASR, hotkey.Transcribe); !ok || m.Name != "Custom Qwen3-ASR" {
		t.Fatalf("selection: %+v", m)
	}
	id, err := (mcpHost{a}).resolveModelID(local.ASR, models.ASRCustom, false)
	if err != nil || id != models.ASRCustom {
		t.Fatalf("explicit model: %q, %v", id, err)
	}
	if _, m, err := a.local.ASR(t.Context(), id); err != nil || m.ID != models.ASRCustom {
		t.Fatalf("open: %+v, %v", m, err)
	}
	eventually(t, "custom server", func() bool {
		return len(omnitest.Of(omnitest.Records(log), "launch")) != 0
	})
	launch := omnitest.Of(omnitest.Records(log), "launch")[0]
	if launch.Binary != omni.ServerQwen3ASR || !slices.Contains(launch.Args, dir) {
		t.Fatalf("launch: %+v", launch)
	}
	config := filepath.Join(dir, "config.json")
	if err := os.Rename(config, config+".away"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.local.ASR(t.Context(), models.ASRCustom); err == nil {
		t.Fatal("reopened an incomplete folder")
	}
	checkMissing := func() {
		t.Helper()
		list, err := (mcpHost{a}).ListModels(t.Context(), "speech")
		if err != nil || len(list) != 0 || a.settings.Get().Models.CustomASRDir != dir {
			t.Errorf("missing files: configured folder should remain without a ready model: %+v, %v", list, err)
		}
	}
	checkMissing()
	a.quit()
	a.lib.close()
	a, _, tt = newTestAppIn(t, data)
	checkMissing()
	if err := os.Rename(config+".away", config); err != nil {
		t.Fatal(err)
	}
	a.refreshCustomASR()
	if m, ok := a.featureModel(local.ASR, hotkey.Transcribe); !ok || m.ID != models.ASRCustom {
		t.Fatal("restored folder lost its explicit selection")
	}
	weights := filepath.Join(dir, "model.safetensors")
	if err := os.Rename(weights, weights+".away"); err != nil {
		t.Fatal(err)
	}
	a.refreshCustomASR()
	checkMissing()
	if err := os.Rename(weights+".away", weights); err != nil {
		t.Fatal(err)
	}
	tt.Resize(windowWidth, 3200)
	a.navigate(modelsPath + "/local")
	click(t, tt, "Advanced")
	click(t, tt, "Forget folder")
	if s := a.settings.Get(); s.Models.CustomASRDir != "" || s.Features.Transcribe.ASR != "" || len(a.installed(local.ASR)) != 0 {
		t.Fatal("folder or selection retained")
	}
	if _, err := os.Stat(filepath.Join(dir, "model.safetensors")); err != nil {
		t.Fatal("forgetting the folder removed its files")
	}
}

// speechList exposes only the installed models, without starting a server.
type speechList struct {
	local.NotInstalled
	list []local.Model
}

func (s speechList) Installed(local.Kind) []local.Model { return s.list }

func TestMCPAutomaticASR(t *testing.T) {
	custom := local.Model{Kind: local.ASR, ID: models.ASRCustom, Manual: true}
	remote := local.Model{Kind: local.ASR, ID: "remote:test", Remote: true}
	for _, tc := range []struct {
		list []local.Model
		want string
	}{
		{nil, ""},
		{[]local.Model{fakeASRModel}, fakeASRModel.ID},
		{[]local.Model{custom, remote}, ""},
		{[]local.Model{custom, fakeASRModel}, fakeASRModel.ID},
	} {
		h := mcpHost{&app{modelsState: modelsState{local: speechList{list: tc.list}}}}
		id, err := h.resolveModelID(local.ASR, "", true)
		if id != tc.want || (tc.want == "" && !errors.Is(err, local.ErrNotInstalled)) || (tc.want != "" && err != nil) {
			t.Errorf("automatic: got %q, %v, want %q", id, err, tc.want)
		}
		items, err := h.ListModels(t.Context(), "speech")
		if err != nil || len(items) != len(tc.list) {
			t.Fatalf("list: %v, %v", items, err)
		}
		for _, item := range items {
			if item.Default != (item.ID == tc.want) {
				t.Errorf("default: %+v, want %q", item, tc.want)
			}
		}
	}
}

func TestCustomASRFolderChange(t *testing.T) {
	a, _, tt := newTestApp(t)
	first, second := t.TempDir(), t.TempDir()
	writeCustomASR(t, first)
	writeCustomASR(t, second)
	a.importCustomASR(first)
	if a.readyCustomASR() != first {
		t.Fatal("first folder unavailable")
	}
	tt.Resize(windowWidth, 3200)
	a.navigate(modelsPath + "/local")
	click(t, tt, "Advanced")
	if hasExact(tt, "Choose folder") || !hasExact(tt, "Forget folder") {
		t.Fatal("a linked folder must be forgotten before choosing another")
	}
	a.importCustomASR(second)
	if a.settings.Get().Models.CustomASRDir != first {
		t.Fatal("picker replaced a linked folder")
	}

	// Hold the settings notification just as the window queue can.
	var pending []func()
	a.postQueue = func(fn func()) { pending = append(pending, fn) }
	click(t, tt, "Forget folder")
	a.postQueue = nil
	if a.settings.Get().Models.CustomASRDir != "" || len(pending) == 0 {
		t.Fatal("expected a saved removal with the notification pending")
	}
	if a.readyCustomASR() != "" || len(a.installed(local.ASR)) != 0 {
		t.Error("forgotten folder still available before the settings notification")
	}
	for _, fn := range pending {
		fn()
	}

	// Deliver validation callbacks out of order, including after removal.
	check := func(dir string) func() {
		t.Helper()
		a.prefs.Models.CustomASRDir = dir
		var reply func()
		a.postQueue = func(fn func()) { reply = fn }
		a.refreshCustomASR()
		a.postQueue = nil
		if reply == nil {
			t.Fatal("missing validation callback")
		}
		return reply
	}
	check(first)()
	lateFirst := check(first)
	secondReady := check(second)
	if a.readyCustomASR() != "" {
		t.Error("previous folder available during validation of its replacement")
	}
	secondReady()
	lateFirst()
	if a.readyCustomASR() != second {
		t.Fatal("late result replaced the second folder")
	}
	lateSecond := check(second)
	a.prefs.Models.CustomASRDir = ""
	a.refreshCustomASR()
	lateSecond()
	if a.readyCustomASR() != "" {
		t.Fatal("late result revived a forgotten folder")
	}
}

// TestCustomASRNotice: the user's own model alone leaves Automatic without
// a speech model, and the card says so until a feature uses it.
func TestCustomASRNotice(t *testing.T) {
	a, _, _ := newTestApp(t)
	dir := t.TempDir()
	writeCustomASR(t, dir)
	a.importCustomASR(dir)
	if a.readyCustomASR() != dir || customASRSize(dir) != int64(len("fixture")) || customASRSize("") != 0 {
		t.Fatal("folder not linked, or its size")
	}
	missing := func() bool { c := a.problemCode[problemModels]; return c == "asr" || c == "both" }
	if !missing() {
		t.Error("no card, though Automatic has no speech model")
	}
	a.updateSettings(func(s *settings.Settings) { s.Features.Translate.ASR = models.ASRCustom })
	if missing() {
		t.Error("the card stays, though Translate uses the folder")
	}
}

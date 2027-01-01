package omni

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidCustomASR(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "local ASR")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const config = `{"model_type":"qwen3_asr","quantization":{"bits":8,"group_size":64},"thinker_config":{"audio_config":{"n_window":50},"text_config":{"hidden_size":2048}}}`
	for _, name := range []string{"model.safetensors", "vocab.json", "merges.txt"} {
		write(name, "fixture")
	}
	write("tokenizer_config.json", `{"added_tokens_decoder":{"1":{}}}`)
	for _, bad := range []string{"{", "{}", strings.Replace(config, "qwen3_asr", "whisper", 1),
		strings.Replace(config, "quantization", "quantization_config", 1),
		strings.Replace(config, "audio_config", "wrong", 1), strings.Repeat(" ", 1<<20) + config} {
		write("config.json", bad)
		if ValidCustomASR(dir) {
			t.Fatal("accepted an incompatible config")
		}
	}
	write("config.json", config)
	if !ValidCustomASR(dir) || ValidCustomASR("relative") || ValidCustomASR("https://example.org/model") {
		t.Fatal("expected only the local folder")
	}
	write("tokenizer_config.json", "{}")
	if ValidCustomASR(dir) {
		t.Fatal("missing tokenizer.json")
	}
	write("tokenizer.json", `{"added_tokens":[]}`)
	if !ValidCustomASR(dir) {
		t.Fatal("new tokenizer layout")
	}
	write("model.safetensors", "")
	if ValidCustomASR(dir) {
		t.Fatal("empty weights")
	}
	if err := os.Remove(filepath.Join(dir, "merges.txt")); err != nil {
		t.Fatal(err)
	}
	write("model.safetensors", "fixture")
	if ValidCustomASR(dir) {
		t.Fatal("missing merges")
	}
}

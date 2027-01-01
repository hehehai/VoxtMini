package omni

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// ASRCustom uses the bundled Qwen3-ASR server without a Hub identity.
const ASRCustom = "asr.custom-qwen3"

// ValidCustomASR checks the single-file quantized MLX layout used by
// the catalogue. This is a preflight, not a check of tensor contents.
// Follow regular file links so a local Hub snapshot works in place.
func ValidCustomASR(dir string) bool {
	if !filepath.IsAbs(dir) {
		return false
	}
	regular := func(name string, limit int64) bool {
		fi, err := os.Stat(filepath.Join(dir, name))
		return err == nil && fi.Mode().IsRegular() && fi.Size() > 0 && (limit == 0 || fi.Size() <= limit)
	}
	for _, name := range []string{"model.safetensors", "vocab.json", "merges.txt"} {
		if !regular(name, 0) {
			return false
		}
	}
	read := func(name string, v any) bool {
		if !regular(name, 1<<20) {
			return false
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		return err == nil && json.Unmarshal(data, v) == nil
	}
	var c struct {
		Type  string `json:"model_type"`
		Quant struct {
			Bits  int    `json:"bits"`
			Group int    `json:"group_size"`
			Mode  string `json:"mode"`
		} `json:"quantization"`
		Thinker struct {
			Audio struct {
				Window int `json:"n_window"`
			} `json:"audio_config"`
			Text struct {
				Hidden int `json:"hidden_size"`
			} `json:"text_config"`
		} `json:"thinker_config"`
	}
	if !read("config.json", &c) || c.Type != kindQwen3ASR ||
		c.Thinker.Audio.Window <= 0 || c.Thinker.Text.Hidden <= 0 ||
		c.Quant.Group <= 0 || (c.Quant.Mode != "" && c.Quant.Mode != "affine") ||
		(c.Quant.Bits != 4 && c.Quant.Bits != 6 && c.Quant.Bits != 8) {
		return false
	}
	// common/tokenizer.cpp reads tokenizer.json only for newer layouts.
	var tokenizer struct {
		Added map[string]json.RawMessage `json:"added_tokens_decoder"`
	}
	return read("tokenizer_config.json", &tokenizer) &&
		(len(tokenizer.Added) > 0 || regular("tokenizer.json", 0))
}

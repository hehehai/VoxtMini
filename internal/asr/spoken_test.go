package asr

import (
	"testing"
	"time"
)

func TestSpoken(t *testing.T) {
	t.Parallel()
	for text, want := range map[string][2]int{ // tokens, units
		"嗯。": {0, 0}, "": {0, 0}, "Um, okay.": {1, 1}, "好的。S G Lang。": {5, 5}, "我们用 Omni 和 SGLang。": {6, 6},
		"Hugging Face": {2, 2}, "3.5 GB": {3, 5}, "13812345678": {1, 12},
	} {
		if got := [2]int{SpokenTokens(text), SpokenUnits(text)}; got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
}

func TestLeastSpoken(t *testing.T) {
	t.Parallel()
	for speech, want := range map[time.Duration]int{0: 0, 7900 * time.Millisecond: 0, 8 * time.Second: 4, 44 * time.Second: 22} {
		if got := LeastSpoken(speech); got != want {
			t.Errorf("%v: %d, want %d", speech, got, want)
		}
	}
}

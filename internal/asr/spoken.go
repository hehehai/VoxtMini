package asr

import (
	"strings"
	"time"
	"unicode"
)

// A recogniser can end its text far too early: Qwen3-ASR wrote only "嗯。"
// for 44 s of clear speech (behavior.md 3.7b). What says so is the text's
// words against the time spent speaking, never the recording's length:
// a dictation with long pauses is short and right.
const (
	// shortSpeech is the least speech a text is judged by: a few seconds
	// may really be one "嗯".
	shortSpeech = 8 * time.Second
	// leastRate is how many SpokenUnits a second of speech has at the very
	// least. The eval's clips have 1.7 to 5.3 (eval.md "A Final far too
	// short"): below this a text is not slow speech, it is not the speech.
	leastRate = 0.5
)

// LeastSpoken is the fewest SpokenUnits a text of that much speech can
// have; 0 when the speech is too short to judge. It never falls as speech
// grows, so a text that passes for a whole recording's length passes for
// the speech in it: no need to look for the speech.
func LeastSpoken(speech time.Duration) int {
	if speech < shortSpeech {
		return 0
	}
	return int(speech.Seconds() * leastRate)
}

// SpokenUnits is SpokenTokens as a measure of the time a text takes to
// say: the digits of a number count too ("13812345678" is one token and
// eleven syllables).
func SpokenUnits(text string) int {
	n := SpokenTokens(text)
	for _, r := range text {
		if LatinWord(r) && unicode.IsDigit(r) {
			n++
		}
	}
	return n
}

// SpokenTokens counts text's words: a Chinese, Japanese or Korean
// character each, a run of letters or digits of other scripts each;
// fillers (嗯, 呃, um…) do not count.
func SpokenTokens(text string) int {
	n, word := 0, []rune{}
	flush := func() {
		if len(word) > 0 && !fillers[strings.ToLower(string(word))] {
			n++
		}
		word = word[:0]
	}
	for _, r := range text {
		switch {
		case !LatinWord(r) && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			flush()
			if !fillers[string(r)] {
				n++
			}
		case LatinWord(r):
			word = append(word, r)
		default:
			flush()
		}
	}
	flush()
	return n
}

var fillers = map[string]bool{"嗯": true, "呃": true, "啊": true, "额": true, "唔": true, "哦": true, "噢": true, "呣": true,
	"um": true, "uh": true, "hmm": true, "mm": true, "ah": true, "er": true, "eh": true}

// LatinWord: a letter or digit of a script that is not Chinese, Japanese
// or Korean, part of a longer word.
func LatinWord(r rune) bool { return r < 0x2E80 && (unicode.IsLetter(r) || unicode.IsDigit(r)) }

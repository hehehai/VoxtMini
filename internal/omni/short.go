package omni

import (
	"context"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/vad"
)

// The guard against a text far too short for its speech (behavior.md
// 3.7b): the model ended after "嗯。" on 24 to 44 s of clear dictation,
// why is not known. The decoding is greedy, so the same request would
// answer the same; the audio is cut at its pauses and each piece
// recognised on its own, encoded afresh.
const (
	// A repair's pieces are repairMin to repairMax, but for the first,
	// which ends at the first pause.
	repairMin = 3 * time.Second
	repairMax = 15 * time.Second
	// repairVAD bounds the look for the speech.
	repairVAD = 5 * time.Second
)

// repairLimit bounds a repair of audio, the look for its speech too: well
// within what the session waits for a Final (session.Config.ASRTimeout),
// and at most half of the time ctx has left, so that giving up still
// leaves the first text.
func repairLimit(ctx context.Context, audio time.Duration) time.Duration {
	d := 10*time.Second + audio/2
	if end, ok := ctx.Deadline(); ok {
		d = min(d, time.Until(end)/2)
	}
	return d
}

// recognise is one request of a Final, with its text checked: the
// dictionary's echo taken off (echo.go), and a text far too short for the
// speech repaired. Every Final's requests go through it: a live session's,
// its pieces' and a file's.
func (a *ASR) recognise(ctx context.Context, l *lease, req finalRequest, terms []string) (finalResult, error) {
	r, err := a.ask(ctx, l, req, terms)
	if err != nil {
		return finalResult{}, err
	}
	if a.firstText != "" && asr.Duration(req.pcm, sampleRate) >= 16*time.Second {
		r.text = a.firstText
	}
	r = a.repair(ctx, l, req, terms, r)
	if r.owed > 0 && ctx.Err() != nil { // cancelled, not a repair out of time
		return finalResult{}, asr.NetError(ctx, Provider, ctx.Err())
	}
	return r, nil
}

// ask sends req and takes an echo off its text.
func (a *ASR) ask(ctx context.Context, l *lease, req finalRequest, terms []string) (finalResult, error) {
	r, err := transcribe(ctx, l, req, a.rt.cfg.StallTimeout)
	if err != nil {
		return finalResult{}, err
	}
	req.session = "" // never replay a handoff for an echo check
	r.text = a.trimEcho(ctx, l, req, r.text, r.length, terms)
	return r, nil
}

// repair is first, req's answer, or, when it is far too short for the
// speech in the audio, what the audio gives recognised in pieces, if that
// has clearly more; owed says when the text still lacks speech. An
// ordinary text costs a count of its words. Without a voice activity
// model nothing is judged. A repair that fails leaves the best text so
// far.
func (a *ASR) repair(ctx context.Context, l *lease, req finalRequest, terms []string, first finalResult) finalResult {
	audio := asr.Duration(req.pcm, sampleRate)
	had := asr.SpokenUnits(first.text)
	if a.vad == nil || had >= asr.LeastSpoken(audio) {
		return first
	}
	begin := time.Now()
	ctx, cancel := context.WithTimeout(ctx, repairLimit(ctx, audio))
	defer cancel()
	segs := a.speechIn(ctx, req.pcm)
	speech := speechTime(segs, 0, len(req.pcm)/2)
	least := asr.LeastSpoken(speech)
	if had >= least {
		a.rt.logf("info", "%s: %d words in %v of audio, with %v of speech: long pauses", a.spec.ID, had, round(audio), round(speech))
		return first
	}
	a.rt.logf("warning", "%s: only %d words for %v of speech in %v of audio (at least %d expected; preview handoff %v, the model up for %v): recognising it again in pieces",
		a.spec.ID, had, round(speech), round(audio), least, req.session != "", round(time.Since(l.p.ready)))

	t := a.spec.ASR
	again := finalResult{tokens: first.tokens, language: req.language}
	var texts []string
	var err error
	for _, p := range cutPauses(req.pcm, segs, t) {
		pr, pcm := req, req.pcm[p.Start*2:p.End*2]
		pr.pcm, pr.session, pr.language = padPiece(pcm, t), "", again.language
		pr.maxTokens = t.tokenBudget(asr.Duration(pcm, sampleRate))
		var r finalResult
		if r, err = a.ask(ctx, l, pr, terms); err != nil {
			break
		}
		n := asr.SpokenUnits(r.text)
		if again.language == "" && n > 0 { // a lone filler tells no language
			again.language = r.language
		}
		if want := asr.LeastSpoken(speechTime(segs, p.Start, p.End)); n < want {
			again.owed += want
		}
		again.tokens += r.tokens
		texts = append(texts, r.text)
	}
	again.text = joinParts(texts)
	got := asr.SpokenUnits(again.text)
	if err != nil || got < least {
		again.owed = least
	}
	best, which := first, "kept the first text"
	best.owed = least
	if fuller(got, had, least) {
		best, which = again, "took the new text"
	}
	level, state := "info", "complete"
	if best.owed > 0 {
		level, state = "warning", "still too short"
	}
	if err != nil {
		state += ": " + err.Error()
	}
	a.rt.logf(level, "%s: recognised again in %d pieces in %v: %d words, %d before: %s (%s)", a.spec.ID, len(texts), time.Since(begin).Round(time.Millisecond), got, had, which, state)
	return best
}

// fuller says whether a text of got words is clearly more complete than
// one of had, which lacks at least owed: by half of that, and by more than
// two recognitions of a long recording differ anyway.
func fuller(got, had, owed int) bool {
	return got-had >= max(owed/2, 3)+had/20
}

// speechIn is the speech in pcm: the voice activity model's, or, when it
// fails, the energy detector's.
func (a *ASR) speechIn(ctx context.Context, pcm []byte) []vad.Segment {
	vctx, cancel := context.WithTimeout(ctx, repairVAD)
	defer cancel()
	segs, err := a.vad.Speech(vctx, pcm, sampleRate)
	if err == nil {
		return segs
	}
	if ctx.Err() == nil {
		a.rt.logf("warning", "%s: looking for the speech in a recording: %v; using the energy detector", a.spec.ID, err)
	}
	return vad.Analyze(pcm, sampleRate, vad.Params{}).Segments
}

// speechTime is how long the speech segs last between samples from and to.
func speechTime(segs []vad.Segment, from, to int) time.Duration {
	n := 0
	for _, sg := range segs {
		n += max(min(sg.End, to)-max(sg.Start, from), 0)
	}
	return pcmDuration(2 * n)
}

// cutPauses cuts pcm into a repair's pieces, at least two. The first ends
// in the first pause between the speech segs: a lone "嗯" the model may
// stop at again is then by itself. The others end in the longest pause
// they may, else at the quietest moment. A piece without speech is left
// out.
func cutPauses(pcm []byte, segs []vad.Segment, t *ASRTuning) []vad.Segment {
	total, shortest, longest := len(pcm)/2, samplesOf(repairMin), samplesOf(repairMax)
	var out []vad.Segment
	add := func(start, end int) int {
		if speechTime(segs, start, end) > 0 {
			out = append(out, vad.Segment{Start: start, End: end})
		}
		return end
	}
	start := 0
	for i := 1; i < len(segs); i++ {
		if gap := segs[i].Start - segs[i-1].End; gap >= max(samplesOf(t.PauseMin), 1) {
			if at := segs[i-1].End + gap/2; at <= min(longest, total-shortest) {
				start = add(0, at)
			}
			break
		}
	}
	for start == 0 || total-start > longest {
		from, to := start+shortest, min(start+longest, total-shortest)
		var in []vad.Segment
		for _, sg := range segs {
			if sg.End > from && sg.Start < to {
				in = append(in, vad.Segment{Start: max(sg.Start, from) - from, End: min(sg.End, to) - from})
			}
		}
		at, ok := longestPause(in, to-from, samplesOf(t.PauseMin))
		if !ok {
			at = quietest(pcm, from, to, samplesOf(t.CutWindow)) - from
		}
		start = add(start, from+at)
	}
	add(start, total)
	return out
}

func round(d time.Duration) time.Duration { return d.Round(100 * time.Millisecond) }

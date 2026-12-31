package session

import (
	"errors"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/store"
	"github.com/hehehai/VoxtMini/internal/vad"
)

// Some of the speech did not reach the text (behavior.md 3.7b): the
// session goes on with what there is, says so, and keeps the recording
// for Retry.

var (
	errIncomplete error = &asr.Error{Kind: asr.KindIncomplete, Detail: "the recognised text is far too short for the speech in the recording"}
	errLiveText         = errors.New("the recognised text was far too short for the speech in the recording: used the live text")
)

// incomplete is the problem with a recognised text far too short for its
// speech, nil for none; recognition has failed then (recognitionFailed). The local speech models judge their own (omni,
// with Silero: asr.Result.Short). For the others, which come without a
// voice activity model, only the certain case counts: not one word but
// fillers from many seconds of speech, as the energy detector hears it;
// pcm gives the recording then.
func (r *run) incomplete(res asr.Result, raw string, pcm func() ([]byte, error)) *Problem {
	var err error
	switch {
	case res.Live:
		err = errLiveText
	case res.Short || r.wordless(raw, pcm):
		err = errIncomplete
	default:
		return nil
	}
	r.recognitionFailed = true
	r.logf("warning", "%v: %d words in %v of audio, from %s", err, asr.SpokenUnits(raw), r.audioLen.Round(time.Millisecond), r.svc.ASRInfo.ID)
	return &Problem{Code: ProblemASR, Err: err, Degraded: true}
}

// noInstruction: Rewrite lost what was said (p, incomplete's) and raw, its
// instruction, is only fillers: there is nothing to ask the language model,
// with a selection or without.
func (r *run) noInstruction(p *Problem, raw string) bool {
	return r.req.Kind == store.KindRewrite && p != nil && asr.KindOf(p.Err) == asr.KindIncomplete && asr.SpokenUnits(raw) == 0
}

// wordless: raw is only fillers, though many seconds were spoken.
func (r *run) wordless(raw string, pcm func() ([]byte, error)) bool {
	if r.svc.VAD != nil || raw == "" || asr.SpokenUnits(raw) > 0 || asr.LeastSpoken(r.audioLen) == 0 {
		return false
	}
	audio, err := pcm()
	if err != nil {
		r.logf("warning", "reading the recording to look for its speech: %v", err)
		return false
	}
	p, _ := r.vadParams()
	n := 0
	for _, s := range vad.Analyze(audio, asr.SampleRate, p).Segments {
		n += s.End - s.Start
	}
	return asr.LeastSpoken(pcmDuration(2*n)) > 0
}

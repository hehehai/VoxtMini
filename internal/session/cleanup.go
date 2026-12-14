package session

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hehehai/VoxtMini/internal/compose"
	"github.com/hehehai/VoxtMini/internal/dict"
	"github.com/hehehai/VoxtMini/internal/llm"
)

// spoken is the recognised text with the dictionary's aliases replaced
// by their terms (dict.Replace), when the dictionary is on: before the
// clean-up, so it holds without a language model too. The snapshot's
// Raw, and the history's, stay as recognised.
func (r *run) spoken(raw string) string {
	if !r.settings.Dictionary.Enabled {
		return raw
	}
	replaced, changes := dict.ReplaceChanges(raw, r.sceneTerms())
	r.changes = changes
	text := r.heard(replaced) // a term the user wrote in Traditional too
	if text != raw {
		r.logf("info", "the dictionary's aliases replaced: %s", r.logText(text))
		r.m.update(r, func(s *Snapshot) { s.Partial = text })
	}
	return text
}

// transcribe cleans up text with the language model (unless the feature
// has it off or no model is ready) and delivers it. A long dictation is
// cleaned up in pieces (compose.BuildParts); where the model fails, the
// text goes on as recognised, with a warning.
func (r *run) transcribe(text string) {
	result := text
	var problem *Problem
	if f := r.settings.Features.Transcribe; f.Enhance && r.svc.LLM != nil {
		r.m.update(r, func(s *Snapshot) { s.State = Composing })
		llmStart := r.now()
		cleaned, profile, err := r.cleanUp(text)
		llmTime := r.now().Sub(llmStart)
		if r.cancelled.Load() {
			r.endCancelled(nil)
			return
		}
		r.m.update(r, func(s *Snapshot) { s.Profile, s.Timings.LLM = profile, llmTime })
		result = cleaned
		switch {
		case err != nil:
			r.logf("warning", "language model %s (%s) failed after %v, the text goes on as recognised: %v", r.svc.LLMInfo.ID, r.svc.LLMInfo.Model, llmTime.Round(time.Millisecond), err)
			problem = &Problem{Code: ProblemLLM, Err: err, Degraded: true}
		case result == "":
			r.finish(Done, &Problem{Code: ProblemNoSpeech}, "", finishOpts{})
			return
		default:
			r.logf("info", "composed %s in %v", r.logText(result), llmTime.Round(time.Millisecond))
		}
	}
	r.finish(Done, problem, result, finishOpts{})
}

// cleanUp runs the language model over text, a request per part, each
// answer streaming into the snapshot's Draft after those before it. A
// part that fails keeps its text as recognised; err is the first
// failure (the text itself when the request could not be composed).
func (r *run) cleanUp(text string) (string, string, error) {
	parts, err := compose.BuildParts(r.transcribeInput(text))
	if err != nil {
		return text, "", err
	}
	if len(parts) > 1 {
		r.logf("info", "cleaning up %d characters in %d pieces", len([]rune(text)), len(parts))
	}
	var answers compose.PartJoiner
	publish := func(text string) {
		draft := r.written(text) // kana anywhere protect the whole draft
		r.m.update(r, func(s *Snapshot) { s.Draft = draft })
	}
	var failed error
	for i, p := range parts {
		var buf strings.Builder
		var last time.Time
		add := func(delta string) {
			buf.WriteString(delta)
			if now := time.Now(); now.Sub(last) >= draftEvery {
				last = now
				publish(answers.Draft(buf.String()))
			}
		}
		req := llm.Request{Messages: llmMessages(p.Output), Skill: llm.SkillTranscribeEnhance, OnDelta: add}
		resp, err := r.llmChat(r.m.cfg.llmDeadlines(req, utf8.RuneCountInString(p.Text), r.m.cfg.LLMTimeout, r.svc.LLMInfo.Thinks))
		answer := p.Text
		switch {
		case r.ctx.Err() != nil:
			return text, p.Profile(), r.ctx.Err()
		case err != nil:
			if len(parts) > 1 {
				err = fmt.Errorf("piece %d of %d: %w", i+1, len(parts), err)
				r.logf("warning", "%v: kept as recognised", err)
			}
			if failed == nil {
				failed = err
			}
		default:
			answer = r.written(compose.Clean(resp.Text, p.Text))
		}
		answers.Append(answer, p.After)
		publish(answers.String())
	}
	return answers.String(), parts[0].Profile(), failed
}

// llmMessages are a composed request's messages for the model.
func llmMessages(out compose.Output) []llm.Message {
	msgs := make([]llm.Message, 0, len(out.History)+2)
	for _, m := range out.Messages() {
		msgs = append(msgs, llm.Message{Role: llm.Role(m.Role), Content: m.Content})
	}
	return msgs
}

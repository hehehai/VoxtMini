package session

// The dictionary in a session: the terms of the session's app
// enhancement group (dict.Scoped), the aliases replaced in what was
// heard (spoken, cleanup.go), the hints and the glossary, and the uses
// counted when the session ends with a result.

import (
	"context"
	"time"

	"github.com/hehehai/VoxtMini/internal/dict"
	"github.com/hehehai/VoxtMini/internal/store"
)

// termsIn are the dictionary's terms a session in group uses.
func (r *run) termsIn(group string) []store.Term {
	var exists func(string) bool
	if sc := r.m.cfg.Scene; sc != nil && sc.Rules != nil {
		rules, _ := sc.Rules()
		groups := make(map[string]bool, len(rules.Groups))
		for i := range rules.Groups {
			groups[rules.Groups[i].ID] = true
		}
		exists = func(id string) bool { return groups[id] }
	}
	return dict.Scoped(r.terms, group, exists)
}

// sceneTerms are the terms of the session's group (waiting for it, as
// the composer does).
func (r *run) sceneTerms() []store.Term { return r.termsIn(r.scene().GroupID()) }

// earlyGroup is the session's group as far as it is known, without
// waiting: a browser whose address is still being read counts as an app
// (the speech model's hints go out as the recording starts).
func (r *run) earlyGroup() string {
	if m, ok := r.knownScene(); ok {
		return m.GroupID()
	}
	r.sc.mu.Lock()
	defer r.sc.mu.Unlock()
	return r.sc.fallback.GroupID()
}

// hints are the dictionary's terms for the speech model (dict.Hints:
// the enabled ones of the session's group, its own first, then the most
// used).
func (r *run) hints() []string {
	if !r.settings.Dictionary.Enabled || !r.settings.Dictionary.ASRHints {
		return nil
	}
	g := r.earlyGroup()
	return dict.Hints(r.termsIn(g), g)
}

// recordUses counts a use of each term the session's result has, or
// whose alias it replaced (Config.RecordUses). Not for tries.
func (r *run) recordUses(result string) {
	cfg := r.m.cfg
	if r.req.Try || cfg.RecordUses == nil || !r.settings.Dictionary.Enabled || result == "" || len(r.terms) == 0 {
		return
	}
	ids := dict.Used(result, r.sceneTerms())
	if len(r.changes) != 0 {
		// Used already visits each term once. Count a replaced term even
		// if clean-up removed it, but not again for each spelling.
		seen := make(map[string]bool, len(ids))
		for _, id := range ids {
			seen[id] = true
		}
		for _, c := range r.changes {
			if !seen[c.TermID] {
				seen[c.TermID] = true
				ids = append(ids, c.TermID)
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := cfg.RecordUses(ctx, ids, r.now()); err != nil {
		r.logf("warning", "dictionary uses: %v", err)
	}
}

// ReplaceChanges already gives us each exact (From, To) pair once, in order.
func corrections(cs []dict.Change) []store.Correction {
	if len(cs) == 0 {
		return nil
	}
	out := make([]store.Correction, len(cs))
	for i, c := range cs {
		out[i] = store.Correction{From: c.From, To: c.To}
	}
	return out
}

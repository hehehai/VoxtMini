package dict

import (
	"cmp"
	"slices"
	"sort"
	"strings"

	"github.com/hehehai/VoxtMini/internal/store"
)

func compareUse(a, b *store.Term) int {
	if a.Uses != b.Uses {
		return cmp.Compare(b.Uses, a.Uses)
	}
	return b.LastUsed.Compare(a.LastUsed)
}

// ByCategory groups references to terms, keeping the store order unless
// sorted by use. Unknown categories belong to the default (empty ID).
func ByCategory(terms []store.Term, cats []store.Category, byUse bool) map[string][]*store.Term {
	groups := make(map[string][]*store.Term, len(cats)+1)
	for _, cat := range cats {
		groups[cat.ID] = nil
	}
	for i := range terms {
		id := terms[i].Category
		if _, ok := groups[id]; !ok {
			id = ""
		}
		groups[id] = append(groups[id], &terms[i])
	}
	if byUse {
		for _, group := range groups {
			slices.SortStableFunc(group, func(a, b *store.Term) int {
				if order := compareUse(a, b); order != 0 {
					return order
				}
				return strings.Compare(strings.ToLower(a.Term), strings.ToLower(b.Term))
			})
		}
	}
	return groups
}

// ByUse orders terms for the speech model: those of group first (a
// session's own group, "" for none), then the most used, the last used,
// the most recently changed.
func ByUse(terms []store.Term, group string) []store.Term {
	ts := slices.Clone(terms)
	sort.SliceStable(ts, func(i, j int) bool {
		a, b := ts[i], ts[j]
		if ga, gb := group != "" && a.Group == group, group != "" && b.Group == group; ga != gb {
			return ga
		}
		if order := compareUse(&a, &b); order != 0 {
			return order < 0
		}
		return a.UpdatedAt.After(b.UpdatedAt)
	})
	return ts
}

// Hints are the terms sent to speech recognition: the enabled ones, each
// once (ignoring case), in ByUse's order (a service that takes fewer
// cuts the list from the end). Not the aliases: they are what
// recognition gets wrong.
func Hints(terms []store.Term, group string) []string {
	ts := ByUse(terms, group)
	var out []string
	seen := map[string]bool{}
	for _, t := range ts {
		w := oneLine(t.Term)
		if !t.Enabled || w == "" || seen[strings.ToLower(w)] {
			continue
		}
		seen[strings.ToLower(w)] = true
		out = append(out, w)
	}
	return out
}

package compose

import (
	"slices"
	"strings"
	"unicode"
)

// Limits of the glossary. A dictionary of up to GlossaryAllUpTo terms
// goes in whole, in its order; a larger one only with the terms found in
// the text: unrelated terms would only cost tokens and distract the model.
const (
	MaxGlossaryTerms = 60
	MaxGlossaryChars = 2000
	GlossaryAllUpTo  = 30
)

// Glossary lists the terms that fit the limits, one per line ("- Term
// (heard as: alias, alias)"): a dictionary of at most GlossaryAllUpTo
// terms whole, in its order, whatever text says (the system prompt stays
// the same from one dictation to the next, which the model's prompt cache
// keeps); a larger one only with the terms found in text (their spelling
// or an alias, ignoring case and spaces). "" when there are none.
func Glossary(terms []Term, text, set string) string {
	return glossary(distinctTerms(terms), text, set)
}

func normalizeTerm(r rune) rune {
	if unicode.IsSpace(r) || r == '-' || r == '_' {
		return -1
	}
	return unicode.ToLower(r)
}

// Small dictionaries are independent of the utterance. Only normalize and
// search the text when filtering, without constructing a second list.
func glossary(all []Term, text, set string) string {
	filter := len(all) > GlossaryAllUpTo
	if filter {
		text = strings.Map(normalizeTerm, text)
		if text == "" {
			return ""
		}
	}
	matches := func(s string) bool {
		n := strings.Map(normalizeTerm, s)
		return n != "" && strings.Contains(text, n)
	}
	heard := "heard as"
	sep := ", "
	if set == Chinese {
		heard, sep = "可能被听成", "、"
	}
	var lines []string
	size := 0
	for _, t := range all {
		if filter && !matches(t.Term) && !slices.ContainsFunc(t.Aliases, matches) {
			continue
		}
		line := "- " + t.Term
		var aliases []string
		for _, a := range t.Aliases {
			if a = strings.TrimSpace(a); a != "" && !strings.EqualFold(a, t.Term) {
				aliases = append(aliases, a)
			}
		}
		if len(aliases) > 0 {
			if set == Chinese {
				line += "（" + heard + "：" + strings.Join(aliases, sep) + "）"
			} else {
				line += " (" + heard + ": " + strings.Join(aliases, sep) + ")"
			}
		}
		if len(lines) == MaxGlossaryTerms || size+len(line) > MaxGlossaryChars {
			break
		}
		lines = append(lines, line)
		size += len(line) + 1
	}
	return strings.Join(lines, "\n")
}

// distinctTerms are terms trimmed, each once (ignoring case), without
// empty ones.
func distinctTerms(terms []Term) []Term {
	out := make([]Term, 0, len(terms))
	seen := make(map[string]bool, len(terms))
	for _, t := range terms {
		t.Term = strings.TrimSpace(t.Term)
		key := strings.ToLower(t.Term)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, t)
	}
	return out
}

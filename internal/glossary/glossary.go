// Package glossary holds the screen's glossary for the doors without a screen (BL-1068). glossary.json is generated from
// web/src/lib/copy/deck.ts by tools/glossary/generate.mjs; tools/ci/test-glossary-sync.mjs fails when the two differ.
package glossary

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
)

//go:embed glossary.json
var data []byte

// Term is one glossary entry, as the Help drawer shows it.
type Term struct {
	ID         string   `json:"id"`
	Term       string   `json:"term"`
	Hint       string   `json:"hint"`
	Definition string   `json:"definition"`
	NotMeaning string   `json:"notMeaning"`
	Aliases    []string `json:"aliases"`
}

var terms = func() []Term {
	var out []Term
	if err := json.Unmarshal(data, &out); err != nil {
		panic("glossary.json: " + err.Error())
	}
	return out
}()

// Find returns every term (alphabetical) for an empty query. A query that is exactly a term's word, id or other spelling
// gives that term alone; otherwise every term that holds all the words of the query, the same rule as the drawer's filter.
func Find(query string) []Term {
	query = strings.ToLower(strings.TrimSpace(query))
	words := strings.Fields(query)
	found := []Term{}
	for _, t := range terms {
		same := func(s string) bool { return strings.ToLower(s) == query }
		if same(t.ID) || same(t.Term) || slices.ContainsFunc(t.Aliases, same) {
			return []Term{t}
		}
		text := strings.ToLower(strings.Join(append([]string{t.Term, t.Hint, t.Definition, t.NotMeaning}, t.Aliases...), " "))
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			found = append(found, t)
		}
	}
	return found
}

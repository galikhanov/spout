package tui

import (
	"sort"
	"strings"

	"github.com/sahilm/fuzzy"

	"spout/internal/spout"
)

// match is one Item shown by a filtered List.
type match struct {
	// index is the Item's position in the producer's output.
	index int
	// highlight holds the byte offsets of the title's matched characters.
	highlight []int
}

// filter returns the Items whose title or keywords match every space-separated
// word of search, best match first. With no words, every Item is returned in
// its original order.
func filter(items []spout.Item, search string) []match {
	words := strings.Fields(search)
	if len(words) == 0 {
		out := make([]match, len(items))
		for i := range items {
			out[i] = match{index: i}
		}
		return out
	}
	titles := make([]string, len(items))
	// Each keyword is matched on its own, like Raycast's keywords array:
	// fuzzy penalizes every unmatched character, so matching the whole list
	// at once would rank an Item lower the more keywords it has.
	var keywords []string
	var keywordOwner []int
	for i, it := range items {
		titles[i] = it.Title
		for _, k := range strings.Fields(it.Keywords) {
			keywords = append(keywords, k)
			keywordOwner = append(keywordOwner, i)
		}
	}

	type candidate struct {
		score int
		words int
		// inTitle counts the words matched in the title rather than a
		// keyword; it breaks ties, so a title match ranks first.
		inTitle   int
		highlight map[int]bool
	}
	cands := make(map[int]*candidate)
	for w, word := range words {
		best := make(map[int]fuzzy.Match)
		for _, m := range fuzzy.FindNoSort(word, titles) {
			best[m.Index] = m
		}
		for _, m := range fuzzy.FindNoSort(word, keywords) {
			owner := keywordOwner[m.Index]
			if prev, ok := best[owner]; !ok || m.Score > prev.Score {
				m.Index, m.MatchedIndexes = owner, nil
				best[owner] = m
			}
		}
		for i, m := range best {
			c := cands[i]
			if c == nil {
				if w > 0 {
					continue
				}
				c = &candidate{highlight: map[int]bool{}}
				cands[i] = c
			}
			if c.words != w {
				continue
			}
			c.words++
			c.score += m.Score
			if m.MatchedIndexes != nil {
				c.inTitle++
			}
			for _, b := range m.MatchedIndexes {
				c.highlight[b] = true
			}
		}
	}

	var out []match
	ranked := map[int]*candidate{}
	for i, c := range cands {
		if c.words != len(words) {
			continue
		}
		m := match{index: i}
		for b := range c.highlight {
			m.highlight = append(m.highlight, b)
		}
		sort.Ints(m.highlight)
		out = append(out, m)
		ranked[i] = c
	}
	sort.Slice(out, func(a, b int) bool {
		ca, cb := ranked[out[a].index], ranked[out[b].index]
		if ca.score != cb.score {
			return ca.score > cb.score
		}
		if ca.inTitle != cb.inTitle {
			return ca.inTitle > cb.inTitle
		}
		return out[a].index < out[b].index
	})
	return out
}

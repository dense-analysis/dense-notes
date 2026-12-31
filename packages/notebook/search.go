package notebook

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"unicode"
)

type searchQuery struct {
	phrase string
	terms  []string
}

func parseSearch(query string) searchQuery {
	words := strings.Fields(strings.ToLower(query))
	phrase := strings.Join(words, " ")
	// Repeating a word can make a phrase more specific, but shouldn't
	// give that word more weight when the words are scattered.
	slices.Sort(words)
	return searchQuery{phrase: phrase, terms: slices.Compact(words)}
}

type searchRank struct {
	titleHits, wholeWords, phrase int
}

const (
	_ = iota
	textPhrase
	titlePhrase
	titlePrefix
	exactTitle
)

func containsWord(title, term string) bool {
	separator := func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
	}
	for word := range strings.FieldsFuncSeq(title, separator) {
		if word == term {
			return true
		}
	}
	return false
}

// Match every term anywhere in the note. Only read the body and tags
// when the title alone doesn't cover the query.
func (q searchQuery) match(n Note) (searchRank, bool) {
	var rank searchRank
	if len(q.terms) == 0 {
		return rank, true
	}
	title := strings.ToLower(strings.TrimSpace(n.Title))
	// A literal hit needs no lowercase copy of a potentially large body.
	text, tags := n.Text, ""
	folded := false
	inText := func(term string) bool {
		if !folded {
			if strings.Contains(text, term) {
				return true
			}
			text = strings.ToLower(n.Text)
			tags = strings.ToLower(strings.Join(n.Tags, " "))
			folded = true
		}
		return strings.Contains(text, term) || strings.Contains(tags, term)
	}
	for _, term := range q.terms {
		if strings.Contains(title, term) {
			rank.titleHits++
			if containsWord(title, term) {
				rank.wholeWords++
			}
		} else if !inText(term) {
			return searchRank{}, false
		}
	}
	switch {
	case title == q.phrase:
		rank.phrase = exactTitle
	case strings.HasPrefix(title, q.phrase):
		rank.phrase = titlePrefix
	case strings.Contains(title, q.phrase):
		rank.phrase = titlePhrase
	case rank.titleHits < len(q.terms) && inText(q.phrase):
		rank.phrase = textPhrase
	}
	return rank, true
}

func (n Note) inView(view string) bool {
	active := !n.Trashed && !n.Archived
	switch view {
	case "Trash":
		return n.Trashed
	case "Archived":
		return n.Archived && !n.Trashed
	case "Pinned":
		return active && n.Pinned
	case "Untagged":
		return active && len(n.Tags) == 0
	case "All notes":
		return active
	default:
		return active && slices.Contains(n.Tags, strings.TrimPrefix(view, "#"))
	}
}

func (b *Book) List(view, query string) []Note {
	return b.ListSorted(view, query, "Modified")
}

// ListSorted ranks search results before applying pins and the chosen
// list order. An empty query keeps the usual pinned-first order.
func (b *Book) ListSorted(view, query, by string) []Note {
	type result struct {
		Note
		rank searchRank
		name string
	}
	q := parseSearch(query)
	// Capture the view and conflict counts together. Release the lock
	// before scanning text so searches don't block edits or sync.
	b.mu.Lock()
	snapshot := make([]result, 0, len(b.notes))
	groups := make(map[string]int, len(b.notes))
	for _, n := range b.notes {
		groups[n.groupID()]++
		if n.inView(view) {
			snapshot = append(snapshot, result{Note: n})
		}
	}
	b.mu.Unlock()

	hits := snapshot[:0]
	for _, hit := range snapshot {
		rank, ok := q.match(hit.Note)
		if !ok {
			continue
		}
		hit.rank = rank
		if by == "Title" {
			hit.name = strings.ToLower(hit.Name())
		}
		hits = append(hits, hit)
	}
	sort.Slice(hits, func(i, j int) bool {
		a, b := &hits[i], &hits[j]
		if order := cmp.Or(
			cmp.Compare(b.rank.titleHits, a.rank.titleHits),
			cmp.Compare(b.rank.wholeWords, a.rank.wholeWords),
			cmp.Compare(b.rank.phrase, a.rank.phrase),
		); order != 0 {
			return order < 0
		}
		if a.Pinned != b.Pinned {
			return a.Pinned
		}
		if by == "Created" && a.Created != b.Created {
			return a.Created > b.Created
		}
		if a.name != b.name {
			return a.name < b.name
		}
		if a.Updated != b.Updated {
			return a.Updated > b.Updated
		}
		return a.ID < b.ID
	})
	notes := make([]Note, len(hits))
	for i, hit := range hits {
		n := hit.Note
		n.HasConflict = groups[n.groupID()] > 1
		n.Tags = slices.Clone(n.Tags)
		notes[i] = n
	}
	return notes
}

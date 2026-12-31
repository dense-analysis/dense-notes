package notebook

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestSearchWordsInAnyOrder(t *testing.T) {
	book := &Book{notes: map[string]Note{
		"title": {ID: "title", Title: "I write songs for myself"},
		"body":  {ID: "body", Text: "Songs myself\nmyself songs", Updated: 50, Pinned: true},
		"other": {ID: "other", Title: "Songs", Text: "A different subject"},
	}}
	for _, query := range []string{"songs myself", "myself songs", "  MYSELF\t  SongS ", "mysel son"} {
		got := book.List("All notes", query)
		if len(got) != 2 || got[0].ID != "title" || got[1].ID != "body" {
			t.Errorf("%q: expected the title then the pinned body, got %+v", query, got)
		}
	}
}

func TestSearchOrder(t *testing.T) {
	book := &Book{notes: map[string]Note{
		"exact":    {ID: "exact", Title: "Lake trip"},
		"prefix":   {ID: "prefix", Title: "Lake trip plans"},
		"phrase":   {ID: "phrase", Title: "Next lake trip"},
		"words":    {ID: "words", Title: "Trip to the lake!"},
		"partial":  {ID: "partial", Title: "Lakeside trips"},
		"split":    {ID: "split", Title: "Trip", Tags: []string{"Lake"}},
		"together": {ID: "together", Text: "Next lake trip"},
		"apart":    {ID: "apart", Text: "Trip to the lake", Pinned: true},
	}}
	check := func(query string, want ...string) {
		t.Helper()
		var ids []string
		for _, n := range book.List("All notes", query) {
			ids = append(ids, n.ID)
		}
		if !slices.Equal(ids, want) {
			t.Errorf("%q: got %v, want %v", query, ids, want)
		}
	}
	check("lake   TRIP", "exact", "prefix", "phrase", "words", "partial", "split", "together", "apart")
	check("lake", "exact", "prefix", "phrase", "words", "partial", "apart", "split", "together")
	check("trip missing")
	check("lakeside", "partial")
}

func TestSearchViewsAndTies(t *testing.T) {
	book := &Book{notes: map[string]Note{
		"a": {ID: "a", Title: "Café", Text: "menu", Tags: []string{"Paris"}, Updated: 2},
		"b": {ID: "b", Title: "CAFÉ", Text: "menu", Tags: []string{"Paris"}, Updated: 2},
		"c": {ID: "c", Title: "Café", Text: "menu", Tags: []string{"Paris"}, Updated: 3},
		"d": {ID: "d", Title: "Café", Text: "menu", Tags: []string{"Paris"}, Pinned: true},
		"e": {ID: "e", Title: "Paris Café menu", Archived: true, ConflictOf: "a"},
		"f": {ID: "f", Title: "Paris Café menu", Trashed: true},
	}}
	for _, query := range []string{"", " \t ", "PARIS menu café", "menu menu PARIS Café"} {
		for _, tc := range []struct{ view, want string }{
			{"All notes", "dcab"}, {"#Paris", "dcab"}, {"Pinned", "d"},
			{"Untagged", ""}, {"Archived", "e"}, {"Trash", "f"},
		} {
			var ids string
			for _, n := range book.List(tc.view, query) {
				ids += n.ID
				if n.HasConflict != (n.ID == "a" || n.ID == "e") {
					t.Fatalf("wrong conflict flag for %q", n.ID)
				}
			}
			if ids != tc.want {
				t.Errorf("%s %q: got %q, want %q", tc.view, query, ids, tc.want)
			}
		}
	}
}

func BenchmarkNoteSearch(b *testing.B) {
	book := &Book{notes: make(map[string]Note)}
	for i := range 1000 {
		id := fmt.Sprint(i)
		n := Note{ID: id, Title: "Field notes " + id, Updated: int64(i)}
		n.Text = strings.Repeat("Take the morning train to the lake. Pack lunch.\n", 20) + id
		if i%10 == 0 {
			n.Title = "Lake trip " + id
		}
		if i%5 == 0 {
			n.Text += "\nCheck the lake trip plans."
		}
		book.notes[id] = n
	}
	for _, query := range []string{"lake", "lake trip", "trip lake", "plans train trip", "missing word"} {
		b.Run(query, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				book.List("All notes", query)
			}
		})
	}
}

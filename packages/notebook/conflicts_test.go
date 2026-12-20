package notebook

import (
	"slices"
	"testing"
)

func TestResolveAcrossDevices(t *testing.T) {
	s, dir := sshRepository(t)
	a, b := testBook(t, s), testBook(t, s)
	draft := New("shared")
	draft.Title = "Trip"
	initial := save(t, a, draft)
	syncNow(t, a)
	syncNow(t, b)

	draft = initial
	draft.Text = "Plans from A"
	save(t, a, draft)
	draft.Title, draft.Text, draft.Tags = "City break", "Plans from B", []string{"new tag"}
	save(t, b, draft)
	syncNow(t, a)
	syncNow(t, b)
	syncNow(t, a)
	a = reopen(t, a)
	versions := a.Conflicts(initial.ID)
	if len(versions) != 2 || !slices.EqualFunc(versions, b.Conflicts(initial.ID), same) {
		t.Fatal("missing shared conflict", versions)
	}
	var selected string
	for _, n := range a.List("All notes", "") {
		if !n.HasConflict || !slices.EqualFunc(versions, a.Conflicts(n.ID), same) {
			t.Fatal("cannot compare from either version")
		}
		if n.Text == "Plans from A" {
			selected = n.ID
		}
	}
	if selected == "" || selected == initial.ID {
		t.Fatal("expected A's version under a new ID")
	}
	if err := a.Resolve(versions, []string{selected}); err != nil {
		t.Fatal(err)
	}
	a = reopen(t, a)
	syncNow(t, a)
	before := gitCommand(t, dir, "rev-parse", "main")
	syncNow(t, b)
	syncNow(t, a)
	if gitCommand(t, dir, "rev-parse", "main") != before {
		t.Fatal("resolution did not converge")
	}
	for _, book := range []*Book{a, b} {
		active, trash := book.List("All notes", ""), book.List("Trash", "")
		if len(active) != 1 || active[0].ID != selected || active[0].Title != "Trip" ||
			active[0].HasConflict || active[0].ConflictOf != "" || active[0].Text != "Plans from A" {
			t.Fatal("wrong version kept", active)
		}
		if len(trash) != 1 || trash[0].Title != draft.Title || trash[0].Text != draft.Text ||
			trash[0].HasConflict || !slices.Equal(trash[0].Tags, draft.Tags) || trash[0].TrashedAt <= 0 {
			t.Fatal("other version not recoverable", trash)
		}
	}
}

func TestResolveMultipleAndStaleVersions(t *testing.T) {
	b := testBook(t, Settings{})
	n := save(t, b, New("work"))
	next := n
	next.Text = "current"
	current := save(t, b, next)
	n.Text = "stale"
	other := save(t, b, n)
	versions := b.Conflicts(n.ID)
	if !other.HasConflict || len(versions) != 2 {
		t.Fatal("stale local edit not linked to original")
	}
	for _, invalid := range [][]string{nil, {New().ID}, {current.ID, "other"}} {
		if b.Resolve(versions, invalid) == nil {
			t.Fatal("accepted invalid selection")
		}
	}
	current.Text = "newer"
	current = save(t, b, current)
	if b.Resolve(versions, []string{other.ID}) == nil {
		t.Fatal("silently discarded intervening edit")
	}
	versions = b.Conflicts(other.ID)
	n.Text = "third edit"
	third := save(t, b, n)
	if b.Resolve(versions, []string{current.ID}) == nil || len(b.List("Trash", "")) != 0 {
		t.Fatal("missed newly arrived version")
	}
	versions = b.Conflicts(third.ID)
	if len(versions) != 3 {
		t.Fatal("expected three versions")
	}
	if err := b.Resolve(versions, []string{current.ID, other.ID, third.ID}); err != nil {
		t.Fatal(err)
	}
	b = reopen(t, b)
	if len(b.List("All notes", "")) != 3 {
		t.Fatal("keep all lost a version")
	}
	for _, n := range b.List("All notes", "") {
		if n.HasConflict || n.ConflictOf != "" || len(b.Conflicts(n.ID)) != 0 {
			t.Fatal("conflict not cleared")
		}
	}
}

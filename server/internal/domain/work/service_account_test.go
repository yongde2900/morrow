package work

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestHideUserAndUnhideUser(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC()
	mine := insertWorkRow(t, d, me, "published", now)
	processing := insertWorkRow(t, d, me, "processing", now)
	theirs := insertWorkRow(t, d, other, "published", now)
	for _, id := range []uuid.UUID{mine, theirs} {
		tagWork(t, d, id, "bob")
	}

	if err := s.HideUser(ctx, me); err != nil {
		t.Fatalf("HideUser() error = %v", err)
	}
	if p, err := s.ListPublished(ctx, me, ""); err != nil || len(p.Items) != 0 {
		t.Errorf("ListPublished() = %v, %v; want no works", p, err)
	}
	if _, err := s.Get(ctx, mine); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("Get() error = %v, want ErrWorkNotFound", err)
	}
	tags, err := s.SearchTags(ctx, CategoryHair, "bob")
	if err != nil || len(tags) != 1 || tags[0].WorkCount != 1 {
		t.Errorf("SearchTags() = %v, %v; want workCount 1 (only the other designer's work)", tags, err)
	}
	if p, err := s.ListMine(ctx, me, ""); err != nil || len(p.Items) != 2 {
		t.Errorf("ListMine() = %v, %v; want both works", p, err)
	}
	if got := countRows(t, d, "SELECT count(*) FROM works WHERE owner_hidden_at IS NOT NULL AND id IN (?, ?)", mine, processing); got != 2 {
		t.Errorf("owner-hidden works = %d, want 2", got)
	}
	if got := countRows(t, d, "SELECT count(*) FROM works WHERE owner_hidden_at IS NOT NULL AND id = ?", theirs); got != 0 {
		t.Errorf("other designer's work was hidden")
	}

	if err := s.UnhideUser(ctx, me); err != nil {
		t.Fatalf("UnhideUser() error = %v", err)
	}
	if _, err := s.Get(ctx, mine); err != nil {
		t.Errorf("Get() after UnhideUser error = %v", err)
	}
	tags, err = s.SearchTags(ctx, CategoryHair, "bob")
	if err != nil || len(tags) != 1 || tags[0].WorkCount != 2 {
		t.Errorf("SearchTags() after UnhideUser = %v, %v; want workCount 2", tags, err)
	}
}

func TestDeleteUserDataDeletesWorksAndKeepsTags(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC()
	a := insertWorkRow(t, d, me, "published", now)
	b := insertWorkRow(t, d, me, "failed", now)
	theirs := insertWorkRow(t, d, other, "published", now)
	tagWork(t, d, a, "bob")
	tagWork(t, d, b, "bob", "perm")
	tagWork(t, d, theirs, "bob")
	tagsBefore := countRows(t, d, "SELECT count(*) FROM style_tags")

	if err := s.DeleteUserData(ctx, me); err != nil {
		t.Fatalf("DeleteUserData() error = %v", err)
	}
	wantVideos := []string{"v-" + a.String(), "v-" + b.String()}
	slices.Sort(wantVideos)
	got := slices.Clone(fake.deleted)
	slices.Sort(got)
	if !slices.Equal(got, wantVideos) {
		t.Errorf("deleted videos = %v, want %v", got, wantVideos)
	}
	if n := countRows(t, d, "SELECT count(*) FROM works WHERE designer_id = ?", me); n != 0 {
		t.Errorf("works left = %d, want 0", n)
	}
	if n := countRows(t, d, "SELECT count(*) FROM work_style_tags WHERE work_id IN (?, ?)", a, b); n != 0 {
		t.Errorf("work_style_tags left = %d, want 0", n)
	}
	if n := countRows(t, d, "SELECT count(*) FROM style_tags"); n != tagsBefore {
		t.Errorf("style_tags = %d, want %d", n, tagsBefore)
	}
	if n := countRows(t, d, "SELECT count(*) FROM works WHERE id = ?", theirs); n != 1 {
		t.Errorf("other designer's work was deleted")
	}
}

func TestDeleteUserDataKeepsWorksWhenVideoDeleteFails(t *testing.T) {
	s, d, fake := newTestService(t)
	me := newDesigner(t, d)
	now := time.Now().UTC()
	insertWorkRow(t, d, me, "published", now)
	insertWorkRow(t, d, me, "processing", now)
	fake.deleteErr = errors.New("cloudflare down")

	if err := s.DeleteUserData(context.Background(), me); !errors.Is(err, fake.deleteErr) {
		t.Fatalf("DeleteUserData() error = %v, want %v", err, fake.deleteErr)
	}
	if n := countRows(t, d, "SELECT count(*) FROM works WHERE designer_id = ?", me); n != 2 {
		t.Errorf("works = %d, want 2", n)
	}
}

func TestDeleteUserDataWithoutWorksIsNotAnError(t *testing.T) {
	s, d, fake := newTestService(t)
	if err := s.DeleteUserData(context.Background(), newDesigner(t, d)); err != nil {
		t.Fatalf("DeleteUserData() error = %v", err)
	}
	if len(fake.deleted) != 0 {
		t.Errorf("deleted = %v, want none", fake.deleted)
	}
}

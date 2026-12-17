package work

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestFeedPaginatesAcrossDesigners(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	a, b := newDesigner(t, d), newDesigner(t, d)
	base := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Hour)
	for i := 0; i < 36; i++ {
		designerID := a
		if i%2 == 1 {
			designerID = b
		}
		insertWorkRow(t, d, designerID, "published", base.Add(time.Duration(i)*time.Second))
	}

	first, err := s.Feed(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 30 || first.NextCursor == "" {
		t.Fatalf("first page = %d items, cursor %q", len(first.Items), first.NextCursor)
	}
	second, err := s.Feed(ctx, first.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Items) != 6 || second.NextCursor != "" {
		t.Fatalf("second page = %d items, cursor %q", len(second.Items), second.NextCursor)
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range append(workIDs(first), workIDs(second)...) {
		seen[id] = true
	}
	if len(seen) != 36 {
		t.Errorf("got %d distinct works, want 36", len(seen))
	}
}

func TestFeedOrdersByPublishedAt(t *testing.T) {
	s, d, _ := newTestService(t)
	me := newDesigner(t, d)
	base := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Hour)
	older := insertWorkRow(t, d, me, "published", base)
	newer := insertWorkRow(t, d, me, "published", base.Add(time.Minute))
	// 較早建立的作品較晚發布，要排在前面。
	if _, err := d.Bun().ExecContext(context.Background(),
		"UPDATE works SET published_at = ? WHERE id = ?", base.Add(time.Hour), older); err != nil {
		t.Fatal(err)
	}

	p, err := s.Feed(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	got := workIDs(p)
	if len(got) != 2 || got[0] != older || got[1] != newer {
		t.Errorf("order = %v, want [%v %v]", got, older, newer)
	}
}

func TestFeedTiedPublishedAtOrdersByIDWithoutGaps(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	at := time.Now().UTC().Truncate(time.Microsecond)
	want := map[uuid.UUID]bool{}
	for i := 0; i < 32; i++ {
		want[insertWorkRow(t, d, me, "published", at)] = true
	}

	first, err := s.Feed(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Feed(ctx, first.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	ids := append(workIDs(first), workIDs(second)...)
	if len(ids) != 32 {
		t.Fatalf("got %d works, want 32", len(ids))
	}
	for i, id := range ids {
		if !want[id] {
			t.Errorf("unexpected or duplicate work %v", id)
		}
		delete(want, id)
		if i > 0 && strings.Compare(ids[i-1].String(), id.String()) <= 0 {
			t.Errorf("ids[%d] not in descending id order", i)
		}
	}
}

func TestFeedOnlyShowsVisiblePublishedWorks(t *testing.T) {
	s, d, _ := newTestService(t)
	me := newDesigner(t, d)
	now := time.Now().UTC().Truncate(time.Microsecond)
	for _, status := range []string{"processing", "failed", "hidden"} {
		insertWorkRow(t, d, me, status, now)
	}
	deleting := insertWorkRow(t, d, me, "published", now)
	if _, err := d.Bun().ExecContext(context.Background(),
		"UPDATE works SET owner_hidden_at = now() WHERE id = ?", deleting); err != nil {
		t.Fatal(err)
	}
	visible := insertWorkRow(t, d, me, "published", now)

	p, err := s.Feed(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if got := workIDs(p); len(got) != 1 || got[0] != visible {
		t.Errorf("feed = %v, want [%v]", got, visible)
	}
}

func TestFeedFillsDesignerTagsAndService(t *testing.T) {
	s, d, _ := newTestService(t)
	a, b := newDesigner(t, d), newDesigner(t, d)
	if _, err := d.Bun().ExecContext(context.Background(),
		"UPDATE designers SET display_name = 'Bob' WHERE user_id = ?", b); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	wa := insertWorkRow(t, d, a, "published", now)
	wb := insertWorkRow(t, d, b, "published", now.Add(time.Second))
	tagWork(t, d, wa, "層次剪")
	serviceID := newServiceItem(t, d, b, "染髮")
	if _, err := d.Bun().ExecContext(context.Background(),
		"UPDATE works SET service_id = ? WHERE id = ?", serviceID, wb); err != nil {
		t.Fatal(err)
	}

	p, err := s.Feed(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 2 {
		t.Fatalf("got %d items", len(p.Items))
	}
	byID := map[uuid.UUID]Detail{p.Items[0].Work.ID: p.Items[0], p.Items[1].Work.ID: p.Items[1]}
	if byID[wa].Designer.DisplayName != "Amy" || byID[wb].Designer.DisplayName != "Bob" {
		t.Errorf("display names = %q, %q", byID[wa].Designer.DisplayName, byID[wb].Designer.DisplayName)
	}
	if len(byID[wa].Tags) != 1 || byID[wa].Tags[0].Name != "層次剪" {
		t.Errorf("tags = %+v", byID[wa].Tags)
	}
	if byID[wb].Service == nil || byID[wb].Service.Name != "染髮" {
		t.Errorf("service = %+v", byID[wb].Service)
	}
}

func TestFeedEmpty(t *testing.T) {
	s, _, _ := newTestService(t)
	p, err := s.Feed(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Items == nil || len(p.Items) != 0 || p.NextCursor != "" {
		t.Errorf("page = %+v", p)
	}
}

func TestFeedInvalidCursor(t *testing.T) {
	s, _, _ := newTestService(t)
	if _, err := s.Feed(context.Background(), "!!bad"); !errors.Is(err, ErrInvalidCursor) {
		t.Errorf("error = %v, want ErrInvalidCursor", err)
	}
}

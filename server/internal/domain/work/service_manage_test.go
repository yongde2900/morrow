package work

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/db"
)

func ptr[T any](v T) *T { return &v }

func syncJobs(t *testing.T, d *db.DB, id uuid.UUID) int {
	t.Helper()
	return countRows(t, d, "SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility' AND args->>'work_id' = ?", id.String())
}

func TestUpdateUnlistPinAndRelist(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	id := insertWorkRow(t, d, me, "published", time.Now().UTC())

	got, err := s.Update(ctx, me, id, UpdateInput{Pinned: ptr(true)})
	if err != nil || got.Work.PinnedAt == nil || got.Work.UnlistedAt != nil {
		t.Fatalf("pin = %+v, %v", got, err)
	}
	if n := syncJobs(t, d, id); n != 0 {
		t.Errorf("pin queued %d sync jobs, want 0 (visibility unchanged)", n)
	}

	got, err = s.Update(ctx, me, id, UpdateInput{Unlisted: ptr(true)})
	if err != nil || got.Work.UnlistedAt == nil || got.Work.PinnedAt != nil {
		t.Fatalf("unlist = %+v, %v; want unlisted and unpinned", got, err)
	}
	if n := syncJobs(t, d, id); n != 1 {
		t.Errorf("unlist queued %d sync jobs, want 1", n)
	}

	got, err = s.Update(ctx, me, id, UpdateInput{Unlisted: ptr(false)})
	if err != nil || got.Work.UnlistedAt != nil {
		t.Fatalf("relist = %+v, %v", got, err)
	}
	if n := syncJobs(t, d, id); n != 2 {
		t.Errorf("relist queued %d sync jobs in total, want 2", n)
	}
}

func TestUpdateRejects(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC()
	published := insertWorkRow(t, d, me, "published", now)
	for _, status := range []string{"processing", "failed", "hidden"} {
		id := insertWorkRow(t, d, me, status, now)
		if _, err := s.Update(ctx, me, id, UpdateInput{Pinned: ptr(true)}); !errors.Is(err, ErrWorkStatusConflict) {
			t.Errorf("%s: error = %v, want ErrWorkStatusConflict", status, err)
		}
	}
	if _, err := s.Update(ctx, me, published, UpdateInput{Unlisted: ptr(true), Pinned: ptr(true)}); !errors.Is(err, ErrWorkStatusConflict) {
		t.Errorf("unlist and pin: error = %v, want ErrWorkStatusConflict", err)
	}
	if _, err := s.Update(ctx, other, published, UpdateInput{Pinned: ptr(true)}); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("other designer: error = %v, want ErrWorkNotFound", err)
	}
}

func TestDeleteAnyStatusQueuesVideoDeletion(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC()
	for _, status := range []string{"processing", "failed", "published", "hidden"} {
		id := insertWorkRow(t, d, me, status, now)
		var videoID string
		if err := d.Bun().QueryRowContext(ctx, "SELECT video_id FROM works WHERE id = ?", id).Scan(&videoID); err != nil {
			t.Fatal(err)
		}
		if err := s.Delete(ctx, other, id); !errors.Is(err, ErrWorkNotFound) {
			t.Errorf("%s: other designer error = %v, want ErrWorkNotFound", status, err)
		}
		if err := s.Delete(ctx, me, id); err != nil {
			t.Fatalf("%s: Delete() error = %v", status, err)
		}
		if n := countRows(t, d, "SELECT count(*) FROM works WHERE id = ?", id); n != 0 {
			t.Errorf("%s: work still exists", status)
		}
		if n := countRows(t, d, "SELECT count(*) FROM river_job WHERE kind = 'work_delete_video' AND args->>'video_id' = ?", videoID); n != 1 {
			t.Errorf("%s: queued %d delete jobs, want 1", status, n)
		}
	}
}

func managedTimes(t *testing.T, d *db.DB, id uuid.UUID) (unlisted, pinned *time.Time) {
	t.Helper()
	err := d.Bun().QueryRowContext(context.Background(), "SELECT unlisted_at, pinned_at FROM works WHERE id = ?", id).Scan(&unlisted, &pinned)
	if err != nil {
		t.Fatal(err)
	}
	return unlisted, pinned
}

func TestUpdateRepeatedKeepsTimestamps(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	pinnedID := insertWorkRow(t, d, me, "published", time.Now().UTC())
	unlistedID := insertWorkRow(t, d, me, "published", time.Now().UTC())
	if _, err := s.Update(ctx, me, pinnedID, UpdateInput{Pinned: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(ctx, me, unlistedID, UpdateInput{Unlisted: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	_, pinnedBefore := managedTimes(t, d, pinnedID)
	unlistedBefore, _ := managedTimes(t, d, unlistedID)

	if _, err := s.Update(ctx, me, pinnedID, UpdateInput{Pinned: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(ctx, me, unlistedID, UpdateInput{Unlisted: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if _, pinnedAfter := managedTimes(t, d, pinnedID); !pinnedAfter.Equal(*pinnedBefore) {
		t.Errorf("pinned_at = %v, want %v kept", pinnedAfter, pinnedBefore)
	}
	if unlistedAfter, _ := managedTimes(t, d, unlistedID); !unlistedAfter.Equal(*unlistedBefore) {
		t.Errorf("unlisted_at = %v, want %v kept", unlistedAfter, unlistedBefore)
	}
	if n := syncJobs(t, d, unlistedID); n != 1 {
		t.Errorf("repeated unlist queued %d sync jobs in total, want 1", n)
	}
}

func TestUpdateRelistAndPinTogether(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	id := insertWorkRow(t, d, me, "published", time.Now().UTC())
	if _, err := s.Update(ctx, me, id, UpdateInput{Unlisted: ptr(true)}); err != nil {
		t.Fatal(err)
	}

	got, err := s.Update(ctx, me, id, UpdateInput{Unlisted: ptr(false), Pinned: ptr(true)})
	if err != nil || got.Work.UnlistedAt != nil || got.Work.PinnedAt == nil {
		t.Fatalf("relist and pin = %+v, %v; want listed and pinned", got, err)
	}
	if n := syncJobs(t, d, id); n != 2 {
		t.Errorf("queued %d sync jobs in total, want 2 (unlist, relist)", n)
	}
}

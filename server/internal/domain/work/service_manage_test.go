package work

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/domain/designer"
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

func setDuration(t *testing.T, d *db.DB, id uuid.UUID, ms int) {
	t.Helper()
	if _, err := d.Bun().ExecContext(context.Background(), "UPDATE works SET duration_ms = ? WHERE id = ?", ms, id); err != nil {
		t.Fatal(err)
	}
}

func storedWork(t *testing.T, d *db.DB, id uuid.UUID) Work {
	t.Helper()
	var w Work
	if err := d.Bun().NewSelect().Model(&w).Where("id = ?", id).Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	return w
}

func sameTime(a, b *time.Time) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && a.Equal(*b))
}

func validContent() ContentInput {
	return ContentInput{Description: "  改過的描述 ", Tags: []string{"#挑染", "短髮", "挑染"}, CoverTimeMS: 3000}
}

func TestUpdateContent(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	now := time.Now().UTC()
	service := newServiceItem(t, d, me, "剪髮")
	pinned := insertWorkRow(t, d, me, "published", now)
	unlisted := insertWorkRow(t, d, me, "published", now)
	hidden := insertWorkRow(t, d, me, "hidden", now)
	if _, err := s.Update(ctx, me, pinned, UpdateInput{Pinned: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(ctx, me, unlisted, UpdateInput{Unlisted: ptr(true)}); err != nil {
		t.Fatal(err)
	}

	for name, id := range map[string]uuid.UUID{"pinned": pinned, "unlisted": unlisted, "hidden": hidden} {
		setDuration(t, d, id, 10_000)
		before := storedWork(t, d, id)
		in := validContent()
		in.ServiceID = &service
		got, err := s.UpdateContent(ctx, me, id, in)
		if err != nil {
			t.Fatalf("%s: UpdateContent() error = %v", name, err)
		}
		w := got.Work
		if w.Description != "改過的描述" || w.CoverTimeMS != 3000 || w.ServiceID == nil || *w.ServiceID != service {
			t.Errorf("%s: Work = %+v", name, w)
		}
		var tags []string
		for _, tag := range got.Tags {
			tags = append(tags, tag.Name)
		}
		if !reflect.DeepEqual(tags, []string{"挑染", "短髮"}) {
			t.Errorf("%s: tags = %v, want [挑染 短髮]", name, tags)
		}
		if got.Service == nil || got.Service.Name != "剪髮" {
			t.Errorf("%s: Service = %+v", name, got.Service)
		}
		after := storedWork(t, d, id)
		if after.Description != "改過的描述" || after.CoverTimeMS != 3000 || len(after.TagIDs) != 2 {
			t.Errorf("%s: stored = %+v", name, after)
		}
		if after.Status != before.Status || !sameTime(after.UnlistedAt, before.UnlistedAt) ||
			!sameTime(after.PinnedAt, before.PinnedAt) || !sameTime(after.PublishedAt, before.PublishedAt) {
			t.Errorf("%s: state changed: before %+v, after %+v", name, before, after)
		}
	}
	if n := countRows(t, d, "SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility'"); n != 1 {
		t.Errorf("sync jobs = %d, want 1 (only the unlist above)", n)
	}

	got, err := s.UpdateContent(ctx, me, pinned, validContent())
	if err != nil || got.Work.ServiceID != nil || got.Service != nil {
		t.Fatalf("without service = %+v, %v; want no service", got, err)
	}
	if storedWork(t, d, pinned).ServiceID != nil {
		t.Error("stored service_id not cleared")
	}
}

func TestUpdateContentRejects(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC()
	for _, status := range []string{"processing", "failed"} {
		id := insertWorkRow(t, d, me, status, now)
		if _, err := s.UpdateContent(ctx, me, id, validContent()); !errors.Is(err, ErrWorkStatusConflict) {
			t.Errorf("%s: error = %v, want ErrWorkStatusConflict", status, err)
		}
	}

	id := insertWorkRow(t, d, me, "published", now)
	setDuration(t, d, id, 10_000)
	if _, err := s.UpdateContent(ctx, other, id, validContent()); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("other designer: error = %v, want ErrWorkNotFound", err)
	}
	othersService := newServiceItem(t, d, other, "燙髮")
	missing := uuid.Must(uuid.NewV7())
	for _, sid := range []uuid.UUID{othersService, missing} {
		in := validContent()
		in.ServiceID = &sid
		if _, err := s.UpdateContent(ctx, me, id, in); !errors.Is(err, designer.ErrServiceNotFound) {
			t.Errorf("service %v: error = %v, want ErrServiceNotFound", sid, err)
		}
	}
	for _, ms := range []int{10_000, 12_000} {
		in := validContent()
		in.CoverTimeMS = ms
		if _, err := s.UpdateContent(ctx, me, id, in); err == nil || err.Error() != ErrCoverAfterEnd.Error() {
			t.Errorf("cover %d: error = %v, want ErrCoverAfterEnd", ms, err)
		}
	}
	invalid := []struct {
		name   string
		modify func(*ContentInput)
		want   error
	}{
		{"no tags", func(in *ContentInput) { in.Tags = nil }, ErrInvalidTags},
		{"description too long", func(in *ContentInput) { in.Description = strings.Repeat("字", 301) }, ErrInvalidDescription},
		{"negative cover", func(in *ContentInput) { in.CoverTimeMS = -1 }, ErrInvalidCoverTime},
	}
	for _, tc := range invalid {
		in := validContent()
		tc.modify(&in)
		if _, err := s.UpdateContent(ctx, me, id, in); !errors.Is(err, tc.want) {
			t.Errorf("%s: error = %v, want %v", tc.name, err, tc.want)
		}
	}
	if w := storedWork(t, d, id); w.Description != "" || w.CoverTimeMS != 0 {
		t.Errorf("rejected updates changed the work: %+v", w)
	}

	in := validContent()
	in.CoverTimeMS = 9_999
	if _, err := s.UpdateContent(ctx, me, id, in); err != nil {
		t.Errorf("cover just before the end: error = %v", err)
	}
}

func TestPublishTranscodedDraftQueuesModeration(t *testing.T) {
	s, d, _ := newTestService(t)
	designerID := newDesigner(t, d)
	id := insertWithStatus(t, d, designerID, "draft")
	setDuration(t, d, id, 30000)

	detail, err := s.Update(context.Background(), designerID, id, UpdateInput{Draft: ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Work.Status != StatusProcessing {
		t.Errorf("Status = %q, want processing", detail.Work.Status)
	}
	if n := moderateJobs(t, d, id); n != 1 {
		t.Fatalf("moderate jobs = %d, want 1", n)
	}
	if err := s.Moderate(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if got := storedWork(t, d, id); got.Status != StatusPublished || got.PublishedAt == nil {
		t.Errorf("after Moderate: status %q, published_at %v; want published with a time", got.Status, got.PublishedAt)
	}
}

func TestPublishUntranscodedDraftWaitsForTheVideo(t *testing.T) {
	s, d, _ := newTestService(t)
	designerID := newDesigner(t, d)
	id := insertProcessing(t, d, designerID, "v1", 0, time.Now())
	setWork(t, d, id, "status = 'draft'")

	detail, err := s.Update(context.Background(), designerID, id, UpdateInput{Draft: ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Work.Status != StatusProcessing || moderateJobs(t, d, id) != 0 {
		t.Fatalf("status %q, moderate jobs %d; want processing, 0", detail.Work.Status, moderateJobs(t, d, id))
	}
	if err := s.HandleVideoEvent(context.Background(), ready("v1", 30*time.Second, 720, 1280)); err != nil {
		t.Fatal(err)
	}
	if n := moderateJobs(t, d, id); n != 1 {
		t.Fatalf("moderate jobs after transcode = %d, want 1", n)
	}
}

func TestPublishRequiresADraft(t *testing.T) {
	s, d, _ := newTestService(t)
	me := newDesigner(t, d)
	for _, status := range []string{"published", "processing", "hidden", "failed"} {
		id := insertWithStatus(t, d, me, status)
		if _, err := s.Update(context.Background(), me, id, UpdateInput{Draft: ptr(false)}); !errors.Is(err, ErrWorkStatusConflict) {
			t.Errorf("%s: error = %v, want ErrWorkStatusConflict", status, err)
		}
		if got := storedWork(t, d, id).Status; string(got) != status {
			t.Errorf("%s: status changed to %q", status, got)
		}
	}
}

func TestDraftTrueIsInvalid(t *testing.T) {
	s, d, _ := newTestService(t)
	me := newDesigner(t, d)
	id := insertWithStatus(t, d, me, "published")
	if _, err := s.Update(context.Background(), me, id, UpdateInput{Draft: ptr(true)}); !errors.Is(err, ErrInvalidDraft) {
		t.Errorf("error = %v, want ErrInvalidDraft", err)
	}
}

func TestDraftCannotBeCombined(t *testing.T) {
	s, d, _ := newTestService(t)
	me := newDesigner(t, d)
	id := insertWithStatus(t, d, me, "draft")
	for _, in := range []UpdateInput{{Draft: ptr(false), Pinned: ptr(true)}, {Draft: ptr(false), Unlisted: ptr(false)}} {
		if _, err := s.Update(context.Background(), me, id, in); !errors.Is(err, ErrWorkStatusConflict) {
			t.Errorf("%+v: error = %v, want ErrWorkStatusConflict", in, err)
		}
	}
}

func TestDraftCannotBeUnlistedOrPinned(t *testing.T) {
	s, d, _ := newTestService(t)
	me := newDesigner(t, d)
	id := insertWithStatus(t, d, me, "draft")
	for _, in := range []UpdateInput{{Unlisted: ptr(true)}, {Pinned: ptr(true)}} {
		if _, err := s.Update(context.Background(), me, id, in); !errors.Is(err, ErrWorkStatusConflict) {
			t.Errorf("%+v: error = %v, want ErrWorkStatusConflict", in, err)
		}
	}
}

func TestUpdateContentOfADraft(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	id := insertWithStatus(t, d, me, "draft")
	setDuration(t, d, id, 10_000)
	in := validContent()
	in.CoverTimeMS = 12_000
	if _, err := s.UpdateContent(ctx, me, id, in); err == nil || err.Error() != ErrCoverAfterEnd.Error() {
		t.Errorf("cover past end: error = %v, want ErrCoverAfterEnd", err)
	}
	in.CoverTimeMS = 9_000
	if _, err := s.UpdateContent(ctx, me, id, in); err != nil {
		t.Errorf("transcoded draft: %v", err)
	}

	untranscoded := insertWithStatus(t, d, me, "draft")
	in.CoverTimeMS = 100_000
	if _, err := s.UpdateContent(ctx, me, untranscoded, in); err != nil {
		t.Errorf("untranscoded draft: %v", err)
	}
	if got := storedWork(t, d, untranscoded).CoverTimeMS; got != 100_000 {
		t.Errorf("CoverTimeMS = %d, want 100000", got)
	}
}

func TestPublishOthersDraftIsNotFound(t *testing.T) {
	s, d, _ := newTestService(t)
	me, other := newDesigner(t, d), newDesigner(t, d)
	id := insertWithStatus(t, d, me, "draft")
	if _, err := s.Update(context.Background(), other, id, UpdateInput{Draft: ptr(false)}); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("error = %v, want ErrWorkNotFound", err)
	}
}

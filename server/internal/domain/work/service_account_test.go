package work

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/platform/db"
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

	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.HideUser(ctx, tx, me) }); err != nil {
		t.Fatalf("HideUser() error = %v", err)
	}
	if p, err := s.ListPublished(ctx, me, ""); err != nil || len(p.Items) != 0 {
		t.Errorf("ListPublished() = %v, %v; want no works", p, err)
	}
	if _, err := s.Get(ctx, mine, uuid.Nil); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("Get() error = %v, want ErrWorkNotFound", err)
	}
	tags, err := s.SearchTags(ctx, CategoryHair, "bob")
	if err != nil || len(tags) != 1 || tags[0].WorkCount != 1 {
		t.Errorf("SearchTags() = %v, %v; want workCount 1 (only the other designer's work)", tags, err)
	}
	if p, err := s.ListMine(ctx, me, FilterAll, ""); err != nil || len(p.Items) != 2 {
		t.Errorf("ListMine() = %v, %v; want both works", p, err)
	}
	if got := countRows(t, d, "SELECT count(*) FROM works WHERE owner_hidden_at IS NOT NULL AND id IN (?, ?)", mine, processing); got != 2 {
		t.Errorf("owner-hidden works = %d, want 2", got)
	}
	if got := countRows(t, d, "SELECT count(*) FROM works WHERE owner_hidden_at IS NOT NULL AND id = ?", theirs); got != 0 {
		t.Errorf("other designer's work was hidden")
	}

	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.UnhideUser(ctx, tx, me) }); err != nil {
		t.Fatalf("UnhideUser() error = %v", err)
	}
	if _, err := s.Get(ctx, mine, uuid.Nil); err != nil {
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

	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.DeleteUserData(ctx, tx, me) }); err != nil {
		t.Fatalf("DeleteUserData() error = %v", err)
	}
	if len(fake.deleted) != 0 {
		t.Errorf("videos deleted inside the transaction: %v", fake.deleted)
	}
	wantVideos := []string{"v-" + a.String(), "v-" + b.String()}
	slices.Sort(wantVideos)
	if got := deleteVideoJobs(t, d); !slices.Equal(got, wantVideos) {
		t.Errorf("work_delete_video jobs = %v, want %v", got, wantVideos)
	}
	if n := countRows(t, d, "SELECT count(*) FROM works WHERE designer_id = ?", me); n != 0 {
		t.Errorf("works left = %d, want 0", n)
	}
	if n := countRows(t, d, "SELECT count(*) FROM style_tags"); n != tagsBefore {
		t.Errorf("style_tags = %d, want %d", n, tagsBefore)
	}
	if n := countRows(t, d, "SELECT count(*) FROM works WHERE id = ?", theirs); n != 1 {
		t.Errorf("other designer's work was deleted")
	}
}

// 呼叫者的交易 rollback 時，作品留著，刪除影片的工作也一起取消。
func TestDeleteUserDataRollsBackWithTheTransaction(t *testing.T) {
	s, d, _ := newTestService(t)
	me := newDesigner(t, d)
	now := time.Now().UTC()
	insertWorkRow(t, d, me, "published", now)
	insertWorkRow(t, d, me, "processing", now)
	errLater := errors.New("later step failed")

	err := d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		if err := s.DeleteUserData(ctx, tx, me); err != nil {
			return err
		}
		return errLater
	})
	if !errors.Is(err, errLater) {
		t.Fatalf("RunInTx() error = %v, want %v", err, errLater)
	}
	if n := countRows(t, d, "SELECT count(*) FROM works WHERE designer_id = ?", me); n != 2 {
		t.Errorf("works = %d, want 2", n)
	}
	if got := deleteVideoJobs(t, d); len(got) != 0 {
		t.Errorf("work_delete_video jobs = %v, want none", got)
	}
}

// DeleteVideo 把影片服務的錯誤原樣回傳，讓 River 重試。
func TestDeleteVideoReturnsTheVideoServiceError(t *testing.T) {
	s, _, fake := newTestService(t)
	ctx := context.Background()
	if err := s.DeleteVideo(ctx, "v1"); err != nil {
		t.Fatalf("DeleteVideo() error = %v", err)
	}
	fake.deleteErr = errors.New("cloudflare down")
	if err := s.DeleteVideo(ctx, "v2"); !errors.Is(err, fake.deleteErr) {
		t.Fatalf("DeleteVideo() error = %v, want %v", err, fake.deleteErr)
	}
	if want := []string{"v1", "v2"}; !slices.Equal(fake.deleted, want) {
		t.Errorf("deleted = %v, want %v", fake.deleted, want)
	}
}

// deleteVideoJobs 回傳排進 River 的 work_delete_video 工作的影片 id，已排序。
func deleteVideoJobs(t *testing.T, d *db.DB) []string {
	t.Helper()
	var ids []string
	err := d.Bun().NewRaw("SELECT args->>'video_id' FROM river_job WHERE kind = 'work_delete_video' ORDER BY 1").
		Scan(context.Background(), &ids)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestDeleteUserDataWithoutWorksIsNotAnError(t *testing.T) {
	s, d, fake := newTestService(t)
	err := d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error { return s.DeleteUserData(ctx, tx, newDesigner(t, d)) })
	if err != nil {
		t.Fatalf("DeleteUserData() error = %v", err)
	}
	if len(fake.deleted) != 0 {
		t.Errorf("deleted = %v, want none", fake.deleted)
	}
}

// 只有 published 而且設計師沒下架的作品，公開狀態會因帳號刪除而改變，才需要排對齊工作。
func TestHideUserQueuesSyncForListedPublishedWorks(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC()
	listed := insertWorkRow(t, d, me, "published", now)
	unlisted := insertWorkRow(t, d, me, "published", now)
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET unlisted_at = now() WHERE id = ?", unlisted); err != nil {
		t.Fatal(err)
	}
	hidden := insertWorkRow(t, d, me, "hidden", now)
	processing := insertWorkRow(t, d, me, "processing", now)
	failed := insertWorkRow(t, d, me, "failed", now)
	theirs := insertWorkRow(t, d, other, "published", now)
	unchanged := []uuid.UUID{unlisted, hidden, processing, failed, theirs}

	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.HideUser(ctx, tx, me) }); err != nil {
		t.Fatalf("HideUser() error = %v", err)
	}
	if n := syncJobs(t, d, listed); n != 1 {
		t.Errorf("HideUser queued %d sync jobs for the listed work, want 1", n)
	}
	for _, id := range unchanged {
		if n := syncJobs(t, d, id); n != 0 {
			t.Errorf("HideUser queued %d sync jobs for work %s, want 0", n, id)
		}
	}

	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.UnhideUser(ctx, tx, me) }); err != nil {
		t.Fatalf("UnhideUser() error = %v", err)
	}
	if n := syncJobs(t, d, listed); n != 2 {
		t.Errorf("HideUser+UnhideUser queued %d sync jobs for the listed work, want 2", n)
	}
	for _, id := range unchanged {
		if n := syncJobs(t, d, id); n != 0 {
			t.Errorf("UnhideUser queued %d sync jobs for work %s, want 0", n, id)
		}
	}
}

func TestHideUserRolledBackQueuesNothing(t *testing.T) {
	s, d, _ := newTestService(t)
	me := newDesigner(t, d)
	id := insertWorkRow(t, d, me, "published", time.Now().UTC())
	boom := errors.New("boom")

	err := d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		if err := s.HideUser(ctx, tx, me); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("RunInTx() error = %v, want boom", err)
	}
	if n := syncJobs(t, d, id); n != 0 {
		t.Fatalf("rolled-back HideUser left %d sync jobs, want 0", n)
	}
}

func TestHideUserWithoutWorksIsNotAnError(t *testing.T) {
	s, d, _ := newTestService(t)
	me := newDesigner(t, d)
	if err := d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error { return s.HideUser(ctx, tx, me) }); err != nil {
		t.Fatalf("HideUser() error = %v", err)
	}
	if n := countRows(t, d, "SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility'"); n != 0 {
		t.Fatalf("sync jobs = %d, want 0", n)
	}
}

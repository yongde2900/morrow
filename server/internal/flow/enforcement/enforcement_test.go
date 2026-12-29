package enforcement

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/domain/moderation"
	"github.com/yongde2900/morrow/server/internal/domain/work"
	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	"github.com/yongde2900/morrow/server/internal/platform/river"
)

// fakeVideo 滿足 work.VideoHost；enforcement 不呼叫影片服務，對齊由 worker 執行。
type fakeVideo struct{}

func (fakeVideo) SetPublic(context.Context, string, bool) error {
	return errors.New("unexpected SetPublic")
}

func (fakeVideo) CreateUpload(context.Context, int64, time.Duration) (string, string, error) {
	return "", "", errors.New("unexpected CreateUpload")
}
func (fakeVideo) Delete(context.Context, string) error { return errors.New("unexpected Delete") }
func (fakeVideo) Status(context.Context, string) (cloudflare.Event, error) {
	return cloudflare.Event{}, errors.New("unexpected Status")
}
func (fakeVideo) PlaybackURL(string) string                                  { return "" }
func (fakeVideo) ThumbnailURL(string, time.Duration) string                  { return "" }
func (fakeVideo) SignedPlaybackURL(string, time.Time) string                 { return "" }
func (fakeVideo) SignedThumbnailURL(string, time.Duration, time.Time) string { return "" }

type fixture struct {
	db         *db.DB
	moderation *moderation.Service
	svc        *Service
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	d := dbtest.New(t)
	inserter, err := river.NewInserter(d)
	if err != nil {
		t.Fatal(err)
	}
	workSvc := work.NewService(d, designer.NewService(d, auth.NewService(d, nil)), fakeVideo{}, inserter)
	modSvc := moderation.NewService(d)
	return fixture{db: d, moderation: modSvc, svc: NewService(d, workSvc, modSvc)}
}

func (f fixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := f.db.Bun().ExecContext(context.Background(), query, args...); err != nil {
		t.Fatal(err)
	}
}

// newWork 建立一位設計師和他的一支作品，回傳作品 id 和影片 id。
func (f fixture) newWork(t *testing.T, status string) (uuid.UUID, string) {
	t.Helper()
	userID, appID, workID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	videoID := "video-" + workID.String()
	f.exec(t, "INSERT INTO users (id, email, password_hash, nickname) VALUES (?, ?, 'x', 'x')", userID, userID.String()+"@example.com")
	f.exec(t, `INSERT INTO designer_applications (id, user_id, status, display_name, shop_name, instagram, skills, reviewed_at)
		VALUES (?, ?, 'approved', 'Amy', 'Mori', 'amy', '{hair}', now())`, appID, userID)
	f.exec(t, "INSERT INTO designers (user_id, application_id, display_name, skills) VALUES (?, ?, 'Amy', '{hair}')", userID, appID)
	f.exec(t, "INSERT INTO works (id, designer_id, video_id, status, cover_time_ms) VALUES (?, ?, ?, ?, 0)", workID, userID, videoID, status)
	return workID, videoID
}

func (f fixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.Bun().QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f fixture) syncJobs(t *testing.T, id uuid.UUID) int {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility' AND args->>'work_id' = ?", id.String())
}

func (f fixture) status(t *testing.T, id uuid.UUID) (status string, reason *string) {
	t.Helper()
	err := f.db.Bun().QueryRowContext(context.Background(), "SELECT status, hidden_reason FROM works WHERE id = ?", id).Scan(&status, &reason)
	if err != nil {
		t.Fatal(err)
	}
	return status, reason
}

func (f fixture) actions(t *testing.T, id uuid.UUID) []moderation.Action {
	t.Helper()
	got, err := f.moderation.Actions(context.Background(), moderation.TargetWork, id)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestHideWork(t *testing.T) {
	f := newFixture(t)
	id, _ := f.newWork(t, "published")

	if err := f.svc.HideWork(context.Background(), id, " 內容不當 "); err != nil {
		t.Fatalf("HideWork() error = %v", err)
	}
	if status, reason := f.status(t, id); status != "hidden" || reason == nil || *reason != "內容不當" {
		t.Fatalf("work = %s/%v, want hidden/內容不當", status, reason)
	}
	acts := f.actions(t, id)
	if len(acts) != 1 || acts[0].Action != "hide" || acts[0].Reason == nil || *acts[0].Reason != "內容不當" {
		t.Fatalf("actions = %+v, want one hide with reason", acts)
	}
	if n := f.syncJobs(t, id); n != 1 {
		t.Fatalf("sync jobs = %d, want 1", n)
	}
}

func TestHideWorkRecordFailureKeepsWorkPublished(t *testing.T) {
	f := newFixture(t)
	id, _ := f.newWork(t, "published")
	f.exec(t, "ALTER TABLE moderation_actions RENAME TO moderation_actions_off")

	if err := f.svc.HideWork(context.Background(), id, "原因"); err == nil {
		t.Fatal("HideWork() error = nil, want the Record error")
	}
	if status, reason := f.status(t, id); status != "published" || reason != nil {
		t.Fatalf("work = %s/%v, want published without reason", status, reason)
	}
	if n := f.syncJobs(t, id); n != 0 {
		t.Fatalf("sync jobs = %d, want 0 (rolled back with the transaction)", n)
	}
}

func TestHideWorkInvalidReasonOrMissingWork(t *testing.T) {
	f := newFixture(t)
	id, _ := f.newWork(t, "published")

	if err := f.svc.HideWork(context.Background(), id, "  "); !errors.Is(err, work.ErrInvalidHiddenReason) {
		t.Fatalf("HideWork(blank) error = %v, want ErrInvalidHiddenReason", err)
	}
	if err := f.svc.HideWork(context.Background(), uuid.Must(uuid.NewV7()), "原因"); !errors.Is(err, work.ErrWorkNotFound) {
		t.Fatalf("HideWork(missing) error = %v, want ErrWorkNotFound", err)
	}
	if n := f.count(t, "SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility'"); n != 0 {
		t.Fatalf("sync jobs = %d, want 0", n)
	}
	if n := len(f.actions(t, id)); n != 0 {
		t.Fatalf("actions = %d, want 0", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation_actions"); n != 0 {
		t.Fatalf("moderation_actions rows = %d, want 0", n)
	}
}

func TestUnhideWork(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id, _ := f.newWork(t, "published")
	if err := f.svc.HideWork(ctx, id, "原因"); err != nil {
		t.Fatal(err)
	}

	if err := f.svc.UnhideWork(ctx, id); err != nil {
		t.Fatalf("UnhideWork() error = %v", err)
	}
	if status, reason := f.status(t, id); status != "published" || reason != nil {
		t.Fatalf("work = %s/%v, want published without reason", status, reason)
	}
	acts := f.actions(t, id)
	if len(acts) != 2 || acts[0].Action != "unhide" || acts[0].Reason != nil || acts[1].Action != "hide" {
		t.Fatalf("actions = %+v, want unhide then hide", acts)
	}
	if n := f.syncJobs(t, id); n != 2 {
		t.Fatalf("sync jobs = %d, want 2 (hide and unhide)", n)
	}
}

func TestUnhideWorkRecordFailureKeepsWorkHidden(t *testing.T) {
	f := newFixture(t)
	id, _ := f.newWork(t, "hidden")
	f.exec(t, "ALTER TABLE moderation_actions RENAME TO moderation_actions_off")

	if err := f.svc.UnhideWork(context.Background(), id); err == nil {
		t.Fatal("UnhideWork() error = nil, want the Record error")
	}
	if status, _ := f.status(t, id); status != "hidden" {
		t.Fatalf("status = %q, want hidden", status)
	}
	if n := f.syncJobs(t, id); n != 0 {
		t.Fatalf("sync jobs = %d, want 0 (rolled back with the transaction)", n)
	}
}

func TestHideWorkTwiceConflictsWithoutSideEffects(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id, _ := f.newWork(t, "published")
	if err := f.svc.HideWork(ctx, id, "原因"); err != nil {
		t.Fatal(err)
	}

	if err := f.svc.HideWork(ctx, id, "原因"); !errors.Is(err, work.ErrWorkStatusConflict) {
		t.Fatalf("second HideWork() error = %v, want ErrWorkStatusConflict", err)
	}
	if n := len(f.actions(t, id)); n != 1 {
		t.Fatalf("actions = %d, want 1", n)
	}
	if n := f.syncJobs(t, id); n != 1 {
		t.Fatalf("sync jobs = %d, want 1", n)
	}
}

// 設計師刪除被管理員下架的作品後，moderation 的紀錄還在。
func TestDeleteHiddenWorkKeepsModerationActions(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id, _ := f.newWork(t, "published")
	if err := f.svc.HideWork(ctx, id, "內容不當"); err != nil {
		t.Fatalf("HideWork() error = %v", err)
	}
	var designerID uuid.UUID
	if err := f.db.Bun().QueryRowContext(ctx, "SELECT designer_id FROM works WHERE id = ?", id).Scan(&designerID); err != nil {
		t.Fatal(err)
	}
	inserter, err := river.NewInserter(f.db)
	if err != nil {
		t.Fatal(err)
	}
	workSvc := work.NewService(f.db, designer.NewService(f.db, auth.NewService(f.db, nil)), fakeVideo{}, inserter)

	if err := workSvc.Delete(ctx, designerID, id); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM works WHERE id = ?", id); n != 0 {
		t.Errorf("work still exists")
	}
	if acts := f.actions(t, id); len(acts) != 1 || acts[0].Action != "hide" {
		t.Fatalf("actions = %+v, want the hide record kept", acts)
	}
}

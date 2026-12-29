package worker_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/domain/work"
	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	platformriver "github.com/yongde2900/morrow/server/internal/platform/river"
	"github.com/yongde2900/morrow/server/internal/worker"
)

// stubVideo 只記錄 SetPublic；其他方法 worker 的測試用不到。
type setPublicCall struct {
	VideoID string
	Public  bool
}

type stubVideo struct {
	setPublic []setPublicCall
}

func (v *stubVideo) CreateUpload(context.Context, int64, time.Duration) (string, string, error) {
	return "", "", nil
}

func (v *stubVideo) SetPublic(_ context.Context, videoID string, public bool) error {
	v.setPublic = append(v.setPublic, setPublicCall{videoID, public})
	return nil
}

func (v *stubVideo) Delete(context.Context, string) error { return nil }

func (v *stubVideo) Status(context.Context, string) (cloudflare.Event, error) {
	return cloudflare.Event{}, cloudflare.ErrVideoNotFound
}

func (v *stubVideo) PlaybackURL(string) string                                  { return "" }
func (v *stubVideo) ThumbnailURL(string, time.Duration) string                  { return "" }
func (v *stubVideo) SignedPlaybackURL(string, time.Time) string                 { return "" }
func (v *stubVideo) SignedThumbnailURL(string, time.Duration, time.Time) string { return "" }

func newWorkService(t *testing.T) (*work.Service, *db.DB, *stubVideo) {
	t.Helper()
	d := dbtest.New(t)
	inserter, err := platformriver.NewInserter(d)
	if err != nil {
		t.Fatal(err)
	}
	video := &stubVideo{}
	return work.NewService(d, designer.NewService(d, auth.NewService(d, nil)), video, inserter), d, video
}

// insertWork 建立一位設計師和一支作品。
func insertWork(t *testing.T, d *db.DB, videoID string, createdAt time.Time, transcoded bool) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	userID, appID, workID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	stmts := []struct {
		query string
		args  []any
	}{
		{"INSERT INTO users (id, email, password_hash, nickname) VALUES (?, ?, 'x', 'x')", []any{userID, userID.String() + "@example.com"}},
		{`INSERT INTO designer_applications (id, user_id, status, display_name, shop_name, instagram, skills, reviewed_at)
		  VALUES (?, ?, 'approved', 'Amy', 'Mori', 'amy', '{hair}', now())`, []any{appID, userID}},
		{"INSERT INTO designers (user_id, application_id, display_name, skills) VALUES (?, ?, 'Amy', '{hair}')", []any{userID, appID}},
		{"INSERT INTO works (id, designer_id, video_id, status, cover_time_ms, created_at) VALUES (?, ?, ?, 'processing', 0, ?)", []any{workID, userID, videoID, createdAt}},
	}
	for _, s := range stmts {
		if _, err := d.Bun().ExecContext(ctx, s.query, s.args...); err != nil {
			t.Fatal(err)
		}
	}
	if transcoded {
		if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET duration_ms = 30000, width = 1080, height = 1920 WHERE id = ?", workID); err != nil {
			t.Fatal(err)
		}
	}
	return workID
}

func workStatus(t *testing.T, d *db.DB, id uuid.UUID) string {
	t.Helper()
	var status string
	if err := d.Bun().QueryRowContext(context.Background(), "SELECT status FROM works WHERE id = ?", id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func TestWorkModerateCallsModerate(t *testing.T) {
	svc, d, video := newWorkService(t)
	id := insertWork(t, d, "v1", time.Now(), true)

	err := worker.NewWorkModerate(svc).Work(context.Background(), &river.Job[work.ModerateArgs]{Args: work.ModerateArgs{WorkID: id}})
	if err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if got := workStatus(t, d, id); got != "published" {
		t.Fatalf("status = %s, want published", got)
	}
	var jobs int
	if err := d.Bun().QueryRowContext(context.Background(),
		"SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility' AND args->>'work_id' = ?", id.String()).Scan(&jobs); err != nil {
		t.Fatal(err)
	}
	if jobs != 1 {
		t.Fatalf("sync jobs = %d, want 1", jobs)
	}
	if len(video.setPublic) != 0 {
		t.Fatalf("SetPublic calls = %v, want none", video.setPublic)
	}
}

func TestWorkReconcileCallsReconcile(t *testing.T) {
	svc, d, _ := newWorkService(t)
	id := insertWork(t, d, "v1", time.Now().Add(-25*time.Hour), false)

	if err := worker.NewWorkReconcile(svc).Work(context.Background(), &river.Job[work.ReconcileArgs]{}); err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if got := workStatus(t, d, id); got != "failed" {
		t.Fatalf("status = %s, want failed (expired)", got)
	}
}

func TestWorkSyncVisibilityCallsSetPublic(t *testing.T) {
	for name, c := range map[string]struct {
		unlisted bool
		want     bool
	}{
		"published and listed": {false, true},
		"unlisted":             {true, false},
	} {
		t.Run(name, func(t *testing.T) {
			svc, d, video := newWorkService(t)
			id := insertWork(t, d, "v1", time.Now(), true)
			if _, err := d.Bun().ExecContext(context.Background(),
				"UPDATE works SET status = 'published', published_at = now(), unlisted_at = CASE WHEN ? THEN now() END WHERE id = ?", c.unlisted, id); err != nil {
				t.Fatal(err)
			}

			err := worker.NewWorkSyncVisibility(svc).Work(context.Background(), &river.Job[work.SyncVisibilityArgs]{Args: work.SyncVisibilityArgs{WorkID: id}})
			if err != nil {
				t.Fatalf("Work() error = %v", err)
			}
			if len(video.setPublic) != 1 || video.setPublic[0] != (setPublicCall{"v1", c.want}) {
				t.Fatalf("SetPublic calls = %v, want [{v1 %v}]", video.setPublic, c.want)
			}
		})
	}
}

func TestWorkSyncVisibilityIgnoresDeletedWork(t *testing.T) {
	svc, _, video := newWorkService(t)

	err := worker.NewWorkSyncVisibility(svc).Work(context.Background(), &river.Job[work.SyncVisibilityArgs]{Args: work.SyncVisibilityArgs{WorkID: uuid.Must(uuid.NewV7())}})
	if err != nil {
		t.Fatalf("Work() error = %v, want nil", err)
	}
	if len(video.setPublic) != 0 {
		t.Fatalf("SetPublic calls = %v, want none", video.setPublic)
	}
}

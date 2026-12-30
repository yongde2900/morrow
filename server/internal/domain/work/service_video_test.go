package work

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/logtest"
)

// insertProcessing 直接新增一支處理中的作品，createdAt 由測試決定。
func insertProcessing(t *testing.T, d *db.DB, designerID uuid.UUID, videoID string, coverMS int, createdAt time.Time) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	_, err := d.Bun().ExecContext(context.Background(),
		"INSERT INTO works (id, designer_id, video_id, status, cover_time_ms, created_at) VALUES (?, ?, ?, 'processing', ?, ?)",
		id, designerID, videoID, coverMS, createdAt)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

type workRow struct {
	Status      string
	Failure     *string
	DurationMS  *int
	Width       *int
	Height      *int
	CoverTimeMS int
	PublishedAt *time.Time
}

func loadWork(t *testing.T, d *db.DB, id uuid.UUID) workRow {
	t.Helper()
	var r workRow
	err := d.Bun().QueryRowContext(context.Background(),
		"SELECT status, failure_reason, duration_ms, width, height, cover_time_ms, published_at FROM works WHERE id = ?", id).
		Scan(&r.Status, &r.Failure, &r.DurationMS, &r.Width, &r.Height, &r.CoverTimeMS, &r.PublishedAt)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func ready(videoID string, d time.Duration, w, h int) cloudflare.Event {
	return cloudflare.Event{VideoID: videoID, Ready: true, Duration: d, Width: w, Height: h}
}

func moderateJobs(t *testing.T, d *db.DB, id uuid.UUID) int {
	t.Helper()
	return countRows(t, d, "SELECT count(*) FROM river_job WHERE kind = 'work_moderate' AND args->>'work_id' = ?", id.String())
}

func TestHandleVideoEventReadyFillsMetadataAndSchedulesModeration(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	id := insertProcessing(t, d, newDesigner(t, d), "v1", 1500, time.Now())

	if err := s.HandleVideoEvent(ctx, ready("v1", 30*time.Second, 1080, 1920)); err != nil {
		t.Fatalf("HandleVideoEvent() error = %v", err)
	}
	r := loadWork(t, d, id)
	if r.Status != "processing" || r.DurationMS == nil || *r.DurationMS != 30000 || *r.Width != 1080 || *r.Height != 1920 {
		t.Fatalf("work = %+v, want processing with 30000ms 1080x1920", r)
	}
	if n := moderateJobs(t, d, id); n != 1 {
		t.Fatalf("work_moderate jobs = %d, want 1", n)
	}

	// 同一個事件再送一次：什麼都不做。
	if err := s.HandleVideoEvent(ctx, ready("v1", 30*time.Second, 1080, 1920)); err != nil {
		t.Fatalf("second HandleVideoEvent() error = %v", err)
	}
	if n := moderateJobs(t, d, id); n != 1 {
		t.Fatalf("work_moderate jobs after repeat = %d, want 1", n)
	}
}

func TestHandleVideoEventFailures(t *testing.T) {
	tests := []struct {
		name   string
		ev     cloudflare.Event
		reason string
	}{
		{"transcode failed", cloudflare.Event{VideoID: "v1", Failed: true}, "transcode_failed"},
		{"landscape", ready("v1", 30*time.Second, 1920, 1080), "not_vertical"},
		{"square", ready("v1", 30*time.Second, 1080, 1080), "not_vertical"},
		{"too long", ready("v1", 120600*time.Millisecond, 1080, 1920), "too_long"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, d, _ := newTestService(t)
			id := insertProcessing(t, d, newDesigner(t, d), "v1", 0, time.Now())

			if err := s.HandleVideoEvent(context.Background(), tt.ev); err != nil {
				t.Fatalf("HandleVideoEvent() error = %v", err)
			}
			r := loadWork(t, d, id)
			if r.Status != "failed" || r.Failure == nil || *r.Failure != tt.reason {
				t.Fatalf("work = %+v, want failed/%s", r, tt.reason)
			}
			if n := moderateJobs(t, d, id); n != 0 {
				t.Fatalf("work_moderate jobs = %d, want 0", n)
			}
		})
	}
}

func TestHandleVideoEventAcceptsUpToTheDurationLimit(t *testing.T) {
	s, d, _ := newTestService(t)
	id := insertProcessing(t, d, newDesigner(t, d), "v1", 0, time.Now())

	if err := s.HandleVideoEvent(context.Background(), ready("v1", 120400*time.Millisecond, 1080, 1920)); err != nil {
		t.Fatal(err)
	}
	if r := loadWork(t, d, id); r.Status != "processing" || r.DurationMS == nil || *r.DurationMS != 120400 {
		t.Fatalf("work = %+v, want processing with 120400ms", r)
	}
}

func TestHandleVideoEventLogsTranscodeFailure(t *testing.T) {
	s, d, _ := newTestService(t)
	insertProcessing(t, d, newDesigner(t, d), "v1", 0, time.Now())
	out := logtest.Capture(t)

	if err := s.HandleVideoEvent(context.Background(), cloudflare.Event{VideoID: "v1", Failed: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "level=WARN") || !strings.Contains(out.String(), "v1") {
		t.Errorf("log = %q, want a warning with the video id", out.String())
	}
}

func TestHandleVideoEventIgnores(t *testing.T) {
	t.Run("unknown video", func(t *testing.T) {
		s, d, _ := newTestService(t)
		id := insertProcessing(t, d, newDesigner(t, d), "v1", 0, time.Now())
		if err := s.HandleVideoEvent(context.Background(), ready("other", 30*time.Second, 1080, 1920)); err != nil {
			t.Fatalf("HandleVideoEvent() error = %v", err)
		}
		if r := loadWork(t, d, id); r.DurationMS != nil {
			t.Fatalf("work = %+v, want untouched", r)
		}
	})
	t.Run("not processing", func(t *testing.T) {
		s, d, _ := newTestService(t)
		id := insertProcessing(t, d, newDesigner(t, d), "v1", 0, time.Now())
		if _, err := d.Bun().ExecContext(context.Background(), "UPDATE works SET status = 'published', published_at = now() WHERE id = ?", id); err != nil {
			t.Fatal(err)
		}
		if err := s.HandleVideoEvent(context.Background(), cloudflare.Event{VideoID: "v1", Failed: true}); err != nil {
			t.Fatalf("HandleVideoEvent() error = %v", err)
		}
		if r := loadWork(t, d, id); r.Status != "published" {
			t.Fatalf("status = %s, want published", r.Status)
		}
	})
	t.Run("still processing", func(t *testing.T) {
		s, d, _ := newTestService(t)
		id := insertProcessing(t, d, newDesigner(t, d), "v1", 0, time.Now())
		if err := s.HandleVideoEvent(context.Background(), cloudflare.Event{VideoID: "v1"}); err != nil {
			t.Fatalf("HandleVideoEvent() error = %v", err)
		}
		if r := loadWork(t, d, id); r.Status != "processing" || r.DurationMS != nil {
			t.Fatalf("work = %+v, want untouched", r)
		}
	})
}

func TestHandleVideoEventClampsTheCoverTime(t *testing.T) {
	tests := []struct {
		name     string
		coverMS  int
		duration time.Duration
		want     int
	}{
		{"past the end", 30000, 10 * time.Second, 9000},
		{"video shorter than a second", 30000, 500 * time.Millisecond, 0},
		{"exactly the length", 10000, 10 * time.Second, 9000},
		{"inside the video", 1500, 10 * time.Second, 1500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, d, _ := newTestService(t)
			id := insertProcessing(t, d, newDesigner(t, d), "v1", tt.coverMS, time.Now())
			if err := s.HandleVideoEvent(context.Background(), ready("v1", tt.duration, 1080, 1920)); err != nil {
				t.Fatal(err)
			}
			if r := loadWork(t, d, id); r.CoverTimeMS != tt.want {
				t.Fatalf("cover_time_ms = %d, want %d", r.CoverTimeMS, tt.want)
			}
		})
	}
}

func TestHandleVideoEventKeepsTheWorkUntouchedWhenSchedulingFails(t *testing.T) {
	s, d, _ := newTestService(t)
	id := insertProcessing(t, d, newDesigner(t, d), "v1", 0, time.Now())
	if _, err := d.Bun().ExecContext(context.Background(), "ALTER TABLE river_job RENAME TO river_job_off"); err != nil {
		t.Fatal(err)
	}

	if err := s.HandleVideoEvent(context.Background(), ready("v1", 30*time.Second, 1080, 1920)); err == nil {
		t.Fatal("HandleVideoEvent() error = nil, want the scheduling error")
	}
	if r := loadWork(t, d, id); r.DurationMS != nil {
		t.Fatalf("duration_ms = %d, want NULL after rollback", *r.DurationMS)
	}
}

// insertTranscoded 新增一支已填長度、等待審核的作品。
func insertTranscoded(t *testing.T, d *db.DB, videoID string) uuid.UUID {
	t.Helper()
	id := insertProcessing(t, d, newDesigner(t, d), videoID, 0, time.Now())
	if _, err := d.Bun().ExecContext(context.Background(), "UPDATE works SET duration_ms = 30000, width = 1080, height = 1920 WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestModeratePublishesTheWork(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	id := insertTranscoded(t, d, "v1")

	if err := s.Moderate(ctx, id); err != nil {
		t.Fatalf("Moderate() error = %v", err)
	}
	r := loadWork(t, d, id)
	if r.Status != "published" || r.PublishedAt == nil {
		t.Fatalf("work = %+v, want published with published_at", r)
	}
	// 影片由 SyncVisibilityArgs 的工作公開，Moderate 不直接呼叫影片服務。
	if n := syncJobs(t, d, id); n != 1 {
		t.Fatalf("sync jobs = %d, want 1", n)
	}
	if len(fake.setPublic) != 0 {
		t.Fatalf("SetPublic calls = %v, want none", fake.setPublic)
	}

	if err := s.Moderate(ctx, id); err != nil {
		t.Fatalf("second Moderate() error = %v", err)
	}
	if n := syncJobs(t, d, id); n != 1 {
		t.Fatalf("sync jobs after repeat = %d, want 1", n)
	}
}

// 帳號刪除中才轉檔完成的作品：發布之後由對齊工作維持需要簽章。
func TestModerateOwnerHiddenWorkStaysSigned(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	id := insertTranscoded(t, d, "v1")
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET owner_hidden_at = now() WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}

	if err := s.Moderate(ctx, id); err != nil {
		t.Fatalf("Moderate() error = %v", err)
	}
	if n := syncJobs(t, d, id); n != 1 {
		t.Fatalf("sync jobs = %d, want 1", n)
	}
	if err := s.SyncVisibility(ctx, id); err != nil {
		t.Fatalf("SyncVisibility() error = %v", err)
	}
	want := []setPublicCall{{"v1", false}}
	if !slices.Equal(fake.setPublic, want) {
		t.Fatalf("SetPublic calls = %+v, want %+v", fake.setPublic, want)
	}
}

func TestModerateIgnoresACancelledWork(t *testing.T) {
	s, d, fake := newTestService(t)

	if err := s.Moderate(context.Background(), uuid.Must(uuid.NewV7())); err != nil {
		t.Fatalf("Moderate() error = %v", err)
	}
	if len(fake.setPublic) != 0 {
		t.Fatalf("SetPublic calls = %d, want 0", len(fake.setPublic))
	}
	if n := countRows(t, d, "SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility'"); n != 0 {
		t.Fatalf("sync jobs = %d, want 0", n)
	}
}

func TestReconcile(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)

	t.Run("skips recent works", func(t *testing.T) {
		s, d, fake := newTestService(t)
		fake.statuses = map[string]cloudflare.Event{"v1": ready("v1", 30*time.Second, 1080, 1920)}
		id := insertProcessing(t, d, newDesigner(t, d), "v1", 0, now.Add(-5*time.Minute))
		if err := s.Reconcile(context.Background(), now); err != nil {
			t.Fatal(err)
		}
		if r := loadWork(t, d, id); r.DurationMS != nil {
			t.Fatalf("work = %+v, want untouched", r)
		}
	})

	t.Run("handles a ready video", func(t *testing.T) {
		s, d, fake := newTestService(t)
		fake.statuses = map[string]cloudflare.Event{"v1": ready("v1", 30*time.Second, 1080, 1920)}
		id := insertProcessing(t, d, newDesigner(t, d), "v1", 0, now.Add(-20*time.Minute))
		if err := s.Reconcile(context.Background(), now); err != nil {
			t.Fatal(err)
		}
		if n := moderateJobs(t, d, id); n != 1 {
			t.Fatalf("work_moderate jobs = %d, want 1", n)
		}
	})

	t.Run("video not found", func(t *testing.T) {
		s, d, _ := newTestService(t)
		id := insertProcessing(t, d, newDesigner(t, d), "v1", 0, now.Add(-20*time.Minute))
		if err := s.Reconcile(context.Background(), now); err != nil {
			t.Fatal(err)
		}
		if r := loadWork(t, d, id); r.Status != "processing" || r.DurationMS != nil {
			t.Fatalf("work = %+v, want untouched", r)
		}
	})

	t.Run("status error does not stop the others", func(t *testing.T) {
		s, d, fake := newTestService(t)
		fake.statuses = map[string]cloudflare.Event{"v2": ready("v2", 30*time.Second, 1080, 1920)}
		designerID := newDesigner(t, d)
		// v1 比較舊，先處理；它的 Status 出錯，v2 仍要處理。
		failing := insertProcessing(t, d, designerID, "v1", 0, now.Add(-30*time.Minute))
		good := insertProcessing(t, d, designerID, "v2", 0, now.Add(-20*time.Minute))
		s.video = statusErrVideo{fakeVideo: fake, failID: "v1"}
		out := logtest.Capture(t)

		if err := s.Reconcile(context.Background(), now); err != nil {
			t.Fatalf("Reconcile() error = %v, want nil", err)
		}
		if r := loadWork(t, d, failing); r.DurationMS != nil || r.Status != "processing" {
			t.Fatalf("failing work = %+v, want untouched", r)
		}
		if n := moderateJobs(t, d, good); n != 1 {
			t.Fatalf("work_moderate jobs for the other work = %d, want 1", n)
		}
		if !strings.Contains(out.String(), "level=WARN") {
			t.Errorf("log = %q, want the error logged", out.String())
		}
	})

	t.Run("expires old works", func(t *testing.T) {
		s, d, fake := newTestService(t)
		id := insertProcessing(t, d, newDesigner(t, d), "v1", 0, now.Add(-25*time.Hour))
		if err := s.Reconcile(context.Background(), now); err != nil {
			t.Fatal(err)
		}
		r := loadWork(t, d, id)
		if r.Status != "failed" || r.Failure == nil || *r.Failure != "upload_expired" {
			t.Fatalf("work = %+v, want failed/upload_expired", r)
		}
		if got := deleteVideoJobs(t, d); !slices.Equal(got, []string{"v1"}) {
			t.Fatalf("work_delete_video jobs = %v, want [v1]", got)
		}
		if len(fake.deleted) != 0 {
			t.Fatalf("Delete calls = %v, want none (the job deletes the video)", fake.deleted)
		}
	})

	t.Run("leaves transcoded works to the moderation job", func(t *testing.T) {
		s, d, fake := newTestService(t)
		fake.statuses = map[string]cloudflare.Event{"v1": ready("v1", 30*time.Second, 1080, 1920)}
		id := insertTranscoded(t, d, "v1")
		if _, err := d.Bun().ExecContext(context.Background(), "UPDATE works SET created_at = ? WHERE id = ?", now.Add(-25*time.Hour), id); err != nil {
			t.Fatal(err)
		}
		if err := s.Reconcile(context.Background(), now); err != nil {
			t.Fatal(err)
		}
		if r := loadWork(t, d, id); r.Status != "processing" {
			t.Fatalf("status = %s, want processing", r.Status)
		}
		if n := moderateJobs(t, d, id); len(fake.deleted) != 0 || n != 0 {
			t.Fatalf("Delete calls = %v, work_moderate jobs = %d, want none", fake.deleted, n)
		}
		if got := deleteVideoJobs(t, d); len(got) != 0 {
			t.Fatalf("work_delete_video jobs = %v, want none", got)
		}
	})

	t.Run("does not log a missing video as a warning", func(t *testing.T) {
		s, d, _ := newTestService(t)
		insertProcessing(t, d, newDesigner(t, d), "v1", 0, now.Add(-20*time.Minute))
		out := logtest.Capture(t)
		if err := s.Reconcile(context.Background(), now); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "level=WARN") {
			t.Errorf("log = %q, want no warning", out.String())
		}
	})

	t.Run("does not expire a work that was transcoded meanwhile", func(t *testing.T) {
		s, d, fake := newTestService(t)
		id := insertTranscoded(t, d, "v1")
		// 對帳讀出作品之後 webhook 才處理完：expire 拿到的是舊的資料。
		s.expire(context.Background(), Work{ID: id, VideoID: "v1"})
		if r := loadWork(t, d, id); r.Status != "processing" {
			t.Fatalf("status = %s, want processing", r.Status)
		}
		if len(fake.deleted) != 0 {
			t.Fatalf("Delete calls = %v, want none", fake.deleted)
		}
		if got := deleteVideoJobs(t, d); len(got) != 0 {
			t.Fatalf("work_delete_video jobs = %v, want none", got)
		}
	})

	t.Run("stops when the context is cancelled", func(t *testing.T) {
		s, d, fake := newTestService(t)
		designerID := newDesigner(t, d)
		insertProcessing(t, d, designerID, "v1", 0, now.Add(-30*time.Minute))
		insertProcessing(t, d, designerID, "v2", 0, now.Add(-20*time.Minute))
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		cv := &cancelVideo{fakeVideo: fake, cancel: cancel}
		s.video = cv

		err := s.Reconcile(ctx, now)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Reconcile() error = %v, want context.Canceled", err)
		}
		if len(cv.asked) != 1 || cv.asked[0] != "v1" {
			t.Fatalf("Status calls = %v, want only [v1]", cv.asked)
		}
	})

	t.Run("expires even when Delete fails", func(t *testing.T) {
		s, d, fake := newTestService(t)
		fake.deleteErr = errors.New("host down")
		id := insertProcessing(t, d, newDesigner(t, d), "v1", 0, now.Add(-25*time.Hour))
		if err := s.Reconcile(context.Background(), now); err != nil {
			t.Fatalf("Reconcile() error = %v, want nil", err)
		}
		if r := loadWork(t, d, id); r.Status != "failed" {
			t.Fatalf("status = %s, want failed", r.Status)
		}
	})

	t.Run("handles only the oldest 100", func(t *testing.T) {
		s, d, fake := newTestService(t)
		fake.statuses = map[string]cloudflare.Event{}
		designerID := newDesigner(t, d)
		ids := make([]uuid.UUID, 101)
		for i := range ids {
			videoID := fmt.Sprintf("v%d", i)
			fake.statuses[videoID] = ready(videoID, 30*time.Second, 1080, 1920)
			// i 越大越新。
			ids[i] = insertProcessing(t, d, designerID, videoID, 0, now.Add(-20*time.Minute+time.Duration(i)*time.Second))
		}
		if err := s.Reconcile(context.Background(), now); err != nil {
			t.Fatal(err)
		}
		if n := countRows(t, d, "SELECT count(*) FROM works WHERE duration_ms IS NOT NULL"); n != 100 {
			t.Fatalf("handled works = %d, want 100", n)
		}
		if r := loadWork(t, d, ids[100]); r.DurationMS != nil {
			t.Fatal("the newest work was handled, want it skipped")
		}
	})
}

// statusErrVideo 讓指定影片的 Status 回傳一般錯誤。
type statusErrVideo struct {
	*fakeVideo
	failID string
}

func (v statusErrVideo) Status(ctx context.Context, videoID string) (cloudflare.Event, error) {
	if videoID == v.failID {
		return cloudflare.Event{}, errors.New("boom")
	}
	return v.fakeVideo.Status(ctx, videoID)
}

// cancelVideo 在第一次 Status 時取消 context，並記錄被查詢的影片。
type cancelVideo struct {
	*fakeVideo
	cancel func()
	asked  []string
}

func (v *cancelVideo) Status(ctx context.Context, videoID string) (cloudflare.Event, error) {
	v.asked = append(v.asked, videoID)
	v.cancel()
	return v.fakeVideo.Status(ctx, videoID)
}

func insertDraft(t *testing.T, d *db.DB, videoID string, createdAt time.Time) uuid.UUID {
	t.Helper()
	id := insertProcessing(t, d, newDesigner(t, d), videoID, 0, createdAt)
	setWork(t, d, id, "status = 'draft'")
	return id
}

func TestHandleVideoEventReadyKeepsADraftWithoutModeration(t *testing.T) {
	s, d, _ := newTestService(t)
	id := insertDraft(t, d, "v1", time.Now())

	if err := s.HandleVideoEvent(context.Background(), ready("v1", 30*time.Second, 1080, 1920)); err != nil {
		t.Fatalf("HandleVideoEvent() error = %v", err)
	}
	r := loadWork(t, d, id)
	if r.Status != "draft" || r.DurationMS == nil || *r.DurationMS != 30000 || *r.Width != 1080 || *r.Height != 1920 {
		t.Fatalf("work = %+v, want draft with metadata", r)
	}
	if n := moderateJobs(t, d, id); n != 0 {
		t.Fatalf("work_moderate jobs = %d, want 0", n)
	}
}

func TestHandleVideoEventFailsADraft(t *testing.T) {
	tests := []struct {
		name   string
		ev     cloudflare.Event
		reason string
	}{
		{"transcode failed", cloudflare.Event{VideoID: "v1", Failed: true}, "transcode_failed"},
		{"landscape", ready("v1", 30*time.Second, 1920, 1080), "not_vertical"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, d, _ := newTestService(t)
			id := insertDraft(t, d, "v1", time.Now())

			if err := s.HandleVideoEvent(context.Background(), tt.ev); err != nil {
				t.Fatalf("HandleVideoEvent() error = %v", err)
			}
			r := loadWork(t, d, id)
			if r.Status != "failed" || r.Failure == nil || *r.Failure != tt.reason {
				t.Fatalf("work = %+v, want failed/%s", r, tt.reason)
			}
		})
	}
}

func TestReconcileExpiresADraft(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	s, d, _ := newTestService(t)
	id := insertDraft(t, d, "v1", now.Add(-25*time.Hour))

	if err := s.Reconcile(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	r := loadWork(t, d, id)
	if r.Status != "failed" || r.Failure == nil || *r.Failure != "upload_expired" {
		t.Fatalf("work = %+v, want failed/upload_expired", r)
	}
	if got := deleteVideoJobs(t, d); !slices.Equal(got, []string{"v1"}) {
		t.Fatalf("work_delete_video jobs = %v, want [v1]", got)
	}
}

func TestReconcileQueriesADraft(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	s, d, fake := newTestService(t)
	fake.statuses = map[string]cloudflare.Event{"v1": ready("v1", 30*time.Second, 1080, 1920)}
	id := insertDraft(t, d, "v1", now.Add(-11*time.Minute))

	if err := s.Reconcile(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	r := loadWork(t, d, id)
	if r.Status != "draft" || r.DurationMS == nil {
		t.Fatalf("work = %+v, want draft with metadata", r)
	}
	if n := moderateJobs(t, d, id); n != 0 {
		t.Fatalf("work_moderate jobs = %d, want 0", n)
	}
}

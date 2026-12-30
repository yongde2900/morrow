package work

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/platform/db"
)

// insertWithStatus 直接新增一支指定狀態的作品。
func insertWithStatus(t *testing.T, d *db.DB, designerID uuid.UUID, status string) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	_, err := d.Bun().ExecContext(context.Background(),
		"INSERT INTO works (id, designer_id, video_id, status, cover_time_ms) VALUES (?, ?, ?, ?, 0)",
		id, designerID, "v-"+id.String(), status)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func hiddenReason(t *testing.T, d *db.DB, id uuid.UUID) *string {
	t.Helper()
	var reason *string
	if err := d.Bun().QueryRowContext(context.Background(), "SELECT hidden_reason FROM works WHERE id = ?", id).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	return reason
}

// hide 和 unhide 在自己開的交易裡呼叫 Hide、Unhide。
func hide(s *Service, d *db.DB, id uuid.UUID, reason string) error {
	return d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error { return s.Hide(ctx, tx, id, reason) })
}

func unhide(s *Service, d *db.DB, id uuid.UUID) error {
	return d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error { return s.Unhide(ctx, tx, id) })
}

func TestHideAndUnhide(t *testing.T) {
	s, d, _ := newTestService(t)
	id := insertWithStatus(t, d, newDesigner(t, d), "published")

	if err := hide(s, d, id, "  內容不當  "); err != nil {
		t.Fatalf("Hide() error = %v", err)
	}
	if got := loadWork(t, d, id).Status; got != "hidden" {
		t.Fatalf("status = %q, want hidden", got)
	}
	if n := syncJobs(t, d, id); n != 1 {
		t.Fatalf("Hide queued %d sync jobs, want 1", n)
	}
	if r := hiddenReason(t, d, id); r == nil || *r != "內容不當" {
		t.Fatalf("hidden_reason = %v, want 內容不當", r)
	}

	if err := unhide(s, d, id); err != nil {
		t.Fatalf("Unhide() error = %v", err)
	}
	if got := loadWork(t, d, id).Status; got != "published" {
		t.Fatalf("status = %q, want published", got)
	}
	if r := hiddenReason(t, d, id); r != nil {
		t.Fatalf("hidden_reason = %q, want NULL", *r)
	}
	if n := syncJobs(t, d, id); n != 2 {
		t.Fatalf("Hide+Unhide queued %d sync jobs, want 2", n)
	}
}

func TestHideRolledBackQueuesNothing(t *testing.T) {
	s, d, _ := newTestService(t)
	id := insertWithStatus(t, d, newDesigner(t, d), "published")
	boom := errors.New("boom")

	err := d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		if err := s.Hide(ctx, tx, id, "原因"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("RunInTx() error = %v, want boom", err)
	}
	if n := syncJobs(t, d, id); n != 0 {
		t.Fatalf("rolled-back Hide left %d sync jobs, want 0", n)
	}
	if got := loadWork(t, d, id).Status; got != "published" {
		t.Fatalf("status = %q, want published", got)
	}
}

func TestHideValidatesReason(t *testing.T) {
	s, d, _ := newTestService(t)
	id := insertWithStatus(t, d, newDesigner(t, d), "published")

	for name, reason := range map[string]string{
		"empty":      "",
		"blank":      " \t ",
		"too long":   strings.Repeat("字", 201),
		"long trims": " " + strings.Repeat("a", 201),
	} {
		t.Run(name, func(t *testing.T) {
			if err := hide(s, d, id, reason); !errors.Is(err, ErrInvalidHiddenReason) {
				t.Fatalf("Hide() error = %v, want ErrInvalidHiddenReason", err)
			}
		})
	}
	if got := loadWork(t, d, id).Status; got != "published" {
		t.Fatalf("status = %q, want published", got)
	}

	for _, reason := range []string{"字", strings.Repeat("字", 200)} {
		other := insertWithStatus(t, d, newDesigner(t, d), "published")
		if err := hide(s, d, other, reason); err != nil {
			t.Fatalf("Hide(%d runes) error = %v", len([]rune(reason)), err)
		}
	}
}

func TestHideAndUnhideStatusErrors(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	designerID := newDesigner(t, d)

	for _, status := range []string{"processing", "failed", "hidden"} {
		id := insertWithStatus(t, d, designerID, status)
		if err := hide(s, d, id, "原因"); !errors.Is(err, ErrWorkStatusConflict) {
			t.Errorf("Hide(%s) error = %v, want ErrWorkStatusConflict", status, err)
		}
		if n := syncJobs(t, d, id); n != 0 {
			t.Errorf("failed transition queued %d sync jobs, want 0", n)
		}
	}
	for _, status := range []string{"processing", "failed", "published"} {
		id := insertWithStatus(t, d, designerID, status)
		if err := unhide(s, d, id); !errors.Is(err, ErrWorkStatusConflict) {
			t.Errorf("Unhide(%s) error = %v, want ErrWorkStatusConflict", status, err)
		}
		if n := syncJobs(t, d, id); n != 0 {
			t.Errorf("failed transition queued %d sync jobs, want 0", n)
		}
	}

	missing := uuid.Must(uuid.NewV7())
	if err := hide(s, d, missing, "原因"); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("Hide(missing) error = %v, want ErrWorkNotFound", err)
	}
	if err := unhide(s, d, missing); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("Unhide(missing) error = %v, want ErrWorkNotFound", err)
	}
	if err := s.SyncVisibility(ctx, missing); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("SyncVisibility(missing) error = %v, want ErrWorkNotFound", err)
	}
}

func TestSyncVisibility(t *testing.T) {
	for status, wantPublic := range map[string]bool{
		"published":  true,
		"hidden":     false,
		"processing": false,
		"failed":     false,
	} {
		t.Run(status, func(t *testing.T) {
			s, d, fake := newTestService(t)
			id := insertWithStatus(t, d, newDesigner(t, d), status)
			var videoID string
			if err := d.Bun().QueryRowContext(context.Background(), "SELECT video_id FROM works WHERE id = ?", id).Scan(&videoID); err != nil {
				t.Fatal(err)
			}

			if err := s.SyncVisibility(context.Background(), id); err != nil {
				t.Fatalf("SyncVisibility() error = %v", err)
			}
			if len(fake.setPublic) != 1 || fake.setPublic[0] != (setPublicCall{videoID, wantPublic}) {
				t.Fatalf("SetPublic calls = %+v, want one {%s %v}", fake.setPublic, videoID, wantPublic)
			}
		})
	}

	t.Run("owner hidden is not public", func(t *testing.T) {
		s, d, fake := newTestService(t)
		id := insertWithStatus(t, d, newDesigner(t, d), "published")
		var videoID string
		if err := d.Bun().QueryRowContext(context.Background(), "SELECT video_id FROM works WHERE id = ?", id).Scan(&videoID); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Bun().ExecContext(context.Background(), "UPDATE works SET owner_hidden_at = now() WHERE id = ?", id); err != nil {
			t.Fatal(err)
		}
		if err := s.SyncVisibility(context.Background(), id); err != nil {
			t.Fatalf("SyncVisibility() error = %v", err)
		}
		if _, err := d.Bun().ExecContext(context.Background(), "UPDATE works SET owner_hidden_at = NULL WHERE id = ?", id); err != nil {
			t.Fatal(err)
		}
		if err := s.SyncVisibility(context.Background(), id); err != nil {
			t.Fatalf("SyncVisibility() error = %v", err)
		}
		want := []setPublicCall{{videoID, false}, {videoID, true}}
		if !slices.Equal(fake.setPublic, want) {
			t.Fatalf("SetPublic calls = %+v, want %+v", fake.setPublic, want)
		}
	})

	t.Run("video error is returned", func(t *testing.T) {
		s, d, fake := newTestService(t)
		fake.setPublicErr = errors.New("cloudflare down")
		id := insertWithStatus(t, d, newDesigner(t, d), "hidden")
		if err := s.SyncVisibility(context.Background(), id); !errors.Is(err, fake.setPublicErr) {
			t.Fatalf("SyncVisibility() error = %v, want %v", err, fake.setPublicErr)
		}
	})
}

// 兩個對齊同時跑時，後到的要等前一個的 SetPublic 完成才讀狀態，最後一次 SetPublic 才會是最新的狀態。
func TestSyncVisibilitySerializesPerWork(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	id := insertWithStatus(t, d, newDesigner(t, d), "published")
	var videoID string
	if err := d.Bun().QueryRowContext(ctx, "SELECT video_id FROM works WHERE id = ?", id).Scan(&videoID); err != nil {
		t.Fatal(err)
	}

	entered, release := make(chan struct{}), make(chan struct{})
	first := true
	fake.onSetPublic = func() {
		// 只卡住第一次呼叫。first 在 close(entered) 之前寫入，之後的呼叫都發生在那之後，不需要另外同步。
		if first {
			first = false
			close(entered)
			<-release
		}
	}

	aDone := make(chan error, 1)
	go func() { aDone <- s.SyncVisibility(ctx, id) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first SyncVisibility did not call SetPublic")
	}

	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET owner_hidden_at = now() WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	bDone := make(chan error, 1)
	go func() { bDone <- s.SyncVisibility(ctx, id) }()

	time.Sleep(200 * time.Millisecond)
	if calls := fake.setPublicCalls(); len(calls) != 1 {
		t.Fatalf("SetPublic calls while the first is in flight = %+v, want only the first", calls)
	}

	close(release)
	for _, done := range []chan error{aDone, bDone} {
		if err := <-done; err != nil {
			t.Fatalf("SyncVisibility() error = %v", err)
		}
	}
	want := []setPublicCall{{videoID, true}, {videoID, false}}
	if calls := fake.setPublicCalls(); len(calls) != 2 || calls[0] != want[0] || calls[1] != want[1] {
		t.Fatalf("SetPublic calls = %+v, want %+v", calls, want)
	}
}

func TestSyncVisibilityUsesLockConnection(t *testing.T) {
	s, d, _ := newTestService(t)
	id := insertWithStatus(t, d, newDesigner(t, d), "published")
	// 只有一條連線時，fn 另外從池裡借連線會等不到；只用持鎖的連線才做得完。
	d.Bun().SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.SyncVisibility(ctx, id); err != nil {
		t.Fatalf("SyncVisibility() with one connection error = %v", err)
	}
}

func TestHideClearsPinKeepsUnlisted(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	id := insertWorkRow(t, d, me, "published", time.Now().UTC())
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET pinned_at = now(), unlisted_at = now() WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.Hide(ctx, tx, id, "違規內容") }); err != nil {
		t.Fatal(err)
	}
	var pinned, unlisted bool
	if err := d.Bun().QueryRowContext(ctx, "SELECT pinned_at IS NOT NULL, unlisted_at IS NOT NULL FROM works WHERE id = ?", id).Scan(&pinned, &unlisted); err != nil {
		t.Fatal(err)
	}
	if pinned || !unlisted {
		t.Errorf("after Hide: pinned = %v, unlisted = %v; want false, true", pinned, unlisted)
	}
}

func TestUnhideKeepsWorkUnlisted(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	id := insertWorkRow(t, d, me, "published", time.Now().UTC())
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET unlisted_at = now() WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.Hide(ctx, tx, id, "違規內容") }); err != nil {
		t.Fatal(err)
	}
	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.Unhide(ctx, tx, id) }); err != nil {
		t.Fatal(err)
	}
	var status string
	var unlisted bool
	if err := d.Bun().QueryRowContext(ctx, "SELECT status, unlisted_at IS NOT NULL FROM works WHERE id = ?", id).Scan(&status, &unlisted); err != nil {
		t.Fatal(err)
	}
	if status != "published" || !unlisted {
		t.Errorf("after Hide+Unhide: status = %s, unlisted = %v; want published, true", status, unlisted)
	}
	if err := s.SyncVisibility(ctx, id); err != nil {
		t.Fatal(err)
	}
	if last := fake.setPublic[len(fake.setPublic)-1]; last.Public {
		t.Errorf("SyncVisibility set public = true for an unlisted work")
	}
}

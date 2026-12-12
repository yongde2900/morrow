package worker_test

import (
	"bytes"
	"context"
	"log"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/flow/account"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	"github.com/yongde2900/morrow/server/internal/platform/redis/redistest"
	platformriver "github.com/yongde2900/morrow/server/internal/platform/river"
	"github.com/yongde2900/morrow/server/internal/worker"
)

// newDueUser 建立一個資料庫、account.Service 和一個刪除期限已過的使用者。
func newDueUser(t *testing.T) (*db.DB, *account.Service, uuid.UUID) {
	t.Helper()
	d := dbtest.New(t)
	authSvc := auth.NewService(d, redistest.New(t))
	reg, err := authSvc.Register(context.Background(), "amy@example.com", "correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(-time.Hour)
	if _, err := d.Bun().ExecContext(context.Background(),
		"UPDATE users SET deletion_requested_at = ?, deletion_scheduled_at = ? WHERE id = ?",
		due.Add(-auth.DeletionGracePeriod), due, reg.User.ID); err != nil {
		t.Fatal(err)
	}
	return d, account.NewService(authSvc, designer.NewService(d), 0), reg.User.ID
}

func userExists(t *testing.T, d *db.DB, id uuid.UUID) bool {
	t.Helper()
	var exists bool
	if err := d.Bun().QueryRowContext(context.Background(), "SELECT EXISTS (SELECT 1 FROM users WHERE id = ?)", id).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

func TestAccountPurgeDeletesDueUser(t *testing.T) {
	d, accountSvc, id := newDueUser(t)

	if err := worker.NewAccountPurge(accountSvc).Work(context.Background(), &river.Job[account.PurgeArgs]{}); err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if userExists(t, d, id) {
		t.Fatal("due user still exists")
	}
}

// captureLog 把 slog 的輸出收進 buffer，測試結束時還原。
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	// slog.SetDefault 也會接管 log package，只換回 slog 的預設值不會復原它。
	logger, writer, flags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(logger)
		log.SetOutput(writer)
		log.SetFlags(flags)
	})
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	return &buf
}

func assertContains(t *testing.T, output string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(output, want) {
			t.Errorf("log = %q, want %q", output, want)
		}
	}
}

func TestAccountPurgeLogsTheRun(t *testing.T) {
	_, accountSvc, _ := newDueUser(t)
	out := captureLog(t)

	if err := worker.NewAccountPurge(accountSvc).Work(context.Background(), &river.Job[account.PurgeArgs]{}); err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	assertContains(t, out.String(), `level=INFO msg="account purge finished" purged=1 failed=0 duration=`)
	assertNoEmail(t, out.String())
}

func assertNoEmail(t *testing.T, output string) {
	t.Helper()
	if strings.Contains(output, "@example.com") {
		t.Errorf("log = %q, want no email", output)
	}
}

// 有帳號刪除失敗時用 Warn，失敗數和刪除數分開計。
func TestAccountPurgeLogsFailures(t *testing.T) {
	d, accountSvc, _ := newDueUser(t)
	// purge_blocker 讓第二個到期使用者的設計師資料因外鍵刪不掉。
	const blocked = "ffffffff-ffff-ffff-ffff-ffffffffffff"
	for _, query := range []string{
		`INSERT INTO users (id, email, password_hash, deletion_requested_at, deletion_scheduled_at)
			VALUES ('` + blocked + `', 'bob@example.com', 'x', now() - interval '15 days', now() - interval '1 day')`,
		`INSERT INTO designer_applications (id, user_id, status, display_name, shop_name, instagram, skills, reviewed_at)
			VALUES ('` + blocked + `', '` + blocked + `', 'approved', 'Bob', 'Bob Hair', 'bob', '{hair}', now())`,
		`INSERT INTO designers (user_id, application_id, display_name, skills)
			VALUES ('` + blocked + `', '` + blocked + `', 'Bob', '{hair}')`,
		`CREATE TABLE purge_blocker (user_id uuid REFERENCES designers (user_id))`,
		`INSERT INTO purge_blocker (user_id) VALUES ('` + blocked + `')`,
	} {
		if _, err := d.Bun().ExecContext(context.Background(), query); err != nil {
			t.Fatal(err)
		}
	}
	out := captureLog(t)

	if err := worker.NewAccountPurge(accountSvc).Work(context.Background(), &river.Job[account.PurgeArgs]{}); err == nil {
		t.Fatal("Work() error = nil, want an error")
	}
	assertContains(t, out.String(), `level=WARN msg="account purge finished" purged=1 failed=1 duration=`)
	assertNoEmail(t, out.String())
}

func TestAccountPurgeTimeout(t *testing.T) {
	got := worker.NewAccountPurge(nil).Timeout(&river.Job[account.PurgeArgs]{})
	if got != 30*time.Minute {
		t.Fatalf("Timeout() = %v, want 30m", got)
	}
}

func TestPeriodicJobsHasOneJob(t *testing.T) {
	if got := len(worker.PeriodicJobs()); got != 1 {
		t.Fatalf("len(PeriodicJobs()) = %d, want 1", got)
	}
}

// worker 啟動時就要執行一次到期刪除，不用等第一個 24 小時。
func TestAccountPurgeRunsWhenClientStarts(t *testing.T) {
	d, accountSvc, id := newDueUser(t)
	workers := river.NewWorkers()
	river.AddWorker(workers, worker.NewAccountPurge(accountSvc))
	client, err := platformriver.NewClient(d, workers, worker.PeriodicJobs())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Stop(context.Background()); err != nil {
			t.Errorf("Stop() error = %v", err)
		}
	}()

	for userExists(t, d, id) {
		select {
		case <-ctx.Done():
			t.Fatal("due user was not purged after Start()")
		case <-time.After(100 * time.Millisecond):
		}
	}
}

package db_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
)

// holdLock 在背景拿 key 的鎖並卡住，回傳放開鎖的函式（可以重複呼叫）和 WithLock 回傳的錯誤。
// 測試提早失敗時由 t.Cleanup 放開（在 dbtest 關閉連線池之前執行），才不會卡住。
func holdLock(t *testing.T, d *db.DB, key string) (release func(), done <-chan error) {
	t.Helper()
	entered, unblock, errc := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	release = sync.OnceFunc(func() { close(unblock) })
	t.Cleanup(release)
	go func() {
		errc <- d.WithLock(context.Background(), key, func(context.Context, bun.IDB) error {
			close(entered)
			<-unblock
			return nil
		})
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("holder did not get the lock")
	}
	return release, errc
}

// lockWithin 在 timeout 內拿 key 的鎖，回傳 WithLock 的錯誤。
func lockWithin(d *db.DB, key string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return d.WithLock(ctx, key, func(context.Context, bun.IDB) error { return nil })
}

// assertNoAdvisoryLocks 確認這個資料庫裡沒有任何 session 持有 advisory lock。
// 不用「再拿一次鎖」檢查：池會把同一條連線借出去，而 session advisory lock 在同一個 session 裡可以重入。
func assertNoAdvisoryLocks(t *testing.T, d *db.DB) {
	t.Helper()
	var n int
	err := d.Bun().QueryRowContext(context.Background(),
		`SELECT count(*) FROM pg_locks WHERE locktype = 'advisory'
		 AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("advisory locks held after WithLock returned = %d, want 0", n)
	}
}

func TestWithLockSerializesSameKey(t *testing.T) {
	d := dbtest.New(t)
	release, holderDone := holdLock(t, d, "k")

	started := make(chan struct{})
	waiterDone := make(chan error, 1)
	go func() {
		waiterDone <- d.WithLock(context.Background(), "k", func(context.Context, bun.IDB) error {
			close(started)
			return nil
		})
	}()
	select {
	case <-started:
		t.Fatal("second WithLock ran while the first held the lock")
	case <-time.After(200 * time.Millisecond):
	}

	release()
	if err := <-holderDone; err != nil {
		t.Fatalf("holder WithLock() error = %v", err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("second WithLock did not run after the first released")
	}
	if err := <-waiterDone; err != nil {
		t.Fatalf("waiter WithLock() error = %v", err)
	}
	assertNoAdvisoryLocks(t, d)
}

func TestWithLockDifferentKeysDoNotBlock(t *testing.T) {
	d := dbtest.New(t)
	release, done := holdLock(t, d, "a")
	defer func() { release(); <-done }()

	if err := lockWithin(d, "b", 2*time.Second); err != nil {
		t.Fatalf("WithLock(b) error = %v", err)
	}
}

func TestWithLockPassesLockConnection(t *testing.T) {
	d := dbtest.New(t)
	err := d.WithLock(context.Background(), "k", func(ctx context.Context, conn bun.IDB) error {
		var n int
		if err := conn.QueryRowContext(ctx,
			"SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND pid = pg_backend_pid()").Scan(&n); err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("advisory locks held by conn = %d, want 1", n)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WithLock() error = %v", err)
	}
}

func TestWithLockReleasesAfterError(t *testing.T) {
	d := dbtest.New(t)
	err := d.WithLock(context.Background(), "k", func(context.Context, bun.IDB) error { return errBoom })
	if !errors.Is(err, errBoom) {
		t.Fatalf("WithLock() error = %v, want errBoom", err)
	}
	assertNoAdvisoryLocks(t, d)
}

func TestWithLockReleasesAfterContextCanceled(t *testing.T) {
	d := dbtest.New(t)
	ctx, cancel := context.WithCancel(context.Background())
	err := d.WithLock(ctx, "k", func(ctx context.Context, _ bun.IDB) error {
		cancel()
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("WithLock() error = %v, want context.Canceled", err)
	}
	assertNoAdvisoryLocks(t, d)
}

func TestWithLockContextDoneWhileWaiting(t *testing.T) {
	d := dbtest.New(t)
	release, done := holdLock(t, d, "k")
	defer func() { release(); <-done }()

	ran := false
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err := d.WithLock(ctx, "k", func(context.Context, bun.IDB) error {
		ran = true
		return nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("WithLock() error = %v, want context.DeadlineExceeded", err)
	}
	if ran {
		t.Fatal("fn ran without the lock")
	}
}

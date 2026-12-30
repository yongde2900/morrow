package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
)

// holdLock 在背景拿 key 的鎖並卡住，回傳放開鎖的函式和 WithLock 回傳的錯誤。
func holdLock(t *testing.T, d *db.DB, key string) (release func(), done <-chan error) {
	t.Helper()
	entered, unblock, errc := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		errc <- d.WithLock(context.Background(), key, func(context.Context) error {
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
	return func() { close(unblock) }, errc
}

// lockWithin 在 timeout 內拿 key 的鎖，回傳 WithLock 的錯誤。
func lockWithin(d *db.DB, key string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return d.WithLock(ctx, key, func(context.Context) error { return nil })
}

func TestWithLockSerializesSameKey(t *testing.T) {
	d := dbtest.New(t)
	release, holderDone := holdLock(t, d, "k")

	started := make(chan struct{})
	waiterDone := make(chan error, 1)
	go func() {
		waiterDone <- d.WithLock(context.Background(), "k", func(context.Context) error {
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
}

func TestWithLockDifferentKeysDoNotBlock(t *testing.T) {
	d := dbtest.New(t)
	release, done := holdLock(t, d, "a")
	defer func() { release(); <-done }()

	if err := lockWithin(d, "b", 2*time.Second); err != nil {
		t.Fatalf("WithLock(b) error = %v", err)
	}
}

func TestWithLockReleasesAfterError(t *testing.T) {
	d := dbtest.New(t)
	err := d.WithLock(context.Background(), "k", func(context.Context) error { return errBoom })
	if !errors.Is(err, errBoom) {
		t.Fatalf("WithLock() error = %v, want errBoom", err)
	}
	if err := lockWithin(d, "k", 2*time.Second); err != nil {
		t.Fatalf("WithLock() after error = %v", err)
	}
}

func TestWithLockReleasesAfterContextCanceled(t *testing.T) {
	d := dbtest.New(t)
	ctx, cancel := context.WithCancel(context.Background())
	err := d.WithLock(ctx, "k", func(ctx context.Context) error {
		cancel()
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("WithLock() error = %v, want context.Canceled", err)
	}
	if err := lockWithin(d, "k", 2*time.Second); err != nil {
		t.Fatalf("WithLock() after cancel = %v", err)
	}
}

func TestWithLockContextDoneWhileWaiting(t *testing.T) {
	d := dbtest.New(t)
	release, done := holdLock(t, d, "k")
	defer func() { release(); <-done }()

	ran := false
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err := d.WithLock(ctx, "k", func(context.Context) error {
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

package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
)

var errBoom = errors.New("boom")

func setupItems(t *testing.T) (*db.DB, context.Context) {
	t.Helper()
	d := dbtest.New(t)
	ctx := context.Background()
	if _, err := d.Bun().ExecContext(ctx, "CREATE TABLE items (name text NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	return d, ctx
}

func insertItem(t *testing.T, ctx context.Context, tx bun.Tx) {
	t.Helper()
	if _, err := tx.ExecContext(ctx, "INSERT INTO items (name) VALUES ('x')"); err != nil {
		t.Fatal(err)
	}
}

// countItems 在交易外查詢，只看得到已 commit 的資料。
func countItems(t *testing.T, d *db.DB) int {
	t.Helper()
	var n int
	if err := d.Bun().QueryRowContext(context.Background(), "SELECT count(*) FROM items").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRunInTxCommits(t *testing.T) {
	d, ctx := setupItems(t)

	err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		insertItem(t, ctx, tx)
		return nil
	})
	if err != nil {
		t.Fatalf("RunInTx() error = %v", err)
	}
	if n := countItems(t, d); n != 1 {
		t.Fatalf("items = %d, want 1", n)
	}
}

func TestRunInTxRollsBackOnError(t *testing.T) {
	d, ctx := setupItems(t)

	err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		insertItem(t, ctx, tx)
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("RunInTx() error = %v, want %v", err, errBoom)
	}
	if n := countItems(t, d); n != 0 {
		t.Fatalf("items = %d, want 0", n)
	}
}

func TestRunInTxRollsBackOnPanic(t *testing.T) {
	d, ctx := setupItems(t)

	func() {
		defer func() {
			if r := recover(); r != "boom" {
				t.Fatalf("recover() = %v, want boom", r)
			}
		}()
		_ = d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
			insertItem(t, ctx, tx)
			panic("boom")
		})
	}()

	if n := countItems(t, d); n != 0 {
		t.Fatalf("items = %d, want 0", n)
	}
}

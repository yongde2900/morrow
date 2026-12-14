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

func insertItem(t *testing.T, ctx context.Context, d *db.DB) {
	t.Helper()
	if _, err := d.Conn(ctx).ExecContext(ctx, "INSERT INTO items (name) VALUES ('x')"); err != nil {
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

	err := d.RunInTx(ctx, func(ctx context.Context) error {
		insertItem(t, ctx, d)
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

	err := d.RunInTx(ctx, func(ctx context.Context) error {
		insertItem(t, ctx, d)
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
		_ = d.RunInTx(ctx, func(ctx context.Context) error {
			insertItem(t, ctx, d)
			panic("boom")
		})
	}()

	if n := countItems(t, d); n != 0 {
		t.Fatalf("items = %d, want 0", n)
	}
}

func TestNestedRunInTxJoinsOuterTransaction(t *testing.T) {
	d, ctx := setupItems(t)

	err := d.RunInTx(ctx, func(outer context.Context) error {
		outerConn := d.Conn(outer)
		if err := d.RunInTx(outer, func(inner context.Context) error {
			if d.Conn(inner) != outerConn {
				t.Error("nested RunInTx opened a new transaction, want the outer one")
			}
			insertItem(t, inner, d)
			return nil
		}); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("RunInTx() error = %v, want %v", err, errBoom)
	}
	if n := countItems(t, d); n != 0 {
		t.Fatalf("items = %d, want 0: inner write must roll back with the outer transaction", n)
	}
}

func TestConnOutsideTransactionIsPool(t *testing.T) {
	d := dbtest.New(t)
	if _, ok := d.Conn(context.Background()).(*bun.DB); !ok {
		t.Fatalf("Conn() outside RunInTx = %T, want *bun.DB", d.Conn(context.Background()))
	}
}

func TestConnInsideTransactionIsTx(t *testing.T) {
	d := dbtest.New(t)
	err := d.RunInTx(context.Background(), func(ctx context.Context) error {
		if _, ok := d.Conn(ctx).(bun.Tx); !ok {
			t.Errorf("Conn() inside RunInTx = %T, want bun.Tx", d.Conn(ctx))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSQLTxInsideTransactionSharesTheConnection(t *testing.T) {
	d, ctx := setupItems(t)

	err := d.RunInTx(ctx, func(ctx context.Context) error {
		sqlTx, ok := db.SQLTx(ctx)
		if !ok {
			t.Fatal("SQLTx() ok = false inside RunInTx, want true")
		}
		if _, err := sqlTx.ExecContext(ctx, "INSERT INTO items (name) VALUES ('x')"); err != nil {
			return err
		}
		var n int
		if err := d.Conn(ctx).NewRaw("SELECT count(*) FROM items").Scan(ctx, &n); err != nil {
			return err
		}
		if n != 1 {
			t.Errorf("items seen through Conn = %d, want 1: SQLTx must be the same transaction", n)
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("RunInTx() error = %v, want %v", err, errBoom)
	}
	if n := countItems(t, d); n != 0 {
		t.Fatalf("items = %d, want 0: the SQLTx write must roll back with the transaction", n)
	}
}

func TestSQLTxOutsideTransaction(t *testing.T) {
	if _, ok := db.SQLTx(context.Background()); ok {
		t.Fatal("SQLTx() ok = true outside RunInTx, want false")
	}
}

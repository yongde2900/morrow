package river_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	upstream "github.com/riverqueue/river"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	"github.com/yongde2900/morrow/server/internal/platform/logtest"
	"github.com/yongde2900/morrow/server/internal/platform/river"
)

type noopArgs struct{}

func (noopArgs) Kind() string { return "noop" }

type noopWorker struct {
	upstream.WorkerDefaults[noopArgs]
}

func (noopWorker) Work(context.Context, *upstream.Job[noopArgs]) error { return nil }

// River 的表要由 bun migration 建好，client 才啟動得了。
func TestClientStartsAndStops(t *testing.T) {
	workers := upstream.NewWorkers()
	upstream.AddWorker(workers, &noopWorker{})
	client, err := river.NewClient(dbtest.New(t), workers, nil)
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if err := client.Stop(ctx); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
}

// River 自己的 log 要走應用程式的 logger，不用它預設的 STDOUT。
func TestClientLogsToDefaultLogger(t *testing.T) {
	buf := logtest.Capture(t)

	workers := upstream.NewWorkers()
	upstream.AddWorker(workers, &noopWorker{})
	client, err := river.NewClient(dbtest.New(t), workers, nil)
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if err := client.Stop(ctx); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	if !strings.Contains(buf.String(), "River client started") {
		t.Errorf("log = %q, want River's messages", buf.String())
	}
}

type testArgs struct{}

func (testArgs) Kind() string { return "test_insert_tx" }

var errRollback = errors.New("rollback")

func countTestJobs(t *testing.T, d *db.DB) int {
	t.Helper()
	var n int
	if err := d.Bun().QueryRowContext(context.Background(), "SELECT count(*) FROM river_job WHERE kind = 'test_insert_tx'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestInsertTxCommitsWithTheTransaction(t *testing.T) {
	d := dbtest.New(t)
	inserter, err := river.NewInserter(d)
	if err != nil {
		t.Fatalf("NewInserter() error = %v", err)
	}

	err = d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		return inserter.InsertTx(ctx, tx, testArgs{}, nil)
	})
	if err != nil {
		t.Fatalf("RunInTx() error = %v", err)
	}
	if n := countTestJobs(t, d); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
}

func TestInsertTxRollsBackWithTheTransaction(t *testing.T) {
	d := dbtest.New(t)
	inserter, err := river.NewInserter(d)
	if err != nil {
		t.Fatalf("NewInserter() error = %v", err)
	}

	err = d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		if err := inserter.InsertTx(ctx, tx, testArgs{}, nil); err != nil {
			return err
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatalf("RunInTx() error = %v, want %v", err, errRollback)
	}
	if n := countTestJobs(t, d); n != 0 {
		t.Fatalf("jobs = %d, want 0", n)
	}
}

func TestInsertManyTxCommitsWithTheTransaction(t *testing.T) {
	d := dbtest.New(t)
	inserter, err := river.NewInserter(d)
	if err != nil {
		t.Fatalf("NewInserter() error = %v", err)
	}

	err = d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		return inserter.InsertManyTx(ctx, tx, []upstream.InsertManyParams{{Args: testArgs{}}, {Args: testArgs{}}})
	})
	if err != nil {
		t.Fatalf("RunInTx() error = %v", err)
	}
	if n := countTestJobs(t, d); n != 2 {
		t.Fatalf("jobs = %d, want 2", n)
	}
}

// River 收到空的 params 會回錯誤；InsertManyTx 要當作沒事。
func TestInsertManyTxWithNoParams(t *testing.T) {
	d := dbtest.New(t)
	inserter, err := river.NewInserter(d)
	if err != nil {
		t.Fatalf("NewInserter() error = %v", err)
	}

	err = d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		return inserter.InsertManyTx(ctx, tx, nil)
	})
	if err != nil {
		t.Fatalf("RunInTx() error = %v", err)
	}
	if n := countTestJobs(t, d); n != 0 {
		t.Fatalf("jobs = %d, want 0", n)
	}
}

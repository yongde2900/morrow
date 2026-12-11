package river_test

import (
	"context"
	"testing"
	"time"

	upstream "github.com/riverqueue/river"

	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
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

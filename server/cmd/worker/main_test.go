package main

import (
	"context"
	"errors"
	"testing"
	"time"

	upstream "github.com/riverqueue/river"

	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	"github.com/yongde2900/morrow/server/internal/platform/river"
)

type blockArgs struct{}

func (blockArgs) Kind() string { return "block" }

// blockWorker 一直執行到 context 被取消。
type blockWorker struct {
	upstream.WorkerDefaults[blockArgs]
	started, cancelled chan struct{}
}

func (w *blockWorker) Work(ctx context.Context, _ *upstream.Job[blockArgs]) error {
	close(w.started)
	<-ctx.Done()
	close(w.cancelled)
	return ctx.Err()
}

func TestStopClientCancelsRunningJobsAfterTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	job := &blockWorker{started: make(chan struct{}), cancelled: make(chan struct{})}
	workers := upstream.NewWorkers()
	upstream.AddWorker(workers, job)
	client, err := river.NewClient(dbtest.New(t), workers, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Insert(ctx, blockArgs{}, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-job.started:
	case <-ctx.Done():
		t.Fatal("job did not start")
	}

	// 回傳錯誤表示 Stop 沒有在時限內完成。
	if err := stopClient(ctx, client, 100*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("stopClient() error = %v, want context.DeadlineExceeded", err)
	}
	select {
	case <-job.cancelled:
	default:
		t.Error("running job was not cancelled")
	}
	select {
	case <-client.Stopped():
	default:
		t.Error("client is not stopped")
	}
}

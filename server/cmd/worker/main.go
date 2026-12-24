// worker 是 Morrow 執行 River 背景工作的程式。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	upstream "github.com/riverqueue/river"

	"github.com/yongde2900/morrow/server/cmd/internal/videohost"
	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/domain/work"
	"github.com/yongde2900/morrow/server/internal/flow/account"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/logctx"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
	"github.com/yongde2900/morrow/server/internal/platform/river"
	"github.com/yongde2900/morrow/server/internal/worker"
)

const (
	// stopTimeout 是收到停止訊號後，等執行中的工作完成的時間。
	stopTimeout = 30 * time.Second
	// cancelTimeout 是取消執行中的工作後，等它們結束的時間。
	cancelTimeout = 10 * time.Second
	// purgePause 是到期刪除時兩個帳號之間的停頓，避免背景刪除占滿資料庫。
	purgePause = 100 * time.Millisecond
)

func main() {
	slog.SetDefault(logctx.New(os.Stderr))
	if err := run(context.Background()); err != nil {
		slog.Error("worker stopped", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	dbURL, redisURL := os.Getenv("DATABASE_URL"), os.Getenv("REDIS_URL")
	if dbURL == "" || redisURL == "" {
		return errors.New("DATABASE_URL 和 REDIS_URL 都要設定（用 make worker 啟動會自動帶入）")
	}

	database, err := db.Open(ctx, dbURL)
	if err != nil {
		return err
	}
	defer database.Close()

	rdb, err := redis.Open(ctx, redisURL)
	if err != nil {
		return err
	}
	defer rdb.Close()

	video, err := videohost.New()
	if err != nil {
		return err
	}
	client, err := newClient(database, rdb, video)
	if err != nil {
		return err
	}

	signalCtx, stopSignals := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	// Start 用不會被訊號取消的 ctx，收到訊號後由 Stop 等執行中的工作完成。
	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("start river: %w", err)
	}
	slog.Info("worker started")

	<-signalCtx.Done()
	stopSignals() // 再按一次 Ctrl-C 直接結束程式。
	return stopClient(ctx, client, stopTimeout)
}

// newClient 組裝各領域的 Service 和 River 工作。
func newClient(database *db.DB, rdb *redis.Client, video work.VideoHost) (*upstream.Client[pgx.Tx], error) {
	inserter, err := river.NewInserter(database)
	if err != nil {
		return nil, err
	}
	authSvc := auth.NewService(database, rdb)
	designerSvc := designer.NewService(database, authSvc)
	workSvc := work.NewService(database, designerSvc, video, inserter)
	workers := upstream.NewWorkers()
	upstream.AddWorker(workers, worker.NewAccountPurge(account.NewService(authSvc, designerSvc, workSvc, purgePause)))
	upstream.AddWorker(workers, worker.NewWorkModerate(workSvc))
	upstream.AddWorker(workers, worker.NewWorkReconcile(workSvc))
	upstream.AddWorker(workers, worker.NewWorkDeleteVideo(workSvc))
	upstream.AddWorker(workers, worker.NewWorkSyncVisibility(workSvc))
	return river.NewClient(database, workers, worker.PeriodicJobs())
}

// stopClient 等執行中的工作完成；超過 timeout 就取消它們，並回傳逾時的錯誤。
// 回傳後呼叫端才能關閉資料庫和 Redis。
func stopClient(ctx context.Context, client *upstream.Client[pgx.Tx], timeout time.Duration) error {
	stopCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	err := client.Stop(stopCtx)
	if err == nil {
		return nil
	}
	cancelCtx, cancelHard := context.WithTimeout(ctx, cancelTimeout)
	defer cancelHard()
	return errors.Join(fmt.Errorf("stop river: %w", err), client.StopAndCancel(cancelCtx))
}

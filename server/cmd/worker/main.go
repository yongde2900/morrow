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

	upstream "github.com/riverqueue/river"

	"github.com/yongde2900/morrow/server/internal/domain/auth"
	"github.com/yongde2900/morrow/server/internal/domain/designer"
	"github.com/yongde2900/morrow/server/internal/flow/account"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
	"github.com/yongde2900/morrow/server/internal/platform/river"
	"github.com/yongde2900/morrow/server/internal/worker"
)

// stopTimeout 是收到停止訊號後，等執行中的工作完成的時間。
const stopTimeout = 30 * time.Second

func main() {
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

	authSvc, designerSvc := auth.NewService(database, rdb), designer.NewService(database)
	workers := upstream.NewWorkers()
	upstream.AddWorker(workers, worker.NewAccountPurge(account.NewService(authSvc, designerSvc)))
	client, err := river.NewClient(database, workers, worker.PeriodicJobs())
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
	stopCtx, cancel := context.WithTimeout(ctx, stopTimeout)
	defer cancel()
	if err := client.Stop(stopCtx); err != nil {
		return fmt.Errorf("stop river: %w", err)
	}
	return nil
}

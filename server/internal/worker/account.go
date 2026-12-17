// Package worker 是 River 工作的入口：收到工作後呼叫 Service，不放商業邏輯。
package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/yongde2900/morrow/server/internal/domain/work"
	"github.com/yongde2900/morrow/server/internal/flow/account"
)

const (
	accountPurgeInterval = 24 * time.Hour
	// accountPurgeTimeout 取代 River 預設的 1 分鐘：到期帳號逐一刪除，數量多時需要較久。
	accountPurgeTimeout = 30 * time.Minute
)

// AccountPurge 永久刪除到期的帳號。
type AccountPurge struct {
	river.WorkerDefaults[account.PurgeArgs]
	account *account.Service
}

// NewAccountPurge 建立 AccountPurge。
func NewAccountPurge(accountSvc *account.Service) *AccountPurge {
	return &AccountPurge{account: accountSvc}
}

// Work 實作 river.Worker。回傳錯誤時由 River 重試。
func (w *AccountPurge) Work(ctx context.Context, _ *river.Job[account.PurgeArgs]) error {
	start := time.Now()
	res, err := w.account.Purge(ctx, start)
	level := slog.LevelInfo
	if err != nil {
		level = slog.LevelWarn
	}
	slog.Log(ctx, level, "account purge finished",
		"purged", res.Purged, "failed", res.Failed, "duration_ms", float64(time.Since(start))/float64(time.Millisecond))
	return err
}

// Timeout 實作 river.Worker。
func (w *AccountPurge) Timeout(*river.Job[account.PurgeArgs]) time.Duration {
	return accountPurgeTimeout
}

// PeriodicJobs 回傳要定期執行的工作：每 24 小時刪除一次到期帳號，啟動時也執行一次；每 5 分鐘向影片服務對帳。
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(accountPurgeInterval),
			func() (river.JobArgs, *river.InsertOpts) { return account.PurgeArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(workReconcileInterval),
			func() (river.JobArgs, *river.InsertOpts) { return work.ReconcileArgs{}, nil },
			nil,
		),
	}
}

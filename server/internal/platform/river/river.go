// Package river 建立使用 platform/db 連線池的 River client。
// River 的表由 bun migration 管理，這裡不套用 River 自己的 migration。
package river

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	upstream "github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/platform/db"
)

const maxWorkers = 10

// NewClient 建立處理預設 queue 的 River client。呼叫端負責 Start 和 Stop，
// 而且要在 d.Close 之前 Stop。
func NewClient(d *db.DB, workers *upstream.Workers, periodic []*upstream.PeriodicJob) (*upstream.Client[pgx.Tx], error) {
	client, err := upstream.NewClient(riverpgxv5.New(d.Pool()), &upstream.Config{
		Queues:       map[string]upstream.QueueConfig{upstream.QueueDefault: {MaxWorkers: maxWorkers}},
		Workers:      workers,
		PeriodicJobs: periodic,
		// 不設的話 River 只把 warn 以上寫到 STDOUT，和應用程式的 log 格式、輸出不一致。
		Logger: slog.Default(),
	})
	if err != nil {
		return nil, fmt.Errorf("river: new client: %w", err)
	}
	return client, nil
}

// Inserter 只排工作、不執行工作，排進去的工作由 NewClient 建立的 client 執行。
type Inserter struct {
	client *upstream.Client[*sql.Tx]
}

// NewInserter 建立 insert-only 的 River client。它用 database/sql 的 driver，
// 才能在 db.RunInTx（bun 交易）底下的 *sql.Tx 裡排工作。
func NewInserter(d *db.DB) (*Inserter, error) {
	client, err := upstream.NewClient(riverdatabasesql.New(d.Bun().DB), &upstream.Config{})
	if err != nil {
		return nil, fmt.Errorf("river: new inserter: %w", err)
	}
	return &Inserter{client: client}, nil
}

// InsertTx 在 tx 裡排工作，工作隨交易 commit 或 rollback。
func (i *Inserter) InsertTx(ctx context.Context, tx bun.Tx, args upstream.JobArgs, opts *upstream.InsertOpts) error {
	if _, err := i.client.InsertTx(ctx, tx.Tx, args, opts); err != nil {
		return fmt.Errorf("river: insert %s: %w", args.Kind(), err)
	}
	return nil
}

// InsertManyTx 在 tx 裡一次排多個工作，工作隨交易 commit 或 rollback。params 是空的時不做事。
func (i *Inserter) InsertManyTx(ctx context.Context, tx bun.Tx, params []upstream.InsertManyParams) error {
	if len(params) == 0 {
		return nil
	}
	if _, err := i.client.InsertManyTx(ctx, tx.Tx, params); err != nil {
		return fmt.Errorf("river: insert %d jobs: %w", len(params), err)
	}
	return nil
}

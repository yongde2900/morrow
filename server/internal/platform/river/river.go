// Package river 建立使用 platform/db 連線池的 River client。
// River 的表由 bun migration 管理，這裡不套用 River 自己的 migration。
package river

import (
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	upstream "github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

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

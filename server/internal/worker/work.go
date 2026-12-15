package worker

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/yongde2900/morrow/server/internal/domain/work"
)

const (
	workReconcileInterval = 5 * time.Minute
	// workReconcileTimeout 取代 River 預設的 1 分鐘，並且小於排程間隔：逾時的那一輪結束後，下一輪才不會和它重疊。
	workReconcileTimeout = 4 * time.Minute
)

// WorkModerate 審核轉檔完成的作品，通過就發布。
type WorkModerate struct {
	river.WorkerDefaults[work.ModerateArgs]
	work *work.Service
}

// NewWorkModerate 建立 WorkModerate。
func NewWorkModerate(workSvc *work.Service) *WorkModerate {
	return &WorkModerate{work: workSvc}
}

// Work 實作 river.Worker。回傳錯誤時由 River 重試。
func (w *WorkModerate) Work(ctx context.Context, job *river.Job[work.ModerateArgs]) error {
	return w.work.Moderate(ctx, job.Args.WorkID)
}

// WorkDeleteVideo 請影片服務刪除已經沒有作品指向的影片。
type WorkDeleteVideo struct {
	river.WorkerDefaults[work.DeleteVideoArgs]
	work *work.Service
}

// NewWorkDeleteVideo 建立 WorkDeleteVideo。
func NewWorkDeleteVideo(workSvc *work.Service) *WorkDeleteVideo {
	return &WorkDeleteVideo{work: workSvc}
}

// Work 實作 river.Worker。回傳錯誤時由 River 重試。
func (w *WorkDeleteVideo) Work(ctx context.Context, job *river.Job[work.DeleteVideoArgs]) error {
	return w.work.DeleteVideo(ctx, job.Args.VideoID)
}

// WorkReconcile 向影片服務對帳，補上漏掉的 webhook。
type WorkReconcile struct {
	river.WorkerDefaults[work.ReconcileArgs]
	work *work.Service
}

// NewWorkReconcile 建立 WorkReconcile。
func NewWorkReconcile(workSvc *work.Service) *WorkReconcile {
	return &WorkReconcile{work: workSvc}
}

// Work 實作 river.Worker。
func (w *WorkReconcile) Work(ctx context.Context, _ *river.Job[work.ReconcileArgs]) error {
	return w.work.Reconcile(ctx, time.Now())
}

// Timeout 實作 river.Worker。
func (w *WorkReconcile) Timeout(*river.Job[work.ReconcileArgs]) time.Duration {
	return workReconcileTimeout
}

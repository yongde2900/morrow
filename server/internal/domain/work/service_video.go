package work

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/platform/cloudflare"
)

const (
	// durationLimit 是長度的上限（120 秒）加上 0.5 秒的誤差。
	durationLimit = MaxDuration + 500*time.Millisecond
	// reconcileAfter 是作品建立多久之後，對帳才會去問影片服務。
	reconcileAfter = 10 * time.Minute
	// uploadExpiry 是作品建立多久還沒轉檔完成，就當作上傳失敗（已填長度、等審核工作的作品不算，由 River 重試）。
	uploadExpiry = 24 * time.Hour
	// reconcileBatchSize 是每次對帳最多處理的作品數。
	reconcileBatchSize = 100
)

// ModerateArgs 是審核作品的 River 工作參數。
type ModerateArgs struct {
	WorkID uuid.UUID `json:"work_id"`
}

// Kind 實作 river.JobArgs。
func (ModerateArgs) Kind() string { return "work_moderate" }

// DeleteVideoArgs 是刪除影片的 River 工作參數；在讓影片不再需要的交易裡排，commit 之後才執行。
type DeleteVideoArgs struct {
	VideoID string `json:"video_id"`
}

// Kind 實作 river.JobArgs。
func (DeleteVideoArgs) Kind() string { return "work_delete_video" }

// SyncVisibilityArgs 是對齊影片公開狀態的 River 工作參數；在改變作品公開狀態的交易裡排，commit 之後由 worker 對齊影片服務。
type SyncVisibilityArgs struct {
	WorkID uuid.UUID `json:"work_id"`
}

// Kind 實作 river.JobArgs。
func (SyncVisibilityArgs) Kind() string { return "work_sync_visibility" }

// ReconcileArgs 是向影片服務對帳的 River 工作參數。
type ReconcileArgs struct{}

// Kind 實作 river.JobArgs。
func (ReconcileArgs) Kind() string { return "work_reconcile" }

// InsertOpts 實作 river.JobArgsWithInsertOpts。每 5 分鐘會再排一次，失敗不需要重試。
func (ReconcileArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 1}
}

// HandleVideoEvent 處理影片服務回報的轉檔結果；webhook 和對帳都呼叫它，同一個事件重複送也安全。
// 找不到影片、作品已經處理過或不是 processing、影片還在處理時，什麼都不做。
// 轉檔完成且合格時填入長度和寬高，並在同一個交易裡排審核作品的工作。
func (s *Service) HandleVideoEvent(ctx context.Context, ev cloudflare.Event) error {
	if !ev.Ready && !ev.Failed {
		return nil
	}
	return s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		w, err := st.lockAwaitingVideo(ctx, ev.VideoID)
		if err != nil || w == nil {
			return err
		}
		if reason, ok := rejection(ev); ok {
			if ev.Failed {
				slog.WarnContext(ctx, "video transcode failed", "work_id", w.ID, "video_id", ev.VideoID)
			}
			_, err := st.failProcessing(ctx, w.ID, reason)
			return err
		}

		durationMS := int(ev.Duration.Milliseconds())
		coverMS := w.CoverTimeMS
		if coverMS >= durationMS {
			coverMS = max(durationMS-1000, 0)
		}
		if err := st.setTranscoded(ctx, w.ID, durationMS, ev.Width, ev.Height, coverMS); err != nil {
			return err
		}
		return s.inserter.InsertTx(ctx, tx, ModerateArgs{WorkID: w.ID}, nil)
	})
}

// rejection 回傳這個事件讓作品失敗的原因；事件合格時回傳 false。
func rejection(ev cloudflare.Event) (FailureReason, bool) {
	switch {
	case ev.Failed:
		return FailureTranscodeFailed, true
	case ev.Width >= ev.Height:
		return FailureNotVertical, true
	case ev.Duration > durationLimit:
		return FailureTooLong, true
	}
	return "", false
}

// Moderate 審核轉檔完成的作品，通過就發布，並在同一個交易裡排 SyncVisibilityArgs，由 worker 讓影片公開
// （帳號刪除中的作品則維持需要簽章）。作品不存在（已取消）、已經不是 processing 或還沒轉檔完成時什麼都不做；重複執行安全。
func (s *Service) Moderate(ctx context.Context, workID uuid.UUID) error {
	w, err := s.store.workByID(ctx, workID)
	if err != nil || w == nil {
		return err
	}
	if w.Status != StatusProcessing || w.DurationMS == nil {
		return nil
	}
	// 上架前在這裡（交易外）接 Rekognition 抽畫面審核：被標記的作品不發布，交給管理員。
	return s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		locked, err := st.lockWork(ctx, workID)
		if errors.Is(err, ErrWorkNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if locked.Status != StatusProcessing || locked.DurationMS == nil {
			return nil
		}
		if err := st.publishProcessing(ctx, locked.ID, time.Now().UTC().Truncate(time.Microsecond)); err != nil {
			return err
		}
		return s.inserter.InsertTx(ctx, tx, SyncVisibilityArgs{WorkID: locked.ID}, nil)
	})
}

// Reconcile 補上漏掉的 webhook：處理 now 的 10 分鐘前建立、還在等轉檔結果（processing 且沒有長度）的作品，由舊到新最多 100 個。
// 超過 24 小時的改成 failed（upload_expired）並排刪除影片的工作；其他的向影片服務查詢結果。
// 單一作品的錯誤只寫 log，等下一輪；ctx 被取消（例如工作逾時）時停止，回傳 ctx.Err()。
func (s *Service) Reconcile(ctx context.Context, now time.Time) error {
	works, err := s.store.staleProcessing(ctx, now.Add(-reconcileAfter), reconcileBatchSize)
	if err != nil {
		return err
	}
	for i, w := range works {
		if err := ctx.Err(); err != nil {
			slog.WarnContext(ctx, "reconcile stopped", "handled", i, "total", len(works), "error", err)
			return err
		}
		if now.Sub(w.CreatedAt) > uploadExpiry {
			s.expire(ctx, w)
			continue
		}
		ev, err := s.video.Status(ctx, w.VideoID)
		if errors.Is(err, cloudflare.ErrVideoNotFound) {
			// 影片不存在（例如還沒開始上傳）是正常的，等下一輪。
			slog.DebugContext(ctx, "reconcile video not found", "work_id", w.ID, "video_id", w.VideoID)
			continue
		}
		if err != nil {
			slog.WarnContext(ctx, "reconcile video status", "work_id", w.ID, "video_id", w.VideoID, "error", err)
			continue
		}
		if err := s.HandleVideoEvent(ctx, ev); err != nil {
			slog.WarnContext(ctx, "reconcile video event", "work_id", w.ID, "video_id", w.VideoID, "error", err)
		}
	}
	return nil
}

// expire 把超過期限還沒轉檔完成的作品改成 failed，並在同一個交易裡排 DeleteVideoArgs 刪影片。
// 先在交易裡重新確認作品還在等轉檔結果，webhook 剛處理完的作品不動、也不刪影片。
func (s *Service) expire(ctx context.Context, w Work) {
	err := s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		locked, err := st.lockAwaitingVideo(ctx, w.VideoID)
		if err != nil || locked == nil {
			return err
		}
		changed, err := st.failProcessing(ctx, locked.ID, FailureUploadExpired)
		if err != nil || !changed {
			return err
		}
		return s.inserter.InsertTx(ctx, tx, DeleteVideoArgs{VideoID: locked.VideoID}, nil)
	})
	if err != nil {
		slog.WarnContext(ctx, "expire work", "work_id", w.ID, "error", err)
	}
}

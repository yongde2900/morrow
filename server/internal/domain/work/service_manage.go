package work

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/domain/designer"
)

// UpdateInput 是設計師對自己作品的操作；欄位是 nil 時不改。
type UpdateInput struct {
	Unlisted *bool
	Pinned   *bool
}

// Update 下架、重新上架、置頂自己的作品。只有 published 可以操作，其他狀態回傳 ErrWorkStatusConflict；
// 不是自己的作品回傳 ErrWorkNotFound。下架時同時取消置頂；同時要求下架和置頂回傳 ErrWorkStatusConflict。
// 公開狀態改變時在同一個交易裡排 SyncVisibilityArgs，commit 之後由 worker 對齊影片服務。
func (s *Service) Update(ctx context.Context, designerID, workID uuid.UUID, in UpdateInput) (*Detail, error) {
	if in.Unlisted != nil && *in.Unlisted && in.Pinned != nil && *in.Pinned {
		return nil, ErrWorkStatusConflict
	}
	var w *Work
	err := s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		var err error
		if w, err = st.lockOwnWork(ctx, designerID, workID); err != nil {
			return err
		}
		if w.Status != StatusPublished {
			return ErrWorkStatusConflict
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		wasUnlisted := w.UnlistedAt != nil
		// 已經是要求的狀態時保留原本的時間，不改也不排工作。
		if in.Unlisted != nil {
			switch {
			case !*in.Unlisted:
				w.UnlistedAt = nil
			case w.UnlistedAt == nil:
				w.UnlistedAt, w.PinnedAt = &now, nil
			}
		}
		if in.Pinned != nil && w.UnlistedAt == nil {
			switch {
			case !*in.Pinned:
				w.PinnedAt = nil
			case w.PinnedAt == nil:
				w.PinnedAt = &now
			}
		}
		if err := st.updateManaged(ctx, w); err != nil {
			return err
		}
		if wasUnlisted != (w.UnlistedAt != nil) {
			return s.inserter.InsertTx(ctx, tx, SyncVisibilityArgs{WorkID: w.ID}, nil)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	d, err := s.designer.Designer(ctx, designerID)
	if err != nil {
		return nil, err
	}
	details, err := s.details(ctx, []Work{*w}, map[uuid.UUID]designer.Designer{designerID: *d})
	if err != nil {
		return nil, err
	}
	return &details[0], nil
}

// Delete 刪除自己的作品（任何狀態），在同一個交易裡排 DeleteVideoArgs 刪影片。
// 不是自己的作品回傳 ErrWorkNotFound。moderation 的紀錄不動。
func (s *Service) Delete(ctx context.Context, designerID, workID uuid.UUID) error {
	return s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		w, err := st.lockOwnWork(ctx, designerID, workID)
		if err != nil {
			return err
		}
		if err := st.deleteWork(ctx, workID); err != nil {
			return err
		}
		return s.inserter.InsertTx(ctx, tx, DeleteVideoArgs{VideoID: w.VideoID}, nil)
	})
}

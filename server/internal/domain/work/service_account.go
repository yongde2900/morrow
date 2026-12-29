package work

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/uptrace/bun"
)

// HideUser 在帳號刪除中隱藏使用者的所有作品（設定 owner_hidden_at），並為公開狀態因此改變的作品排 SyncVisibilityArgs；
// 沒有作品時什麼都不做。tx 必須是 auth 鎖住使用者列的交易，和帳號狀態一起提交。
func (s *Service) HideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	now := time.Now().UTC().Truncate(time.Microsecond)
	st := s.store.withTx(tx)
	if err := st.setOwnerHiddenAt(ctx, userID, &now); err != nil {
		return err
	}
	return s.queueOwnerSync(ctx, tx, st, userID)
}

// UnhideUser 取消 HideUser 的隱藏並同樣排對齊工作；tx 和 HideUser 一樣必須是 auth 的交易。
func (s *Service) UnhideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	st := s.store.withTx(tx)
	if err := st.setOwnerHiddenAt(ctx, userID, nil); err != nil {
		return err
	}
	return s.queueOwnerSync(ctx, tx, st, userID)
}

// queueOwnerSync 為設計師已發布、沒有自己下架的作品各排一個 SyncVisibilityArgs。
func (s *Service) queueOwnerSync(ctx context.Context, tx bun.Tx, st *txStore, designerID uuid.UUID) error {
	ids, err := st.listedPublishedIDs(ctx, designerID)
	if err != nil {
		return err
	}
	params := make([]river.InsertManyParams, len(ids))
	for i, id := range ids {
		params[i] = river.InsertManyParams{Args: SyncVisibilityArgs{WorkID: id}}
	}
	return s.inserter.InsertManyTx(ctx, tx, params)
}

// DeleteUserData 刪除使用者所有的作品資料，並為每支影片排一個刪除影片的工作；標籤本身不刪。沒有作品不是錯誤。
// 影片在交易 commit 之後由 worker 刪除（交易裡不呼叫影片服務），交易 rollback 時工作也一起取消。
// 在呼叫者的 tx 裡執行，和呼叫者的寫入一起提交。
func (s *Service) DeleteUserData(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	st := s.store.withTx(tx)
	videoIDs, err := st.videoIDsByDesigner(ctx, userID)
	if err != nil {
		return err
	}
	if err := st.deleteWorksByDesigner(ctx, userID); err != nil {
		return err
	}
	params := make([]river.InsertManyParams, len(videoIDs))
	for i, videoID := range videoIDs {
		params[i] = river.InsertManyParams{Args: DeleteVideoArgs{VideoID: videoID}}
	}
	return s.inserter.InsertManyTx(ctx, tx, params)
}

// DeleteVideo 請影片服務刪除影片；影片已經不存在不是錯誤。給刪除影片的工作用。
func (s *Service) DeleteVideo(ctx context.Context, videoID string) error {
	return s.video.Delete(ctx, videoID)
}

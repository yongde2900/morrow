package work

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// HideUser 在帳號刪除中隱藏使用者的所有作品（設定 owner_hidden_at）；沒有作品時什麼都不做。
// 必須在 auth 鎖住使用者列的交易裡呼叫，和帳號狀態一起提交。
func (s *Service) HideUser(ctx context.Context, userID uuid.UUID) error {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return s.store.setOwnerHiddenAt(ctx, userID, &now)
}

// UnhideUser 取消 HideUser 的隱藏。
func (s *Service) UnhideUser(ctx context.Context, userID uuid.UUID) error {
	return s.store.setOwnerHiddenAt(ctx, userID, nil)
}

// DeleteUserData 刪除使用者所有的作品資料，並為每支影片排一個刪除影片的工作；標籤本身不刪。沒有作品不是錯誤。
// 影片在交易 commit 之後由 worker 刪除（交易裡不呼叫影片服務），交易 rollback 時工作也一起取消。
// 必須在呼叫者的 RunInTx 裡執行。
func (s *Service) DeleteUserData(ctx context.Context, userID uuid.UUID) error {
	videoIDs, err := s.store.videoIDsByDesigner(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.store.deleteWorksByDesigner(ctx, userID); err != nil {
		return err
	}
	for _, videoID := range videoIDs {
		if err := s.inserter.InsertTx(ctx, DeleteVideoArgs{VideoID: videoID}, nil); err != nil {
			return err
		}
	}
	return nil
}

// DeleteVideo 請影片服務刪除影片；影片已經不存在不是錯誤。給刪除影片的工作用。
func (s *Service) DeleteVideo(ctx context.Context, videoID string) error {
	return s.video.Delete(ctx, videoID)
}

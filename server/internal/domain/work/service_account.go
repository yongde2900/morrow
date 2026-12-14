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

// DeleteUserData 刪除使用者所有的作品：先刪除每支作品的影片，任何一支失敗就回傳錯誤、不刪任何作品；
// 全部成功後刪除作品資料（work_style_tags 由外鍵 CASCADE 一起刪），標籤本身不刪。沒有作品不是錯誤。
// 不自己開交易，呼叫者負責用 RunInTx 包起來。
func (s *Service) DeleteUserData(ctx context.Context, userID uuid.UUID) error {
	videoIDs, err := s.store.videoIDsByDesigner(ctx, userID)
	if err != nil {
		return err
	}
	for _, videoID := range videoIDs {
		if err := s.video.Delete(ctx, videoID); err != nil {
			return err
		}
	}
	return s.store.deleteWorksByDesigner(ctx, userID)
}

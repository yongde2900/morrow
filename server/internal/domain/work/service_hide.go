package work

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

const maxHiddenReasonLength = 200

// Hide 下架已發布的作品並記下原因；reason 去掉前後空白後需要 1 到 200 個字。
// 作品不存在時回傳 ErrWorkNotFound，不是 published 時回傳 ErrWorkStatusConflict。
// 只改資料庫；影片服務的公開狀態用 SyncVisibility 對齊。
func (s *Service) Hide(ctx context.Context, workID uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 1 || n > maxHiddenReasonLength {
		return ErrInvalidHiddenReason
	}
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.lockForTransition(ctx, workID, StatusPublished); err != nil {
			return err
		}
		return s.store.setStatus(ctx, workID, StatusHidden, &reason)
	})
}

// Unhide 恢復被下架的作品並清掉原因。
// 作品不存在時回傳 ErrWorkNotFound，不是 hidden 時回傳 ErrWorkStatusConflict。
func (s *Service) Unhide(ctx context.Context, workID uuid.UUID) error {
	return s.db.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.lockForTransition(ctx, workID, StatusHidden); err != nil {
			return err
		}
		return s.store.setStatus(ctx, workID, StatusPublished, nil)
	})
}

// lockForTransition 鎖住作品並確認它目前是 from；必須在 RunInTx 裡呼叫。
func (s *Service) lockForTransition(ctx context.Context, workID uuid.UUID, from Status) error {
	w, err := s.store.lockWork(ctx, workID)
	if err != nil {
		return err
	}
	if w.Status != from {
		return ErrWorkStatusConflict
	}
	return nil
}

// SyncVisibility 讓影片服務的公開狀態符合作品目前的狀態：published 公開，其他都不公開。
// 重複執行安全，Hide、Unhide 之後呼叫失敗時可以重新執行。作品不存在時回傳 ErrWorkNotFound。
func (s *Service) SyncVisibility(ctx context.Context, workID uuid.UUID) error {
	w, err := s.store.workByID(ctx, workID)
	if err != nil {
		return err
	}
	if w == nil {
		return ErrWorkNotFound
	}
	return s.video.SetPublic(ctx, w.VideoID, w.Status == StatusPublished)
}

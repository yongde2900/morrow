package work

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

const maxHiddenReasonLength = 200

// Hide 在 tx 裡下架已發布的作品並記下原因；reason 去掉前後空白後需要 1 到 200 個字。
// 作品不存在時回傳 ErrWorkNotFound，不是 published 時回傳 ErrWorkStatusConflict。
// 只改資料庫；影片服務的公開狀態用 SyncVisibility 對齊。
func (s *Service) Hide(ctx context.Context, tx bun.Tx, workID uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 1 || n > maxHiddenReasonLength {
		return ErrInvalidHiddenReason
	}
	st := s.store.withTx(tx)
	if err := s.lockForTransition(ctx, st, workID, StatusPublished); err != nil {
		return err
	}
	return st.hideWork(ctx, workID, reason)
}

// Unhide 在 tx 裡恢復被下架的作品並清掉原因。
// 作品不存在時回傳 ErrWorkNotFound，不是 hidden 時回傳 ErrWorkStatusConflict。
func (s *Service) Unhide(ctx context.Context, tx bun.Tx, workID uuid.UUID) error {
	st := s.store.withTx(tx)
	if err := s.lockForTransition(ctx, st, workID, StatusHidden); err != nil {
		return err
	}
	return st.setStatus(ctx, workID, StatusPublished, nil)
}

// lockForTransition 在 st 的交易裡鎖住作品並確認它目前是 from。
func (s *Service) lockForTransition(ctx context.Context, st *txStore, workID uuid.UUID, from Status) error {
	w, err := st.lockWork(ctx, workID)
	if err != nil {
		return err
	}
	if w.Status != from {
		return ErrWorkStatusConflict
	}
	return nil
}

// SyncVisibility 讓影片服務的公開狀態符合作品目前的狀態：已發布而且設計師沒有下架時公開，其他都不公開。
// 重複執行安全，Hide、Unhide 之後呼叫失敗時可以重新執行。作品不存在時回傳 ErrWorkNotFound。
func (s *Service) SyncVisibility(ctx context.Context, workID uuid.UUID) error {
	w, err := s.store.workByID(ctx, workID)
	if err != nil {
		return err
	}
	if w == nil {
		return ErrWorkNotFound
	}
	// 不用 Public()：帳號刪除中（owner_hidden_at）的影片公開狀態由刪帳號流程處理，這裡不管。
	return s.video.SetPublic(ctx, w.VideoID, w.Status == StatusPublished && w.UnlistedAt == nil)
}

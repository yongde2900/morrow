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
// 在同一個交易裡排 SyncVisibilityArgs，commit 之後由 worker 讓影片停止公開播放。
func (s *Service) Hide(ctx context.Context, tx bun.Tx, workID uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 1 || n > maxHiddenReasonLength {
		return ErrInvalidHiddenReason
	}
	st := s.store.withTx(tx)
	if err := s.lockForTransition(ctx, st, workID, StatusPublished); err != nil {
		return err
	}
	if err := st.hideWork(ctx, workID, reason); err != nil {
		return err
	}
	return s.inserter.InsertTx(ctx, tx, SyncVisibilityArgs{WorkID: workID}, nil)
}

// Unhide 在 tx 裡恢復被下架的作品並清掉原因，並和 Hide 一樣排 SyncVisibilityArgs。
// 作品不存在時回傳 ErrWorkNotFound，不是 hidden 時回傳 ErrWorkStatusConflict。
func (s *Service) Unhide(ctx context.Context, tx bun.Tx, workID uuid.UUID) error {
	st := s.store.withTx(tx)
	if err := s.lockForTransition(ctx, st, workID, StatusHidden); err != nil {
		return err
	}
	if err := st.setStatus(ctx, workID, StatusPublished, nil); err != nil {
		return err
	}
	return s.inserter.InsertTx(ctx, tx, SyncVisibilityArgs{WorkID: workID}, nil)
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

// SyncVisibility 讓影片服務的公開狀態符合作品目前的狀態：顧客看得到（Work.Public）時公開，其他都需要簽章。
// 讀作品目前的狀態，重複執行、順序顛倒都安全；給 SyncVisibilityArgs 的工作用。作品不存在時回傳 ErrWorkNotFound。
// 同一支作品的對齊在 advisory lock 裡依序執行：後到的等前一個的 SetPublic 完成才讀狀態，較慢的請求不會蓋掉較新的結果。
// 查詢用持鎖的連線 conn，每個對齊只占一條連線。
func (s *Service) SyncVisibility(ctx context.Context, workID uuid.UUID) error {
	return s.db.WithLock(ctx, "work_sync_visibility:"+workID.String(), func(ctx context.Context, conn bun.IDB) error {
		w, err := (&store{db: conn}).workByID(ctx, workID)
		if err != nil {
			return err
		}
		if w == nil {
			return ErrWorkNotFound
		}
		return s.video.SetPublic(ctx, w.VideoID, w.Public())
	})
}

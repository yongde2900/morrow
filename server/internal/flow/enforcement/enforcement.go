// Package enforcement 負責管理員的審核決定：下架和恢復作品。
package enforcement

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/domain/moderation"
	"github.com/yongde2900/morrow/server/internal/domain/work"
	"github.com/yongde2900/morrow/server/internal/platform/db"
)

// Service 是 enforcement 流程對外的入口。
type Service struct {
	db         *db.DB
	work       *work.Service
	moderation *moderation.Service
}

// NewService 建立 enforcement.Service。
func NewService(d *db.DB, workSvc *work.Service, moderationSvc *moderation.Service) *Service {
	return &Service{db: d, work: workSvc, moderation: moderationSvc}
}

// HideWork 下架作品：在同一個交易裡改狀態並記錄審核紀錄，commit 之後再讓影片服務停止公開播放。
// 影片服務失敗時回傳錯誤，但資料庫已經是 hidden；重新執行會再對齊一次影片服務，不會多記一筆紀錄。
// 作品不是 published 時回傳 work.ErrWorkStatusConflict，同樣會對齊影片服務。
func (s *Service) HideWork(ctx context.Context, workID uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	err := s.db.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.work.Hide(ctx, workID, reason); err != nil {
			return err
		}
		return s.moderation.Record(ctx, moderation.TargetWork, workID, moderation.ActionHide, &reason)
	})
	return s.sync(ctx, workID, err)
}

// UnhideWork 恢復被下架的作品，流程和 HideWork 對稱。
func (s *Service) UnhideWork(ctx context.Context, workID uuid.UUID) error {
	err := s.db.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.work.Unhide(ctx, workID); err != nil {
			return err
		}
		return s.moderation.Record(ctx, moderation.TargetWork, workID, moderation.ActionUnhide, nil)
	})
	return s.sync(ctx, workID, err)
}

// sync 在交易之外對齊影片服務。txErr 為 nil 或 work.ErrWorkStatusConflict（上次可能只做完資料庫）時才對齊；
// 其他錯誤原樣回傳。
func (s *Service) sync(ctx context.Context, workID uuid.UUID, txErr error) error {
	if txErr != nil && !errors.Is(txErr, work.ErrWorkStatusConflict) {
		return txErr
	}
	if err := s.work.SyncVisibility(ctx, workID); err != nil {
		if txErr != nil {
			slog.WarnContext(ctx, "sync video visibility after status conflict", "work_id", workID, "error", err)
			return txErr
		}
		return err
	}
	return txErr
}

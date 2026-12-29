// Package enforcement 負責管理員的審核決定：下架和恢復作品。
package enforcement

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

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

// HideWork 下架作品：在同一個交易裡改狀態、記錄審核紀錄，並排對齊影片公開狀態的工作（work.Hide 排的），
// commit 之後由 worker 讓影片停止公開播放。作品不是 published 時回傳 work.ErrWorkStatusConflict，什麼都不改。
func (s *Service) HideWork(ctx context.Context, workID uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	return s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := s.work.Hide(ctx, tx, workID, reason); err != nil {
			return err
		}
		return s.moderation.Record(ctx, tx, moderation.TargetWork, workID, moderation.ActionHide, &reason)
	})
}

// UnhideWork 恢復被下架的作品，流程和 HideWork 對稱。
func (s *Service) UnhideWork(ctx context.Context, workID uuid.UUID) error {
	return s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := s.work.Unhide(ctx, tx, workID); err != nil {
			return err
		}
		return s.moderation.Record(ctx, tx, moderation.TargetWork, workID, moderation.ActionUnhide, nil)
	})
}

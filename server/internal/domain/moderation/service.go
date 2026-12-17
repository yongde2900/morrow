// Package moderation 保存審核紀錄。它是底層領域，不 import 其他領域，只存對方的 ID。
package moderation

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/platform/db"
)

// Service 是 moderation 領域對外的入口。
type Service struct {
	db    *db.DB
	store *store
}

// NewService 建立 moderation.Service。
func NewService(d *db.DB) *Service {
	return &Service{db: d, store: &store{db: d.Bun()}}
}

// Record 在 tx 裡新增一筆審核紀錄。紀錄要和它記錄的動作（例如下架作品）一起提交，所以由呼叫者傳入交易。
func (s *Service) Record(ctx context.Context, tx bun.Tx, targetType string, targetID uuid.UUID, action string, reason *string) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	return s.store.withTx(tx).insert(ctx, &Action{
		ID:         id,
		TargetType: targetType,
		TargetID:   targetID,
		Action:     action,
		Reason:     reason,
		CreatedAt:  time.Now().UTC().Truncate(time.Microsecond),
	})
}

// Actions 回傳對象的審核紀錄，新的在前。
func (s *Service) Actions(ctx context.Context, targetType string, targetID uuid.UUID) ([]Action, error) {
	return s.store.byTarget(ctx, targetType, targetID)
}

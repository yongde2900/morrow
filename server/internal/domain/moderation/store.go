package moderation

import (
	"context"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/db"
)

type store struct {
	db *db.DB
}

func (s *store) insert(ctx context.Context, a *Action) error {
	_, err := s.db.Conn(ctx).NewInsert().Model(a).Exec(ctx)
	return err
}

// byTarget 回傳對象的審核紀錄，新的在前。
func (s *store) byTarget(ctx context.Context, targetType string, targetID uuid.UUID) ([]Action, error) {
	var actions []Action
	err := s.db.Conn(ctx).NewSelect().Model(&actions).
		Where("target_type = ?", targetType).
		Where("target_id = ?", targetID).
		OrderExpr("created_at DESC, id DESC").
		Scan(ctx)
	return actions, err
}

package moderation

import (
	"context"

	"github.com/uptrace/bun"

	"github.com/google/uuid"
)

type store struct{ db bun.IDB }

type txStore struct {
	store
	tx bun.Tx
}

func (s *store) withTx(tx bun.Tx) *txStore {
	return &txStore{store: store{db: tx}, tx: tx}
}

func (s *store) insert(ctx context.Context, a *Action) error {
	_, err := s.db.NewInsert().Model(a).Exec(ctx)
	return err
}

// byTarget 回傳對象的審核紀錄，新的在前。
func (s *store) byTarget(ctx context.Context, targetType string, targetID uuid.UUID) ([]Action, error) {
	var actions []Action
	err := s.db.NewSelect().Model(&actions).
		Where("target_type = ?", targetType).
		Where("target_id = ?", targetID).
		OrderExpr("created_at DESC, id DESC").
		Scan(ctx)
	return actions, err
}

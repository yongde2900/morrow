package designer

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yongde2900/morrow/server/internal/platform/db"
)

type store struct {
	db *db.DB
}

// lockUser 取得以使用者為 key 的交易層級 advisory lock，交易結束時自動釋放。
// 必須在 RunInTx 裡呼叫。
func (s *store) lockUser(ctx context.Context, userID uuid.UUID) error {
	_, err := s.db.Conn(ctx).NewRaw("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", userID.String()).Exec(ctx)
	return err
}

// insertApplication 新增申請；已有審核中的申請時回傳 ErrApplicationPending（靠部分唯一索引判斷，不先查詢）。
func (s *store) insertApplication(ctx context.Context, a *Application) error {
	_, err := s.db.Conn(ctx).NewInsert().Model(a).Exec(ctx)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "designer_applications_one_pending" {
		return ErrApplicationPending
	}
	return err
}

// latestApplication 回傳最近一筆申請；沒有時回傳 nil, nil。
func (s *store) latestApplication(ctx context.Context, userID uuid.UUID) (*Application, error) {
	a := new(Application)
	err := s.db.Conn(ctx).NewSelect().Model(a).Where("user_id = ?", userID).Order("created_at DESC").Limit(1).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

func (s *store) designerExists(ctx context.Context, userID uuid.UUID) (bool, error) {
	return s.db.Conn(ctx).NewSelect().Model((*Designer)(nil)).Where("user_id = ?", userID).Exists(ctx)
}

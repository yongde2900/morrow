package auth

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/uptrace/bun"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

var errUserNotFound = errors.New("auth: user not found")

type store struct{ db bun.IDB }

type txStore struct {
	store
	tx bun.Tx
}

func (s *store) withTx(tx bun.Tx) *txStore {
	return &txStore{store: store{db: tx}, tx: tx}
}

// insertUser 新增使用者；email 已存在時回傳 ErrEmailTaken（靠唯一索引判斷，不先查詢）。
func (s *store) insertUser(ctx context.Context, u *User) error {
	_, err := s.db.NewInsert().Model(u).Exec(ctx)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
		return ErrEmailTaken
	}
	return err
}

func (s *store) getUserByEmail(ctx context.Context, email string) (*User, error) {
	u := new(User)
	err := s.db.NewSelect().Model(u).Where("email = ?", email).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *store) getUserByID(ctx context.Context, id uuid.UUID) (*User, error) {
	u := new(User)
	err := s.db.NewSelect().Model(u).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// lockUserByID 讀取使用者並鎖住那一列（SELECT … FOR UPDATE），直到 tx 結束。
func (s *txStore) lockUserByID(ctx context.Context, id uuid.UUID) (*User, error) {
	u := new(User)
	err := s.tx.NewSelect().Model(u).Where("id = ?", id).For("UPDATE").Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// updateNickname 寫入 u 的 nickname 和 updated_at。
func (s *store) updateNickname(ctx context.Context, u *User) error {
	_, err := s.db.NewUpdate().Model(u).Column("nickname", "updated_at").WherePK().Exec(ctx)
	return err
}

// updateDeletion 寫入 u 的兩個刪除欄位和 updated_at。
func (s *store) updateDeletion(ctx context.Context, u *User) error {
	_, err := s.db.NewUpdate().Model(u).
		Column("deletion_requested_at", "deletion_scheduled_at", "updated_at").
		WherePK().Exec(ctx)
	return err
}

func (s *store) deleteUser(ctx context.Context, id uuid.UUID) error {
	_, err := s.db.NewDelete().Model((*User)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

// userIDsDueForDeletion 回傳預定刪除時間不晚於 now、id 大於 after 的使用者，依 id 排序。
func (s *store) userIDsDueForDeletion(ctx context.Context, now time.Time, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := s.db.NewSelect().Model((*User)(nil)).
		Column("id").
		Where("deletion_scheduled_at <= ?", now).
		Where("id > ?", after).
		Order("id").
		Limit(int64(limit)).
		Scan(ctx, &ids)
	return ids, err
}

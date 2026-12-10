package auth

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yongde2900/morrow/server/internal/platform/db"
)

var errUserNotFound = errors.New("auth: user not found")

type store struct {
	db *db.DB
}

// insertUser 新增使用者；email 已存在時回傳 ErrEmailTaken（靠唯一索引判斷，不先查詢）。
func (s *store) insertUser(ctx context.Context, u *User) error {
	_, err := s.db.Conn(ctx).NewInsert().Model(u).Exec(ctx)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
		return ErrEmailTaken
	}
	return err
}

func (s *store) getUserByEmail(ctx context.Context, email string) (*User, error) {
	u := new(User)
	err := s.db.Conn(ctx).NewSelect().Model(u).Where("email = ?", email).Scan(ctx)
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
	err := s.db.Conn(ctx).NewSelect().Model(u).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

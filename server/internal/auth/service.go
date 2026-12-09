// Package auth 負責使用者帳號、登入和 session。
package auth

import (
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

// Service 是 auth 領域對外的入口。
type Service struct {
	db    *db.DB
	redis *redis.Client
}

// NewService 建立 auth.Service。
func NewService(d *db.DB, r *redis.Client) *Service {
	return &Service{db: d, redis: r}
}

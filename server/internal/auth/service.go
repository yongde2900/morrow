// Package auth 負責使用者帳號、登入和 session。
package auth

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

const (
	maxLoginFailures = 5
	loginFailWindow  = 15 * time.Minute
)

// Service 是 auth 領域對外的入口。
type Service struct {
	db    *db.DB
	redis *redis.Client
	store *store
}

// NewService 建立 auth.Service。
func NewService(d *db.DB, r *redis.Client) *Service {
	return &Service{db: d, redis: r, store: &store{db: d}}
}

// Register 用 email 和密碼建立帳號，成功後直接登入。
func (s *Service) Register(ctx context.Context, email, password string) (*AuthResult, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return nil, err
	}
	if err := validatePassword(password); err != nil {
		return nil, err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return nil, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	u := &User{ID: id, Email: email, PasswordHash: hash, CreatedAt: now, UpdatedAt: now}
	if err := s.store.insertUser(ctx, u); err != nil {
		return nil, err
	}
	return s.newAuthResult(ctx, u)
}

// Login 驗證 email 和密碼。email 不存在和密碼錯誤都回傳 ErrInvalidCredentials；
// 15 分鐘內失敗 5 次後回傳 ErrTooManyAttempts，不再比對密碼。
func (s *Service) Login(ctx context.Context, email, password string) (*AuthResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	key := loginFailKey(email)

	failures, err := s.loginFailures(ctx, key)
	if err != nil {
		return nil, err
	}
	if failures >= maxLoginFailures {
		return nil, ErrTooManyAttempts
	}

	u, err := s.store.getUserByEmail(ctx, email)
	if errors.Is(err, errUserNotFound) {
		_, _ = verifyPassword(password, dummyHash())
		return nil, s.recordLoginFailure(ctx, key)
	}
	if err != nil {
		return nil, err
	}
	ok, err := verifyPassword(password, u.PasswordHash)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, s.recordLoginFailure(ctx, key)
	}
	if err := s.redis.Del(ctx, key); err != nil {
		return nil, err
	}
	return s.newAuthResult(ctx, u)
}

// Me 回傳 context 裡目前登入的使用者；沒有 session 或使用者不存在時回傳 ErrUnauthenticated。
func (s *Service) Me(ctx context.Context) (*User, error) {
	id, ok := UserIDFrom(ctx)
	if !ok {
		return nil, ErrUnauthenticated
	}
	u, err := s.store.getUserByID(ctx, id)
	if errors.Is(err, errUserNotFound) {
		return nil, ErrUnauthenticated
	}
	return u, err
}

func (s *Service) newAuthResult(ctx context.Context, u *User) (*AuthResult, error) {
	token, err := s.createSession(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	return &AuthResult{Token: token, User: u}, nil
}

func loginFailKey(email string) string {
	return "login_fail:" + email
}

func (s *Service) loginFailures(ctx context.Context, key string) (int64, error) {
	v, err := s.redis.Get(ctx, key)
	if errors.Is(err, redis.ErrNil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(v, 10, 64)
}

// recordLoginFailure 記一次失敗；第一次失敗時開始 15 分鐘的計數視窗（原子操作，計數一定會過期）。
// 正常情況回傳 ErrInvalidCredentials。
func (s *Service) recordLoginFailure(ctx context.Context, key string) error {
	if _, err := s.redis.IncrWithTTL(ctx, key, loginFailWindow); err != nil {
		return err
	}
	return ErrInvalidCredentials
}

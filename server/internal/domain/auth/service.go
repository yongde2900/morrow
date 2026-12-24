// Package auth 負責使用者帳號、登入和 session。
package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

const (
	maxLoginFailures  = 5
	maxEmailLength    = 254
	maxNicknameLength = 30
)

// Service 是 auth 領域對外的入口。
type Service struct {
	db    *db.DB
	cache *cache
	store *store
}

// NewService 建立 auth.Service。
func NewService(d *db.DB, r *redis.Client) *Service {
	return &Service{db: d, cache: &cache{redis: r}, store: &store{db: d.Bun()}}
}

// Register 用 email 和密碼建立帳號，成功後直接登入。nickname 是空字串時用 email 的 @ 前面那段。
func (s *Service) Register(ctx context.Context, email, password, nickname string) (*AuthResult, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return nil, err
	}
	if err := validatePassword(password); err != nil {
		return nil, err
	}
	if nickname == "" {
		nickname = defaultNickname(email)
	} else if nickname, err = normalizeNickname(nickname); err != nil {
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
	u := &User{ID: id, Email: email, PasswordHash: hash, Nickname: nickname, CreatedAt: now, UpdatedAt: now}
	if err := s.store.insertUser(ctx, u); err != nil {
		return nil, err
	}
	return s.newAuthResult(ctx, u)
}

// Login 驗證 email 和密碼。email 不存在和密碼錯誤都回傳 ErrInvalidCredentials。
// 每次嘗試先計數再比對，所以並行的請求也無法超過 15 分鐘 5 次的上限；超過時回傳 ErrTooManyAttempts，不再比對密碼。
// 密碼正確但帳號刪除中時回傳帶額外欄位的 ErrAccountPendingDeletion，不建立 session。
func (s *Service) Login(ctx context.Context, email, password string) (*AuthResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) > maxEmailLength {
		return nil, ErrInvalidCredentials
	}
	attempts, err := s.cache.recordLoginFailure(ctx, email)
	if err != nil {
		return nil, err
	}
	if attempts > maxLoginFailures {
		return nil, ErrTooManyAttempts
	}

	u, err := s.store.getUserByEmail(ctx, email)
	if errors.Is(err, errUserNotFound) {
		_, _ = verifyPassword(password, dummyHash())
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	ok, err := verifyPassword(password, u.PasswordHash)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrInvalidCredentials
	}
	if err := s.cache.clearLoginFailures(ctx, email); err != nil {
		return nil, err
	}
	if u.DeletionScheduledAt != nil {
		token, err := s.createCancelToken(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		return nil, ErrAccountPendingDeletion.WithExtensions(map[string]any{
			"deletionScheduledAt": u.DeletionScheduledAt.UTC(),
			"deletionCancelToken": token,
		})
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

// UpdateProfile 更新目前登入的使用者的個人資料；欄位是 nil 時不改。
func (s *Service) UpdateProfile(ctx context.Context, nickname *string) (*User, error) {
	u, err := s.Me(ctx)
	if err != nil || nickname == nil {
		return u, err
	}
	if u.Nickname, err = normalizeNickname(*nickname); err != nil {
		return nil, err
	}
	u.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if err := s.store.updateNickname(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Service) newAuthResult(ctx context.Context, u *User) (*AuthResult, error) {
	token, err := s.createSession(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	return &AuthResult{Token: token, User: u}, nil
}

package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

// sessionTTL 是 session 沒有使用多久就失效；每次驗證成功都會重新計算。
const sessionTTL = 30 * 24 * time.Hour

type sessionCtxKey struct{}

type session struct {
	userID uuid.UUID
	token  string
}

// WithSession 把已驗證的 session 放進 context，由認證 middleware 呼叫。
func WithSession(ctx context.Context, userID uuid.UUID, token string) context.Context {
	return context.WithValue(ctx, sessionCtxKey{}, session{userID: userID, token: token})
}

// UserIDFrom 取出目前登入的 user id。
func UserIDFrom(ctx context.Context) (uuid.UUID, bool) {
	s, ok := ctx.Value(sessionCtxKey{}).(session)
	return s.userID, ok
}

// Authenticate 驗證 token，成功時延長 session 並回傳 user id；失敗回傳 ErrUnauthenticated。
func (s *Service) Authenticate(ctx context.Context, token string) (uuid.UUID, error) {
	if token == "" {
		return uuid.Nil, ErrUnauthenticated
	}
	value, err := s.redis.GetEx(ctx, sessionKey(token), sessionTTL)
	if errors.Is(err, redis.ErrNil) {
		return uuid.Nil, ErrUnauthenticated
	}
	if err != nil {
		return uuid.Nil, err
	}
	userID, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, fmt.Errorf("auth: invalid session value: %w", err)
	}
	return userID, nil
}

// Logout 刪除 context 裡目前的 session，讓它的 token 立刻失效。
func (s *Service) Logout(ctx context.Context) error {
	sess, ok := ctx.Value(sessionCtxKey{}).(session)
	if !ok {
		return ErrUnauthenticated
	}
	return s.redis.Del(ctx, sessionKey(sess.token))
}

// createSession 建立新的 session，回傳要交給 App 的 token。
func (s *Service) createSession(ctx context.Context, userID uuid.UUID) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	if err := s.redis.Set(ctx, sessionKey(token), userID.String(), sessionTTL); err != nil {
		return "", err
	}
	return token, nil
}

// sessionKey 回傳 session 在 Redis 的 key。只存 token 的雜湊，Redis 的資料外洩也拿不到可用的 token。
func sessionKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "session:" + hex.EncodeToString(sum[:])
}

package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"

	"github.com/google/uuid"
)

type sessionCtxKey struct{}

type session struct {
	userID uuid.UUID
	field  string
}

// WithSession 把已驗證的 session 放進 context，由認證 middleware 呼叫。
func WithSession(ctx context.Context, userID uuid.UUID, token string) context.Context {
	_, secret, _ := strings.Cut(token, ".")
	return context.WithValue(ctx, sessionCtxKey{}, session{userID: userID, field: sessionField(secret)})
}

// UserIDFrom 取出目前登入的 user id。
func UserIDFrom(ctx context.Context) (uuid.UUID, bool) {
	s, ok := ctx.Value(sessionCtxKey{}).(session)
	return s.userID, ok
}

// Authenticate 驗證 token，成功時延長 session 並回傳 user id；失敗回傳 ErrUnauthenticated。
func (s *Service) Authenticate(ctx context.Context, token string) (uuid.UUID, error) {
	userID, secret, ok := parseToken(token)
	if !ok {
		return uuid.Nil, ErrUnauthenticated
	}
	found, err := s.cache.touchSession(ctx, userID, sessionField(secret))
	if err != nil {
		return uuid.Nil, err
	}
	if !found {
		return uuid.Nil, ErrUnauthenticated
	}
	return userID, nil
}

// Logout 刪除 context 裡目前的 session，讓它的 token 立刻失效。
func (s *Service) Logout(ctx context.Context) error {
	sess, ok := ctx.Value(sessionCtxKey{}).(session)
	if !ok {
		return ErrUnauthenticated
	}
	return s.cache.deleteSession(ctx, sess.userID, sess.field)
}

// createSession 建立新的 session，回傳要交給 App 的 token：<user id>.<secret>。
func (s *Service) createSession(ctx context.Context, userID uuid.UUID) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	secret := base64.RawURLEncoding.EncodeToString(raw)
	createdAt := time.Now().UTC().Format(time.RFC3339)
	if err := s.cache.saveSession(ctx, userID, sessionField(secret), createdAt); err != nil {
		return "", err
	}
	return userID.String() + "." + secret, nil
}

// revokeAllSessions 讓這個使用者的所有 token 立刻失效。
func (s *Service) revokeAllSessions(ctx context.Context, userID uuid.UUID) error {
	return s.cache.deleteAllSessions(ctx, userID)
}

// parseToken 拆出 token 裡的 user id 和 secret；格式不對時 ok 為 false。
func parseToken(token string) (userID uuid.UUID, secret string, ok bool) {
	id, secret, found := strings.Cut(token, ".")
	if !found || secret == "" {
		return uuid.Nil, "", false
	}
	userID, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, "", false
	}
	return userID, secret, true
}

// sessionField 回傳 session 在 Hash 裡的 field。只存 secret 的雜湊，Redis 的資料外洩也拿不到可用的 token。
func sessionField(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

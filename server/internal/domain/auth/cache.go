package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

const (
	// sessionTTL 是 session 沒有使用多久就失效；每次驗證成功都會重新計算。
	sessionTTL = 30 * 24 * time.Hour
	// cancelTokenTTL 是取消憑證的有效時間。
	cancelTokenTTL = 10 * time.Minute
	// loginFailWindow 是登入失敗計數的時間窗，從第一次失敗起算。
	loginFailWindow = 15 * time.Minute
)

// cache 是 auth 在 Redis 上的資料。這些資料遺失了也能接受：session 遺失等於登出，
// 取消憑證遺失要重新登入取得新的，登入失敗計數遺失等於歸零。
// 傳進來的 session field 和取消憑證 hash 都已經雜湊過。
type cache struct {
	redis *redis.Client
}

// recordLoginFailure 把 email 的失敗次數加 1 並回傳新的值。
func (c *cache) recordLoginFailure(ctx context.Context, email string) (int64, error) {
	return c.redis.IncrWithTTL(ctx, loginFailKey(email), loginFailWindow)
}

func (c *cache) clearLoginFailures(ctx context.Context, email string) error {
	return c.redis.Del(ctx, loginFailKey(email))
}

func (c *cache) saveSession(ctx context.Context, userID uuid.UUID, field, createdAt string) error {
	return c.redis.HSetEx(ctx, sessionKey(userID), field, createdAt, sessionTTL)
}

// touchSession 在 session 存在時延長它的期限並回傳 true。
func (c *cache) touchSession(ctx context.Context, userID uuid.UUID, field string) (bool, error) {
	_, err := c.redis.HGetEx(ctx, sessionKey(userID), field, sessionTTL)
	if errors.Is(err, redis.ErrNil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (c *cache) deleteSession(ctx context.Context, userID uuid.UUID, field string) error {
	return c.redis.HDel(ctx, sessionKey(userID), field)
}

func (c *cache) deleteAllSessions(ctx context.Context, userID uuid.UUID) error {
	return c.redis.Del(ctx, sessionKey(userID))
}

func (c *cache) saveCancelToken(ctx context.Context, hash string, userID uuid.UUID) error {
	return c.redis.Set(ctx, cancelTokenKey(hash), userID.String(), cancelTokenTTL)
}

// takeCancelToken 一次取出並刪除取消憑證，回傳它的 user id；憑證不存在時回傳 false。
func (c *cache) takeCancelToken(ctx context.Context, hash string) (uuid.UUID, bool, error) {
	value, err := c.redis.GetDel(ctx, cancelTokenKey(hash))
	if errors.Is(err, redis.ErrNil) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, err
	}
	userID, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, false, err
	}
	return userID, true, nil
}

func loginFailKey(email string) string {
	return "login_fail:" + email
}

// sessionKey 回傳這個使用者所有 session 所在的 Hash。
func sessionKey(userID uuid.UUID) string {
	return "user_sessions:" + userID.String()
}

func cancelTokenKey(hash string) string {
	return "deletion_cancel:" + hash
}

package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/redis"
	"github.com/yongde2900/morrow/server/internal/platform/redis/redistest"
)

func newTestCache(t *testing.T) *cache {
	t.Helper()
	return &cache{redis: redistest.New(t)}
}

// assertTTL 檢查剩下的存活時間約等於 want。
func assertTTL(t *testing.T, ttl time.Duration, err error, want time.Duration) {
	t.Helper()
	if err != nil || ttl <= want-time.Minute || ttl > want {
		t.Fatalf("TTL = %v, %v; want about %v", ttl, err, want)
	}
}

func TestCacheLoginFailures(t *testing.T) {
	c := newTestCache(t)
	ctx := context.Background()
	const key = "login_fail:amy@example.com"

	for want := int64(1); want <= 2; want++ {
		got, err := c.recordLoginFailure(ctx, "amy@example.com")
		if err != nil || got != want {
			t.Fatalf("recordLoginFailure() = %d, %v; want %d", got, err, want)
		}
	}
	ttl, err := c.redis.TTL(ctx, key)
	assertTTL(t, ttl, err, 15*time.Minute)

	if err := c.clearLoginFailures(ctx, "amy@example.com"); err != nil {
		t.Fatalf("clearLoginFailures() error = %v", err)
	}
	if _, err := c.redis.Get(ctx, key); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("Get() after clear error = %v, want ErrNil", err)
	}
}

func TestCacheSaveSession(t *testing.T) {
	c := newTestCache(t)
	ctx := context.Background()
	userID := uuid.New()
	key := "user_sessions:" + userID.String()

	if err := c.saveSession(ctx, userID, "f1", "2026-12-12T00:00:00Z"); err != nil {
		t.Fatalf("saveSession() error = %v", err)
	}
	ttl, err := c.redis.HTTL(ctx, key, "f1")
	assertTTL(t, ttl, err, 30*24*time.Hour)
	value, err := c.redis.HGetEx(ctx, key, "f1", time.Hour)
	if err != nil || value != "2026-12-12T00:00:00Z" {
		t.Fatalf("stored value = %q, %v", value, err)
	}
}

func TestCacheTouchSession(t *testing.T) {
	c := newTestCache(t)
	ctx := context.Background()
	userID := uuid.New()
	key := "user_sessions:" + userID.String()
	if err := c.redis.HSetEx(ctx, key, "f1", "t", time.Minute); err != nil {
		t.Fatal(err)
	}

	found, err := c.touchSession(ctx, userID, "f1")
	if err != nil || !found {
		t.Fatalf("touchSession() = %v, %v; want true", found, err)
	}
	ttl, err := c.redis.HTTL(ctx, key, "f1")
	assertTTL(t, ttl, err, 30*24*time.Hour)

	found, err = c.touchSession(ctx, userID, "missing")
	if err != nil || found {
		t.Fatalf("touchSession(missing) = %v, %v; want false", found, err)
	}
}

func TestCacheDeleteSessions(t *testing.T) {
	c := newTestCache(t)
	ctx := context.Background()
	amy, bob := uuid.New(), uuid.New()
	for _, s := range []struct {
		userID uuid.UUID
		field  string
	}{{amy, "f1"}, {amy, "f2"}, {amy, "f3"}, {bob, "f1"}} {
		if err := c.saveSession(ctx, s.userID, s.field, "t"); err != nil {
			t.Fatal(err)
		}
	}
	assertSession := func(userID uuid.UUID, field string, want bool) {
		t.Helper()
		found, err := c.touchSession(ctx, userID, field)
		if err != nil || found != want {
			t.Fatalf("touchSession(%s, %s) = %v, %v; want %v", userID, field, found, err, want)
		}
	}

	if err := c.deleteSession(ctx, amy, "f1"); err != nil {
		t.Fatalf("deleteSession() error = %v", err)
	}
	assertSession(amy, "f1", false)
	assertSession(amy, "f2", true)
	assertSession(bob, "f1", true)

	if err := c.deleteAllSessions(ctx, amy); err != nil {
		t.Fatalf("deleteAllSessions() error = %v", err)
	}
	assertSession(amy, "f2", false)
	assertSession(amy, "f3", false)
	assertSession(bob, "f1", true)
}

func TestCacheCancelToken(t *testing.T) {
	c := newTestCache(t)
	ctx := context.Background()
	userID := uuid.New()

	if err := c.saveCancelToken(ctx, "abc123", userID); err != nil {
		t.Fatalf("saveCancelToken() error = %v", err)
	}
	ttl, err := c.redis.TTL(ctx, "deletion_cancel:abc123")
	assertTTL(t, ttl, err, 10*time.Minute)

	got, found, err := c.takeCancelToken(ctx, "abc123")
	if err != nil || !found || got != userID {
		t.Fatalf("takeCancelToken() = %v, %v, %v; want %v, true", got, found, err, userID)
	}
	got, found, err = c.takeCancelToken(ctx, "abc123")
	if err != nil || found || got != uuid.Nil {
		t.Fatalf("second takeCancelToken() = %v, %v, %v; want Nil, false", got, found, err)
	}
}

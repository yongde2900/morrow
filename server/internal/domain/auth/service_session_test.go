package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
	"github.com/yongde2900/morrow/server/internal/platform/redis/redistest"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	return NewService(dbtest.New(t), redistest.New(t))
}

func TestSessionAuthenticatesToItsUser(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	userID := uuid.New()

	token, err := s.createSession(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Authenticate(ctx, token)
	if err != nil || got != userID {
		t.Fatalf("Authenticate() = %v, %v; want %v, nil", got, err, userID)
	}
}

func TestAuthenticateExtendsSession(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	token, err := s.createSession(ctx, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.redis.Expire(ctx, sessionKey(token), time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, token); err != nil {
		t.Fatal(err)
	}
	ttl, err := s.redis.TTL(ctx, sessionKey(token))
	if err != nil {
		t.Fatal(err)
	}
	if ttl < sessionTTL-time.Minute {
		t.Fatalf("TTL after Authenticate = %v, want about %v", ttl, sessionTTL)
	}
}

func TestRedisStoresTokenHashNotToken(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	token, err := s.createSession(ctx, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.redis.Get(ctx, sessionKey(token)); err != nil {
		t.Fatalf("session under hashed key: %v", err)
	}
	if _, err := s.redis.Get(ctx, "session:"+token); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("raw token found in Redis (err = %v), want only the hash", err)
	}
}

func TestAuthenticateRejectsUnknownAndEmptyTokens(t *testing.T) {
	s := newTestService(t)
	for _, token := range []string{"", "not-a-real-token"} {
		if _, err := s.Authenticate(context.Background(), token); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("Authenticate(%q) error = %v, want ErrUnauthenticated", token, err)
		}
	}
}

func TestLogoutInvalidatesToken(t *testing.T) {
	s := newTestService(t)
	userID := uuid.New()
	token, err := s.createSession(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}

	ctx := WithSession(context.Background(), userID, token)
	if err := s.Logout(ctx); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if _, err := s.Authenticate(context.Background(), token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("Authenticate() after Logout error = %v, want ErrUnauthenticated", err)
	}
}

func TestLogoutWithoutSessionIsUnauthenticated(t *testing.T) {
	s := newTestService(t)
	if err := s.Logout(context.Background()); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("Logout() error = %v, want ErrUnauthenticated", err)
	}
}

func TestUserIDFromContext(t *testing.T) {
	if _, ok := UserIDFrom(context.Background()); ok {
		t.Fatal("UserIDFrom(empty ctx) ok = true, want false")
	}
	id := uuid.New()
	got, ok := UserIDFrom(WithSession(context.Background(), id, "t"))
	if !ok || got != id {
		t.Fatalf("UserIDFrom() = %v, %v; want %v, true", got, ok, id)
	}
}

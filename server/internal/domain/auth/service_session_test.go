package auth

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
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

func TestTokenCarriesUserIDAndSecret(t *testing.T) {
	s := newTestService(t)
	userID := uuid.New()

	token, err := s.createSession(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f-]{36}\.[A-Za-z0-9_-]{43}$`).MatchString(token) {
		t.Fatalf("token = %q, want <user id>.<secret>", token)
	}
	if id, _, _ := strings.Cut(token, "."); id != userID.String() {
		t.Fatalf("token user id = %q, want %v", id, userID)
	}
}

func TestAuthenticateExtendsOnlyItsOwnSession(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	userID := uuid.New()

	var fields []string
	var tokens []string
	for range 2 {
		token, err := s.createSession(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		_, secret, _ := strings.Cut(token, ".")
		field := sessionField(secret)
		// 把期限縮短，才看得出哪一個被延長。
		if err := s.cache.redis.HSetEx(ctx, sessionKey(userID), field, "t", time.Minute); err != nil {
			t.Fatal(err)
		}
		tokens = append(tokens, token)
		fields = append(fields, field)
	}

	if _, err := s.Authenticate(ctx, tokens[0]); err != nil {
		t.Fatal(err)
	}
	ttl, err := s.cache.redis.HTTL(ctx, sessionKey(userID), fields[0])
	if err != nil {
		t.Fatal(err)
	}
	if ttl < sessionTTL-time.Minute {
		t.Fatalf("TTL after Authenticate = %v, want about %v", ttl, sessionTTL)
	}
	other, err := s.cache.redis.HTTL(ctx, sessionKey(userID), fields[1])
	if err != nil {
		t.Fatal(err)
	}
	if other > time.Minute {
		t.Fatalf("other session TTL = %v, want it unchanged (<= 1m)", other)
	}
}

func TestNewSessionExpiresAfterSessionTTL(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	userID := uuid.New()

	token, err := s.createSession(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	_, secret, _ := strings.Cut(token, ".")
	ttl, err := s.cache.redis.HTTL(ctx, sessionKey(userID), sessionField(secret))
	if err != nil {
		t.Fatal(err)
	}
	if ttl < sessionTTL-time.Minute || ttl > sessionTTL {
		t.Fatalf("TTL = %v, want about %v", ttl, sessionTTL)
	}
}

func TestRedisStoresNoRawSecret(t *testing.T) {
	client, dump := redistest.NewWithDump(t)
	s := NewService(dbtest.New(t), client)
	ctx := context.Background()

	token, err := s.createSession(ctx, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	_, secret, _ := strings.Cut(token, ".")
	stored := dump()
	if len(stored) == 0 {
		t.Fatal("nothing stored in Redis")
	}
	for _, item := range stored {
		if strings.Contains(item, secret) {
			t.Fatalf("raw secret found in Redis: %q", item)
		}
	}
}

func TestAuthenticateRejectsMalformedTokens(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	userID := uuid.New()
	token, err := s.createSession(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	_, secret, _ := strings.Cut(token, ".")

	for _, bad := range []string{secret, userID.String(), "not-a-uuid." + secret, userID.String() + ".", "." + secret} {
		if _, err := s.Authenticate(ctx, bad); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("Authenticate(%q) error = %v, want ErrUnauthenticated", bad, err)
		}
	}
}

func TestAuthenticateRejectsSecretWithAnotherUsersID(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	a, b := uuid.New(), uuid.New()
	tokenA, err := s.createSession(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.createSession(ctx, b); err != nil {
		t.Fatal(err)
	}
	_, secretA, _ := strings.Cut(tokenA, ".")

	if _, err := s.Authenticate(ctx, b.String()+"."+secretA); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("Authenticate() error = %v, want ErrUnauthenticated", err)
	}
}

func TestRevokeAllSessionsOnlyAffectsThatUser(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	a, b := uuid.New(), uuid.New()

	var tokens []string
	for _, id := range []uuid.UUID{a, a, b} {
		token, err := s.createSession(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		tokens = append(tokens, token)
	}
	if err := s.revokeAllSessions(ctx, a); err != nil {
		t.Fatal(err)
	}
	for _, token := range tokens[:2] {
		if _, err := s.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("Authenticate() after revoke error = %v, want ErrUnauthenticated", err)
		}
	}
	if got, err := s.Authenticate(ctx, tokens[2]); err != nil || got != b {
		t.Fatalf("other user Authenticate() = %v, %v; want %v, nil", got, err, b)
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

func TestLogoutInvalidatesOnlyThatToken(t *testing.T) {
	s := newTestService(t)
	userID := uuid.New()
	token, err := s.createSession(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := s.createSession(context.Background(), userID)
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
	if _, err := s.Authenticate(context.Background(), kept); err != nil {
		t.Fatalf("other session Authenticate() error = %v, want nil", err)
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

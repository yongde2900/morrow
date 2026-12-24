package auth

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

func TestRegisterCreatesUserAndSession(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	res, err := s.Register(ctx, "  Amy@Example.COM ", "correct-horse", "")
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if res.User.Email != "amy@example.com" {
		t.Fatalf("email = %q, want normalized amy@example.com", res.User.Email)
	}
	if res.User.ID.Version() != 7 {
		t.Fatalf("user id version = %d, want UUIDv7", res.User.ID.Version())
	}
	if res.User.CreatedAt.IsZero() {
		t.Fatal("CreatedAt is zero")
	}
	got, err := s.Authenticate(ctx, res.Token)
	if err != nil || got != res.User.ID {
		t.Fatalf("Authenticate(token from Register) = %v, %v; want %v", got, err, res.User.ID)
	}
}

func TestRegisterRejectsDuplicateEmailIgnoringCase(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	if _, err := s.Register(ctx, "amy@example.com", "correct-horse", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Register(ctx, "AMY@example.com", "another-pass", ""); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("second Register() error = %v, want ErrEmailTaken", err)
	}
}

func TestRegisterValidatesInput(t *testing.T) {
	s := newTestService(t)
	tests := []struct {
		name, email, password, nickname string
		want                            error
	}{
		{"empty email", "", "correct-horse", "", ErrInvalidEmail},
		{"no at sign", "amy.example.com", "correct-horse", "", ErrInvalidEmail},
		{"display name", "Amy <amy@example.com>", "correct-horse", "", ErrInvalidEmail},
		{"too long email", strings.Repeat("a", 250) + "@x.co", "correct-horse", "", ErrInvalidEmail},
		{"short password", "amy@example.com", "1234567", "", ErrWeakPassword},
		{"long password", "amy@example.com", strings.Repeat("密", 129), "", ErrWeakPassword},
		{"blank nickname", "amy@example.com", "correct-horse", " ​ ", ErrInvalidNickname},
		{"long nickname", "amy@example.com", "correct-horse", strings.Repeat("暱", 31), ErrInvalidNickname},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.Register(context.Background(), tt.email, tt.password, tt.nickname); !errors.Is(err, tt.want) {
				t.Fatalf("Register() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestRegisterAcceptsPasswordLengthBoundaries(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Register(context.Background(), "min@example.com", "12345678", ""); err != nil {
		t.Fatalf("8-char password: %v", err)
	}
	if _, err := s.Register(context.Background(), "max@example.com", strings.Repeat("密", 128), ""); err != nil {
		t.Fatalf("128-rune password: %v", err)
	}
}

func TestLoginWithCorrectPassword(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	reg, err := s.Register(ctx, "amy@example.com", "correct-horse", "")
	if err != nil {
		t.Fatal(err)
	}

	res, err := s.Login(ctx, " AMY@example.com", "correct-horse")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if res.User.ID != reg.User.ID || res.Token == "" || res.Token == reg.Token {
		t.Fatalf("Login() = %+v, want same user and a new token", res)
	}
}

func TestLoginFailuresAreIndistinguishable(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	if _, err := s.Register(ctx, "amy@example.com", "correct-horse", ""); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Login(ctx, "amy@example.com", "wrong-horse"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password error = %v, want ErrInvalidCredentials", err)
	}
	if _, err := s.Login(ctx, "nobody@example.com", "correct-horse"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown email error = %v, want ErrInvalidCredentials", err)
	}
}

func TestLoginLocksAfterFiveFailures(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	if _, err := s.Register(ctx, "amy@example.com", "correct-horse", ""); err != nil {
		t.Fatal(err)
	}

	for i := range 5 {
		if _, err := s.Login(ctx, "amy@example.com", "wrong-horse"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("failure %d error = %v, want ErrInvalidCredentials", i+1, err)
		}
	}
	if _, err := s.Login(ctx, "amy@example.com", "correct-horse"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("login after 5 failures error = %v, want ErrTooManyAttempts", err)
	}
	ttl, err := s.cache.redis.TTL(ctx, loginFailKey("amy@example.com"))
	if err != nil || ttl <= 0 || ttl > loginFailWindow {
		t.Fatalf("failure counter TTL = %v, %v; want (0, %v]", ttl, err, loginFailWindow)
	}
}

func TestSuccessfulLoginClearsFailures(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	if _, err := s.Register(ctx, "amy@example.com", "correct-horse", ""); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		_, _ = s.Login(ctx, "amy@example.com", "wrong-horse")
	}
	if _, err := s.Login(ctx, "amy@example.com", "correct-horse"); err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if _, err := s.cache.redis.Get(ctx, loginFailKey("amy@example.com")); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("failure counter after success: err = %v, want ErrNil", err)
	}
}

func TestMeReturnsLoggedInUser(t *testing.T) {
	s := newTestService(t)
	reg, err := s.Register(context.Background(), "amy@example.com", "correct-horse", "")
	if err != nil {
		t.Fatal(err)
	}

	u, err := s.Me(WithSession(context.Background(), reg.User.ID, reg.Token))
	if err != nil || u.ID != reg.User.ID || u.Email != "amy@example.com" {
		t.Fatalf("Me() = %+v, %v", u, err)
	}
}

func TestMeWithoutSessionOrUserIsUnauthenticated(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Me(context.Background()); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("Me() without session error = %v, want ErrUnauthenticated", err)
	}
	reg, err := s.Register(context.Background(), "amy@example.com", "correct-horse", "")
	if err != nil {
		t.Fatal(err)
	}
	ghost := reg.User.ID
	ghost[15] ^= 0xff
	if _, err := s.Me(WithSession(context.Background(), ghost, "t")); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("Me() for missing user error = %v, want ErrUnauthenticated", err)
	}
}

func TestConcurrentLoginsCannotExceedLimit(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	if _, err := s.Register(ctx, "amy@example.com", "correct-horse", ""); err != nil {
		t.Fatal(err)
	}

	const attempts = 20
	var wg sync.WaitGroup
	var invalid, tooMany atomic.Int32
	unexpected := make(chan error, attempts)
	for range attempts {
		wg.Go(func() {
			_, err := s.Login(ctx, "amy@example.com", "wrong-horse")
			switch {
			case errors.Is(err, ErrInvalidCredentials):
				invalid.Add(1)
			case errors.Is(err, ErrTooManyAttempts):
				tooMany.Add(1)
			default:
				unexpected <- err
			}
		})
	}
	wg.Wait()
	close(unexpected)
	for err := range unexpected {
		t.Fatalf("unexpected Login() error: %v", err)
	}
	if invalid.Load() != maxLoginFailures || tooMany.Load() != attempts-maxLoginFailures {
		t.Fatalf("invalid = %d, tooMany = %d; want %d and %d", invalid.Load(), tooMany.Load(), maxLoginFailures, attempts-maxLoginFailures)
	}
}

func TestLoginRejectsOverlongEmailWithoutCounting(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	email := strings.Repeat("a", 250) + "@x.co"

	if _, err := s.Login(ctx, email, "whatever-pass"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login() error = %v, want ErrInvalidCredentials", err)
	}
	if _, err := s.cache.redis.Get(ctx, loginFailKey(email)); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("failure counter for overlong email: err = %v, want ErrNil (nothing written)", err)
	}
}

func TestRegisterNickname(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	tests := []struct{ name, email, nickname, want string }{
		{"given", "a1@example.com", "  小美​ ", "小美"},
		{"thirty runes", "a2@example.com", strings.Repeat("暱", 30), strings.Repeat("暱", 30)},
		{"default from email", "Amy.Lin@Example.com", "", "amy.lin"},
		{"default truncated", strings.Repeat("a", 40) + "@example.com", "", strings.Repeat("a", 30)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := s.Register(ctx, tt.email, "correct-horse", tt.nickname)
			if err != nil {
				t.Fatalf("Register() error = %v", err)
			}
			if res.User.Nickname != tt.want {
				t.Fatalf("nickname = %q, want %q", res.User.Nickname, tt.want)
			}
			stored, err := s.store.getUserByID(ctx, res.User.ID)
			if err != nil || stored.Nickname != tt.want {
				t.Fatalf("stored nickname = %v, %v; want %q", stored, err, tt.want)
			}
		})
	}
}

func TestUpdateProfileNickname(t *testing.T) {
	s := newTestService(t)
	res, err := s.Register(context.Background(), "amy@example.com", "correct-horse", "Amy")
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithSession(context.Background(), res.User.ID, res.Token)

	nickname := "  小美 "
	u, err := s.UpdateProfile(ctx, &nickname)
	if err != nil {
		t.Fatalf("UpdateProfile() error = %v", err)
	}
	if u.Nickname != "小美" || !u.UpdatedAt.After(res.User.UpdatedAt) {
		t.Fatalf("user = %+v, want nickname 小美 and a newer updated_at", u)
	}
	stored, err := s.Me(ctx)
	if err != nil || stored.Nickname != "小美" {
		t.Fatalf("Me() = %v, %v", stored, err)
	}

	unchanged, err := s.UpdateProfile(ctx, nil)
	if err != nil || unchanged.Nickname != "小美" {
		t.Fatalf("UpdateProfile(nil) = %v, %v; want nickname unchanged", unchanged, err)
	}

	for _, bad := range []string{"", " ​ ", strings.Repeat("暱", 31), "a\nb"} {
		if _, err := s.UpdateProfile(ctx, &bad); !errors.Is(err, ErrInvalidNickname) {
			t.Errorf("UpdateProfile(%q) error = %v, want ErrInvalidNickname", bad, err)
		}
	}
	if _, err := s.UpdateProfile(context.Background(), &nickname); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("without user: error = %v, want ErrUnauthenticated", err)
	}
}

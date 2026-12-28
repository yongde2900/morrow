package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/apperr"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
	"github.com/yongde2900/morrow/server/internal/platform/redis/redistest"
)

const testEmail, testPassword = "amy@example.com", "correct-horse"

func registerUser(t *testing.T, s *Service, email string) *AuthResult {
	t.Helper()
	res, err := s.Register(context.Background(), email, testPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func sessionCtx(res *AuthResult) context.Context {
	return WithSession(context.Background(), res.User.ID, res.Token)
}

func noop(context.Context, bun.Tx, uuid.UUID) error { return nil }

func noData(context.Context, bun.Tx) error { return nil }

func reload(t *testing.T, s *Service, id uuid.UUID) *User {
	t.Helper()
	u, err := s.store.getUserByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// setPending 直接把使用者設成刪除中，預定刪除時間是 scheduled。
func setPending(t *testing.T, s *Service, id uuid.UUID, scheduled time.Time) {
	t.Helper()
	_, err := s.db.Bun().NewUpdate().Model((*User)(nil)).
		Set("deletion_requested_at = ?", scheduled.Add(-DeletionGracePeriod)).
		Set("deletion_scheduled_at = ?", scheduled).
		Where("id = ?", id).Exec(context.Background())
	if err != nil {
		t.Fatal(err)
	}
}

func cancelTokenFromLogin(t *testing.T, s *Service, email string) string {
	t.Helper()
	_, err := s.Login(context.Background(), email, testPassword)
	_, token := pendingDeletion(t, err)
	return token
}

// pendingDeletion 確認 err 是 ErrAccountPendingDeletion，回傳它帶的刪除時間和取消憑證。
func pendingDeletion(t *testing.T, err error) (time.Time, string) {
	t.Helper()
	var appErr *apperr.Error
	if !errors.Is(err, ErrAccountPendingDeletion) || !errors.As(err, &appErr) {
		t.Fatalf("error = %v, want ErrAccountPendingDeletion", err)
	}
	scheduled, ok := appErr.Extensions["deletionScheduledAt"].(time.Time)
	token, _ := appErr.Extensions["deletionCancelToken"].(string)
	if !ok || scheduled.Location() != time.UTC || token == "" {
		t.Fatalf("Extensions = %v, want a UTC deletionScheduledAt and a deletionCancelToken", appErr.Extensions)
	}
	return scheduled, token
}

// assertRowLocked 確認另一條連線拿不到這個使用者的列鎖。
func assertRowLocked(t *testing.T, s *Service, id uuid.UUID) {
	t.Helper()
	err := s.db.Bun().NewSelect().Model(new(User)).
		Where("id = ?", id).For("UPDATE NOWAIT").Scan(context.Background())
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "55P03" {
		t.Errorf("SELECT FOR UPDATE NOWAIT error = %v, want lock_not_available (55P03)", err)
	}
}

func assertNoSessions(t *testing.T, dump func() []string, id uuid.UUID) {
	t.Helper()
	for _, item := range dump() {
		if strings.HasSuffix(item, sessionKey(id)) {
			t.Fatalf("session hash %q exists, want none", item)
		}
	}
}

func newDumpService(t *testing.T) (*Service, func() []string) {
	t.Helper()
	client, dump := redistest.NewWithDump(t)
	return NewService(dbtest.New(t), client), dump
}

func TestRequestDeletionMarksUserAndRevokesAllSessions(t *testing.T) {
	s := newTestService(t)
	reg := registerUser(t, s, testEmail)
	other, err := s.Login(context.Background(), testEmail, testPassword)
	if err != nil {
		t.Fatal(err)
	}

	var hidden []uuid.UUID
	scheduled, err := s.RequestDeletion(sessionCtx(reg), testPassword, func(ctx context.Context, tx bun.Tx, id uuid.UUID) error {
		hidden = append(hidden, id)
		assertRowLocked(t, s, id)
		// tx 是同一個交易：看得到還沒提交的刪除欄位。
		u, err := s.store.withTx(tx).getUserByID(ctx, id)
		if err != nil {
			return err
		}
		if u.DeletionScheduledAt == nil {
			t.Error("hide: deletion_scheduled_at not visible in the transaction")
		}
		// 提交之前不能撤銷 session。
		if _, err := s.Authenticate(context.Background(), reg.Token); err != nil {
			t.Errorf("session revoked before commit: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RequestDeletion() error = %v", err)
	}
	if !slices.Equal(hidden, []uuid.UUID{reg.User.ID}) {
		t.Fatalf("hide called with %v, want once with %v", hidden, reg.User.ID)
	}
	u := reload(t, s, reg.User.ID)
	if u.DeletionRequestedAt == nil || u.DeletionScheduledAt == nil {
		t.Fatalf("deletion columns = %v, %v; want both set", u.DeletionRequestedAt, u.DeletionScheduledAt)
	}
	if d := u.DeletionScheduledAt.Sub(*u.DeletionRequestedAt); d != 14*24*time.Hour {
		t.Fatalf("scheduled - requested = %v, want 14 days", d)
	}
	if !scheduled.Equal(*u.DeletionScheduledAt) {
		t.Fatalf("returned %v, want %v", scheduled, *u.DeletionScheduledAt)
	}
	for _, token := range []string{reg.Token, other.Token} {
		if _, err := s.Authenticate(context.Background(), token); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("Authenticate() after RequestDeletion error = %v, want ErrUnauthenticated", err)
		}
	}
}

func assertNotPending(t *testing.T, s *Service, id uuid.UUID) {
	t.Helper()
	u := reload(t, s, id)
	if u.DeletionRequestedAt != nil || u.DeletionScheduledAt != nil {
		t.Fatalf("deletion columns = %v, %v; want nil", u.DeletionRequestedAt, u.DeletionScheduledAt)
	}
}

func assertSessionValid(t *testing.T, s *Service, token string) {
	t.Helper()
	if _, err := s.Authenticate(context.Background(), token); err != nil {
		t.Fatalf("Authenticate() error = %v, want session to still be valid", err)
	}
}

func TestRequestDeletionWithWrongPasswordChangesNothing(t *testing.T) {
	s := newTestService(t)
	reg := registerUser(t, s, testEmail)

	_, err := s.RequestDeletion(sessionCtx(reg), "wrong-horse", func(context.Context, bun.Tx, uuid.UUID) error {
		t.Error("hide called for wrong password")
		return nil
	})
	if !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("RequestDeletion() error = %v, want ErrInvalidPassword", err)
	}
	assertNotPending(t, s, reg.User.ID)
	assertSessionValid(t, s, reg.Token)
}

func TestRequestDeletionSharesAttemptLimitWithLogin(t *testing.T) {
	s := newTestService(t)
	reg := registerUser(t, s, testEmail)

	for i := range 5 {
		if _, err := s.RequestDeletion(sessionCtx(reg), "wrong-horse", noop); !errors.Is(err, ErrInvalidPassword) {
			t.Fatalf("failure %d error = %v, want ErrInvalidPassword", i+1, err)
		}
	}
	if _, err := s.RequestDeletion(sessionCtx(reg), testPassword, noop); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("6th RequestDeletion() error = %v, want ErrTooManyAttempts", err)
	}
	if _, err := s.Login(context.Background(), testEmail, testPassword); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("Login() error = %v, want ErrTooManyAttempts (shared counter)", err)
	}
	assertNotPending(t, s, reg.User.ID)
}

func TestRequestDeletionClearsFailureCounterOnCorrectPassword(t *testing.T) {
	s := newTestService(t)
	reg := registerUser(t, s, testEmail)

	_, _ = s.RequestDeletion(sessionCtx(reg), "wrong-horse", noop)
	if _, err := s.RequestDeletion(sessionCtx(reg), testPassword, noop); err != nil {
		t.Fatal(err)
	}
	if _, err := s.cache.redis.Get(context.Background(), loginFailKey(testEmail)); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("failure counter: err = %v, want ErrNil", err)
	}
}

func TestRequestDeletionAgainKeepsOriginalTimes(t *testing.T) {
	s := newTestService(t)
	reg := registerUser(t, s, testEmail)
	if _, err := s.RequestDeletion(sessionCtx(reg), testPassword, noop); err != nil {
		t.Fatal(err)
	}
	first := reload(t, s, reg.User.ID)

	scheduled, err := s.RequestDeletion(sessionCtx(reg), testPassword, noop)
	if err != nil {
		t.Fatalf("second RequestDeletion() error = %v", err)
	}
	second := reload(t, s, reg.User.ID)
	if !second.DeletionRequestedAt.Equal(*first.DeletionRequestedAt) ||
		!second.DeletionScheduledAt.Equal(*first.DeletionScheduledAt) ||
		!scheduled.Equal(*first.DeletionScheduledAt) {
		t.Fatalf("times changed: %v/%v -> %v/%v (returned %v)", first.DeletionRequestedAt, first.DeletionScheduledAt,
			second.DeletionRequestedAt, second.DeletionScheduledAt, scheduled)
	}
}

func TestRequestDeletionRollsBackWhenHideFails(t *testing.T) {
	s := newTestService(t)
	reg := registerUser(t, s, testEmail)
	boom := errors.New("boom")

	_, err := s.RequestDeletion(sessionCtx(reg), testPassword, func(context.Context, bun.Tx, uuid.UUID) error { return boom })
	if err != boom {
		t.Fatalf("RequestDeletion() error = %v, want the hide error unchanged", err)
	}
	assertNotPending(t, s, reg.User.ID)
	assertSessionValid(t, s, reg.Token)
}

func TestRequestDeletionWithoutSessionIsUnauthenticated(t *testing.T) {
	s := newTestService(t)
	if _, err := s.RequestDeletion(context.Background(), testPassword, noop); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("RequestDeletion() error = %v, want ErrUnauthenticated", err)
	}
}

func TestLoginToPendingDeletionAccount(t *testing.T) {
	s, dump := newDumpService(t)
	ctx := context.Background()
	reg := registerUser(t, s, testEmail)
	scheduled, err := s.RequestDeletion(sessionCtx(reg), testPassword, noop)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = s.Login(ctx, testEmail, "wrong-horse")

	res, err := s.Login(ctx, testEmail, testPassword)
	if res != nil {
		t.Fatalf("Login() = %+v, %v; want no result", res, err)
	}
	gotScheduled, token := pendingDeletion(t, err)
	if !gotScheduled.Equal(scheduled) {
		t.Fatalf("deletionScheduledAt = %v, want %v", gotScheduled, scheduled)
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("Error() = %q, want no token", err.Error())
	}
	assertNoSessions(t, dump, reg.User.ID)
	if _, err := s.cache.redis.Get(ctx, loginFailKey(testEmail)); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("failure counter: err = %v, want ErrNil", err)
	}
}

func TestLoginToPendingDeletionAccountWithWrongPassword(t *testing.T) {
	s := newTestService(t)
	reg := registerUser(t, s, testEmail)
	setPending(t, s, reg.User.ID, time.Now().Add(time.Hour))

	if _, err := s.Login(context.Background(), testEmail, "wrong-horse"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login() error = %v, want ErrInvalidCredentials", err)
	}
}

func TestCancelDeletionRestoresAccount(t *testing.T) {
	s := newTestService(t)
	reg := registerUser(t, s, testEmail)
	if _, err := s.RequestDeletion(sessionCtx(reg), testPassword, noop); err != nil {
		t.Fatal(err)
	}
	token := cancelTokenFromLogin(t, s, testEmail)

	var unhidden []uuid.UUID
	res, err := s.CancelDeletion(context.Background(), token, func(ctx context.Context, tx bun.Tx, id uuid.UUID) error {
		unhidden = append(unhidden, id)
		assertRowLocked(t, s, id)
		u, err := s.store.withTx(tx).getUserByID(ctx, id)
		if err != nil {
			return err
		}
		if u.DeletionScheduledAt != nil {
			t.Error("unhide: cleared column not visible in the transaction")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("CancelDeletion() error = %v", err)
	}
	if !slices.Equal(unhidden, []uuid.UUID{reg.User.ID}) {
		t.Fatalf("unhide called with %v, want once with %v", unhidden, reg.User.ID)
	}
	if res.User.ID != reg.User.ID || res.User.DeletionScheduledAt != nil || res.User.DeletionRequestedAt != nil {
		t.Fatalf("result user = %+v, want restored user", res.User)
	}
	assertSessionValid(t, s, res.Token)
	assertNotPending(t, s, reg.User.ID)

	if _, err := s.CancelDeletion(context.Background(), token, noop); !errors.Is(err, ErrInvalidCancelToken) {
		t.Fatalf("second CancelDeletion() error = %v, want ErrInvalidCancelToken", err)
	}
}

func TestCancelTokenExpiresAfterTenMinutes(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	reg := registerUser(t, s, testEmail)
	setPending(t, s, reg.User.ID, time.Now().Add(time.Hour))
	token := cancelTokenFromLogin(t, s, testEmail)

	sum := sha256.Sum256([]byte(token))
	key := "deletion_cancel:" + hex.EncodeToString(sum[:])
	ttl, err := s.cache.redis.TTL(ctx, key)
	if err != nil || ttl <= 9*time.Minute || ttl > 10*time.Minute {
		t.Fatalf("TTL = %v, %v; want about 10m", ttl, err)
	}
	if err := s.cache.redis.Expire(ctx, key, time.Second); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)

	if _, err := s.CancelDeletion(ctx, token, noop); !errors.Is(err, ErrInvalidCancelToken) {
		t.Fatalf("CancelDeletion() error = %v, want ErrInvalidCancelToken", err)
	}
}

func TestCancelDeletionConcurrentlyWithSameToken(t *testing.T) {
	s := newTestService(t)
	reg := registerUser(t, s, testEmail)
	setPending(t, s, reg.User.ID, time.Now().Add(time.Hour))
	token := cancelTokenFromLogin(t, s, testEmail)

	start := make(chan struct{})
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			<-start
			_, errs[i] = s.CancelDeletion(context.Background(), token, noop)
		})
	}
	close(start)
	wg.Wait()

	succeeded, rejected := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrInvalidCancelToken):
			rejected++
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("errors = %v, want exactly one success and one ErrInvalidCancelToken", errs)
	}
}

func TestCancelDeletionWhenAlreadyCancelled(t *testing.T) {
	s := newTestService(t)
	reg := registerUser(t, s, testEmail)
	setPending(t, s, reg.User.ID, time.Now().Add(time.Hour))
	first := cancelTokenFromLogin(t, s, testEmail)
	second := cancelTokenFromLogin(t, s, testEmail)
	if _, err := s.CancelDeletion(context.Background(), first, noop); err != nil {
		t.Fatal(err)
	}

	res, err := s.CancelDeletion(context.Background(), second, noop)
	if err != nil {
		t.Fatalf("CancelDeletion() with second token error = %v", err)
	}
	assertSessionValid(t, s, res.Token)
}

func TestCancelDeletionAfterPurge(t *testing.T) {
	s, dump := newDumpService(t)
	ctx := context.Background()
	reg := registerUser(t, s, testEmail)
	if err := s.revokeAllSessions(ctx, reg.User.ID); err != nil {
		t.Fatal(err)
	}
	setPending(t, s, reg.User.ID, time.Now().Add(-time.Hour))
	token := cancelTokenFromLogin(t, s, testEmail)
	if purged, err := s.PurgeIfDue(ctx, reg.User.ID, time.Now(), noData); err != nil || !purged {
		t.Fatalf("PurgeIfDue() = %v, %v; want true", purged, err)
	}

	_, err := s.CancelDeletion(ctx, token, func(context.Context, bun.Tx, uuid.UUID) error {
		t.Error("unhide called for deleted user")
		return nil
	})
	if !errors.Is(err, ErrInvalidCancelToken) {
		t.Fatalf("CancelDeletion() error = %v, want ErrInvalidCancelToken", err)
	}
	assertNoSessions(t, dump, reg.User.ID)
}

func TestCancelDeletionRollsBackWhenUnhideFails(t *testing.T) {
	s, dump := newDumpService(t)
	ctx := context.Background()
	reg := registerUser(t, s, testEmail)
	if _, err := s.RequestDeletion(sessionCtx(reg), testPassword, noop); err != nil {
		t.Fatal(err)
	}
	token := cancelTokenFromLogin(t, s, testEmail)
	boom := errors.New("boom")

	_, err := s.CancelDeletion(ctx, token, func(context.Context, bun.Tx, uuid.UUID) error { return boom })
	if err != boom {
		t.Fatalf("CancelDeletion() error = %v, want the unhide error unchanged", err)
	}
	if reload(t, s, reg.User.ID).DeletionScheduledAt == nil {
		t.Fatal("deletion_scheduled_at cleared despite rollback")
	}
	assertNoSessions(t, dump, reg.User.ID)
}

func TestRedisStoresOnlyCancelTokenHash(t *testing.T) {
	s, dump := newDumpService(t)
	reg := registerUser(t, s, testEmail)
	setPending(t, s, reg.User.ID, time.Now().Add(time.Hour))
	token := cancelTokenFromLogin(t, s, testEmail)

	found := false
	for _, item := range dump() {
		if strings.Contains(item, token) {
			t.Fatalf("raw cancel token found in Redis: %q", item)
		}
		found = found || strings.Contains(item, "deletion_cancel:")
	}
	if !found {
		t.Fatal("no deletion_cancel: key in Redis")
	}
}

func TestInvalidCancelTokenError(t *testing.T) {
	s := newTestService(t)
	_, err := s.CancelDeletion(context.Background(), "nope", noop)
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "INVALID_CANCEL_TOKEN" || appErr.Status != 401 {
		t.Fatalf("CancelDeletion() error = %v, want INVALID_CANCEL_TOKEN 401", err)
	}
}

func TestUsersDueForDeletionPagesDueUsersByID(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	var ids []uuid.UUID
	// 依序是：剛好到期、很早到期、稍早到期、未到期、不是刪除中。
	for i, offset := range []time.Duration{0, -2 * time.Hour, -time.Hour, time.Microsecond} {
		reg := registerUser(t, s, fmt.Sprintf("user%d@example.com", i))
		setPending(t, s, reg.User.ID, now.Add(offset))
		ids = append(ids, reg.User.ID)
	}
	registerUser(t, s, "normal@example.com")
	due := slices.Clone(ids[:3])
	slices.SortFunc(due, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })

	for _, tt := range []struct {
		name  string
		after uuid.UUID
		limit int
		want  []uuid.UUID
	}{
		{"first page", uuid.Nil, 10, due},
		{"limit", uuid.Nil, 2, due[:2]},
		{"after cursor", due[0], 10, due[1:]},
		{"after last", due[2], 10, nil},
	} {
		got, err := s.UsersDueForDeletion(ctx, now, tt.after, tt.limit)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: UsersDueForDeletion() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestUsersDueForDeletionRejectsNonPositiveLimit(t *testing.T) {
	s := newTestService(t)
	reg := registerUser(t, s, testEmail)
	setPending(t, s, reg.User.ID, time.Now().Add(-time.Hour))

	for _, limit := range []int{0, -1} {
		if got, err := s.UsersDueForDeletion(context.Background(), time.Now(), uuid.Nil, limit); err == nil || got != nil {
			t.Errorf("UsersDueForDeletion(limit %d) = %v, %v; want an error", limit, got, err)
		}
	}
}

func TestPurgeIfDueDeletesDueUser(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	reg := registerUser(t, s, testEmail)
	now := time.Now().UTC().Truncate(time.Microsecond)
	setPending(t, s, reg.User.ID, now)

	calls := 0
	purged, err := s.PurgeIfDue(ctx, reg.User.ID, now, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		calls++
		assertRowLocked(t, s, reg.User.ID)
		// tx 是同一個交易，使用者那一列此時還在。
		_, err := st.getUserByID(ctx, reg.User.ID)
		assertSessionValid(t, s, reg.Token)
		return err
	})
	if err != nil || !purged || calls != 1 {
		t.Fatalf("PurgeIfDue() = %v, %v (calls %d); want true, nil, 1", purged, err, calls)
	}
	if _, err := s.store.getUserByID(ctx, reg.User.ID); !errors.Is(err, errUserNotFound) {
		t.Fatalf("getUserByID() error = %v, want errUserNotFound", err)
	}
	if _, err := s.Authenticate(ctx, reg.Token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("Authenticate() error = %v, want ErrUnauthenticated", err)
	}
}

func TestPurgeIfDueSkips(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	notDue := registerUser(t, s, "notdue@example.com")
	setPending(t, s, notDue.User.ID, now.Add(time.Microsecond))
	normal := registerUser(t, s, "normal@example.com")

	for name, id := range map[string]uuid.UUID{"not due": notDue.User.ID, "not pending": normal.User.ID, "missing": uuid.New()} {
		purged, err := s.PurgeIfDue(ctx, id, now, func(context.Context, bun.Tx) error {
			t.Errorf("%s: deleteData called", name)
			return nil
		})
		if err != nil || purged {
			t.Errorf("%s: PurgeIfDue() = %v, %v; want false, nil", name, purged, err)
		}
	}
	reload(t, s, notDue.User.ID)
	reload(t, s, normal.User.ID)
	assertSessionValid(t, s, normal.Token)
}

func TestPurgeIfDueRollsBackWhenDeleteDataFails(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	reg := registerUser(t, s, testEmail)
	setPending(t, s, reg.User.ID, time.Now().Add(-time.Hour))
	boom := errors.New("boom")

	purged, err := s.PurgeIfDue(ctx, reg.User.ID, time.Now(), func(context.Context, bun.Tx) error { return boom })
	if err != boom || purged {
		t.Fatalf("PurgeIfDue() = %v, %v; want false and the deleteData error unchanged", purged, err)
	}
	reload(t, s, reg.User.ID)
	assertSessionValid(t, s, reg.Token)
}

func TestPurgeConcurrentWithCancel(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()

	for i := range 20 {
		email := fmt.Sprintf("race%d@example.com", i)
		reg := registerUser(t, s, email)
		setPending(t, s, reg.User.ID, time.Now().Add(-time.Hour))
		token := cancelTokenFromLogin(t, s, email)

		start := make(chan struct{})
		var purged bool
		var purgeErr, cancelErr error
		var res *AuthResult
		var wg sync.WaitGroup
		wg.Go(func() {
			<-start
			purged, purgeErr = s.PurgeIfDue(ctx, reg.User.ID, time.Now(), noData)
		})
		wg.Go(func() {
			<-start
			res, cancelErr = s.CancelDeletion(ctx, token, noop)
		})
		close(start)
		wg.Wait()

		if purgeErr != nil {
			t.Fatalf("run %d: PurgeIfDue() error = %v", i, purgeErr)
		}
		_, getErr := s.store.getUserByID(ctx, reg.User.ID)
		switch {
		case !purged && cancelErr == nil && getErr == nil:
			assertNotPending(t, s, reg.User.ID)
			assertSessionValid(t, s, res.Token)
		case purged && errors.Is(cancelErr, ErrInvalidCancelToken) && errors.Is(getErr, errUserNotFound):
		default:
			t.Fatalf("run %d: purged = %v, cancel error = %v, get error = %v", i, purged, cancelErr, getErr)
		}
	}
}

// cancelOnCommit 在交易提交完成的當下取消 context，模擬 App 在這時斷線。
type cancelOnCommit struct{ cancel context.CancelFunc }

func (h cancelOnCommit) BeforeQuery(ctx context.Context, _ *bun.QueryEvent) context.Context {
	return ctx
}

func (h cancelOnCommit) AfterQuery(_ context.Context, e *bun.QueryEvent) {
	if e.Query == "COMMIT" {
		h.cancel()
	}
}

func TestSessionsAreRevokedEvenIfRequestIsCancelledAfterCommit(t *testing.T) {
	for _, name := range []string{"request", "purge"} {
		t.Run(name, func(t *testing.T) {
			d := dbtest.New(t)
			s := NewService(d, redistest.New(t))
			reg := registerUser(t, s, testEmail)
			// request 用從未申請過刪除的帳號，才會走到寫入刪除欄位。
			if name == "purge" {
				setPending(t, s, reg.User.ID, time.Now().Add(-time.Hour))
			}
			ctx, cancel := context.WithCancel(sessionCtx(reg))
			defer cancel()
			d.Bun().AddQueryHook(cancelOnCommit{cancel})

			var err error
			if name == "request" {
				_, err = s.RequestDeletion(ctx, testPassword, noop)
			} else {
				_, err = s.PurgeIfDue(ctx, reg.User.ID, time.Now(), noData)
			}
			if ctx.Err() == nil {
				t.Fatal("context not cancelled: COMMIT hook did not fire")
			}
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			if _, err := s.Authenticate(context.Background(), reg.Token); !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("Authenticate() error = %v, want ErrUnauthenticated", err)
			}
		})
	}
}

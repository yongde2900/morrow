package redis_test

import (
	"cmp"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/yongde2900/morrow/server/internal/platform/redis"
	"github.com/yongde2900/morrow/server/internal/platform/redis/redistest"
)

func TestOpenFailsWhenUnreachable(t *testing.T) {
	if _, err := redis.Open(context.Background(), "redis://localhost:1/0"); err == nil {
		t.Fatal("Open() error = nil, want error for unreachable Redis")
	}
}

func TestGetExReturnsValueAndResetsTTL(t *testing.T) {
	c := redistest.New(t)
	ctx := context.Background()

	if err := c.Set(ctx, "k", "v", 10*time.Second); err != nil {
		t.Fatal(err)
	}
	got, err := c.GetEx(ctx, "k", time.Hour)
	if err != nil || got != "v" {
		t.Fatalf("GetEx() = %q, %v; want v, nil", got, err)
	}
	ttl, err := c.TTL(ctx, "k")
	if err != nil {
		t.Fatal(err)
	}
	if ttl <= 10*time.Second {
		t.Fatalf("TTL after GetEx = %v, want about 1h", ttl)
	}
}

func TestMissingKeyIsErrNil(t *testing.T) {
	c := redistest.New(t)
	ctx := context.Background()

	if _, err := c.Get(ctx, "missing"); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("Get() error = %v, want ErrNil", err)
	}
	if _, err := c.GetEx(ctx, "missing", time.Minute); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("GetEx() error = %v, want ErrNil", err)
	}
}

func TestIncrExpireAndDel(t *testing.T) {
	c := redistest.New(t)
	ctx := context.Background()

	for want := int64(1); want <= 2; want++ {
		got, err := c.Incr(ctx, "n")
		if err != nil || got != want {
			t.Fatalf("Incr() = %d, %v; want %d", got, err, want)
		}
	}
	if err := c.Expire(ctx, "n", time.Minute); err != nil {
		t.Fatal(err)
	}
	if ttl, _ := c.TTL(ctx, "n"); ttl <= 0 || ttl > time.Minute {
		t.Fatalf("TTL after Expire = %v, want (0, 1m]", ttl)
	}
	if err := c.Del(ctx, "n"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get(ctx, "n"); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("Get() after Del error = %v, want ErrNil", err)
	}
}

func TestPrefixesIsolateClients(t *testing.T) {
	a := redistest.New(t)
	b := redistest.New(t)
	ctx := context.Background()

	if err := a.Set(ctx, "shared", "from-a", time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Get(ctx, "shared"); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("b.Get() error = %v, want ErrNil: keys must not leak across prefixes", err)
	}
}

func TestDeleteByPrefixRemovesOnlyOwnKeys(t *testing.T) {
	a := redistest.New(t)
	b := redistest.New(t)
	ctx := context.Background()

	for _, k := range []string{"x", "y"} {
		if err := a.Set(ctx, k, "1", time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.Set(ctx, "x", "1", time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteByPrefix(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Get(ctx, "x"); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("a.Get(x) error = %v, want ErrNil", err)
	}
	if v, err := b.Get(ctx, "x"); err != nil || v != "1" {
		t.Fatalf("b.Get(x) = %q, %v; want 1, nil", v, err)
	}
}

func TestDeleteByPrefixRefusesEmptyPrefix(t *testing.T) {
	url := cmp.Or(os.Getenv("TEST_REDIS_URL"), "redis://localhost:6379/0")
	c, err := redis.Open(context.Background(), url)
	if err != nil {
		t.Fatalf("Open() error = %v（請先執行 make db-up）", err)
	}
	defer c.Close()
	if err := c.DeleteByPrefix(context.Background()); err == nil {
		t.Fatal("DeleteByPrefix() with empty prefix error = nil, want refusal")
	}
}

func TestIncrWithTTLSetsTTLOnlyWhenMissing(t *testing.T) {
	c := redistest.New(t)
	ctx := context.Background()

	if n, err := c.IncrWithTTL(ctx, "f", time.Minute); err != nil || n != 1 {
		t.Fatalf("first IncrWithTTL() = %d, %v; want 1", n, err)
	}
	if err := c.Expire(ctx, "f", 10*time.Second); err != nil {
		t.Fatal(err)
	}
	if n, err := c.IncrWithTTL(ctx, "f", time.Minute); err != nil || n != 2 {
		t.Fatalf("second IncrWithTTL() = %d, %v; want 2", n, err)
	}
	ttl, err := c.TTL(ctx, "f")
	if err != nil {
		t.Fatal(err)
	}
	if ttl <= 0 || ttl > 10*time.Second {
		t.Fatalf("TTL = %v, want the existing (0, 10s] kept", ttl)
	}
}

func TestIncrWithTTLRepairsKeyWithoutTTL(t *testing.T) {
	c := redistest.New(t)
	ctx := context.Background()

	if _, err := c.Incr(ctx, "g"); err != nil {
		t.Fatal(err)
	}
	if n, err := c.IncrWithTTL(ctx, "g", time.Minute); err != nil || n != 2 {
		t.Fatalf("IncrWithTTL() = %d, %v; want 2", n, err)
	}
	ttl, err := c.TTL(ctx, "g")
	if err != nil {
		t.Fatal(err)
	}
	if ttl <= 0 || ttl > time.Minute {
		t.Fatalf("TTL = %v, want (0, 1m]", ttl)
	}
}

func TestHGetExReturnsValueAndResetsOnlyThatFieldTTL(t *testing.T) {
	c := redistest.New(t)
	ctx := context.Background()

	for _, field := range []string{"a", "b"} {
		if err := c.HSetEx(ctx, "h", field, "v-"+field, 10*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	got, err := c.HGetEx(ctx, "h", "a", time.Hour)
	if err != nil || got != "v-a" {
		t.Fatalf("HGetEx() = %q, %v; want v-a, nil", got, err)
	}
	if ttl, err := c.HTTL(ctx, "h", "a"); err != nil || ttl <= 10*time.Second || ttl > time.Hour {
		t.Fatalf("HTTL(a) = %v, %v; want about 1h", ttl, err)
	}
	if ttl, err := c.HTTL(ctx, "h", "b"); err != nil || ttl <= 0 || ttl > 10*time.Second {
		t.Fatalf("HTTL(b) = %v, %v; want (0, 10s] untouched", ttl, err)
	}
}

func TestHDelRemovesOnlyThatField(t *testing.T) {
	c := redistest.New(t)
	ctx := context.Background()

	for _, field := range []string{"a", "b"} {
		if err := c.HSetEx(ctx, "h", field, "v", time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.HDel(ctx, "h", "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.HGetEx(ctx, "h", "a", time.Minute); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("HGetEx(a) after HDel error = %v, want ErrNil", err)
	}
	if v, err := c.HGetEx(ctx, "h", "b", time.Minute); err != nil || v != "v" {
		t.Fatalf("HGetEx(b) = %q, %v; want v, nil", v, err)
	}
}

func TestMissingFieldIsErrNil(t *testing.T) {
	c := redistest.New(t)
	ctx := context.Background()

	if _, err := c.HGetEx(ctx, "missing", "f", time.Minute); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("HGetEx() error = %v, want ErrNil", err)
	}
	if _, err := c.HTTL(ctx, "missing", "f"); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("HTTL() error = %v, want ErrNil", err)
	}
}

// HGETEX 的回覆裡，空字串和不存在的 field 分不出來，所以不讓空字串寫進去。
func TestHSetExRejectsEmptyValue(t *testing.T) {
	c := redistest.New(t)

	if err := c.HSetEx(context.Background(), "h", "f", "", time.Minute); err == nil {
		t.Fatal("HSetEx() with empty value error = nil, want error")
	}
}

func TestHashFieldExpires(t *testing.T) {
	c := redistest.New(t)
	ctx := context.Background()

	if err := c.HSetEx(ctx, "h", "f", "v", time.Second); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	if _, err := c.HTTL(ctx, "h", "f"); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("HTTL() after expiry error = %v, want ErrNil", err)
	}
	if _, err := c.HGetEx(ctx, "h", "f", time.Minute); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("HGetEx() after expiry error = %v, want ErrNil", err)
	}
}

func TestGetDelReturnsValueOnce(t *testing.T) {
	c := redistest.New(t)
	ctx := context.Background()

	if err := c.Set(ctx, "k", "v", time.Minute); err != nil {
		t.Fatal(err)
	}
	if v, err := c.GetDel(ctx, "k"); err != nil || v != "v" {
		t.Fatalf("GetDel() = %q, %v; want v, nil", v, err)
	}
	if _, err := c.GetDel(ctx, "k"); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("second GetDel() error = %v, want ErrNil", err)
	}
}

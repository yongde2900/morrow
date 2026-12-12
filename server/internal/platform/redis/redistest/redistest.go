// Package redistest 提供測試用的 Redis 客戶端：每個測試有自己的 key 前綴，測試結束時刪除。
package redistest

import (
	"cmp"
	"context"
	"crypto/rand"
	"os"
	"strings"
	"testing"

	goredis "github.com/redis/go-redis/v9"

	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

const defaultURL = "redis://localhost:6379/0"

// New 回傳一個前綴為 test:<隨機字串>: 的客戶端，測試結束時刪除這個前綴底下的所有 key。
func New(t *testing.T) *redis.Client {
	t.Helper()
	c, _ := open(t)
	return c
}

// NewWithDump 和 New 相同，另外回傳一個函式，列出這個前綴底下所有的 key，以及 Hash 的 field、value
// 和字串的 value。給「Redis 裡沒有機密原文」的測試使用。
func NewWithDump(t *testing.T) (*redis.Client, func() []string) {
	t.Helper()
	c, prefix := open(t)
	opts, err := goredis.ParseURL(redisURL())
	if err != nil {
		t.Fatalf("redistest: %v", err)
	}
	raw := goredis.NewClient(opts)
	t.Cleanup(func() { _ = raw.Close() })

	return c, func() []string {
		t.Helper()
		ctx := context.Background()
		var out []string
		iter := raw.Scan(ctx, 0, prefix+"*", 100).Iterator()
		for iter.Next(ctx) {
			key := iter.Val()
			out = append(out, key)
			kind, err := raw.Type(ctx, key).Result()
			if err != nil {
				t.Fatalf("redistest: type %s: %v", key, err)
			}
			switch kind {
			case "hash":
				fields, err := raw.HGetAll(ctx, key).Result()
				if err != nil {
					t.Fatalf("redistest: hgetall %s: %v", key, err)
				}
				for field, value := range fields {
					out = append(out, field, value)
				}
			case "string":
				value, err := raw.Get(ctx, key).Result()
				if err != nil {
					t.Fatalf("redistest: get %s: %v", key, err)
				}
				out = append(out, value)
			default:
				t.Fatalf("redistest: unexpected type %s for %s", kind, key)
			}
		}
		if err := iter.Err(); err != nil {
			t.Fatalf("redistest: scan: %v", err)
		}
		return out
	}
}

func redisURL() string {
	return cmp.Or(os.Getenv("TEST_REDIS_URL"), defaultURL)
}

func open(t *testing.T) (*redis.Client, string) {
	t.Helper()
	url := redisURL()
	prefix := "test:" + strings.ToLower(rand.Text()[:12]) + ":"

	c, err := redis.OpenWithPrefix(context.Background(), url, prefix)
	if err != nil {
		t.Fatalf("redistest: 連不上測試用 Redis（%v），請先執行 make db-up", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteByPrefix(context.Background()); err != nil {
			t.Errorf("redistest: 清除 %s: %v", prefix, err)
		}
		_ = c.Close()
	})
	return c, prefix
}

// Package redistest 提供測試用的 Redis 客戶端：每個測試有自己的 key 前綴，測試結束時刪除。
package redistest

import (
	"cmp"
	"context"
	"crypto/rand"
	"os"
	"strings"
	"testing"

	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

const defaultURL = "redis://localhost:6379/0"

// New 回傳一個前綴為 test:<隨機字串>: 的客戶端，測試結束時刪除這個前綴底下的所有 key。
func New(t *testing.T) *redis.Client {
	t.Helper()
	url := cmp.Or(os.Getenv("TEST_REDIS_URL"), defaultURL)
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
	return c
}

// Package redis 包裝 go-redis：每個 key 自動加上前綴。正式環境前綴是空字串，測試用隨機前綴互相隔離。
package redis

import (
	"context"
	"errors"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// ErrNil 表示 key 或 Hash 的 field 不存在，用 errors.Is 判斷。
var ErrNil = goredis.Nil

// Client 只公開目前用到的操作；需要新操作時再加。
type Client struct {
	rdb    *goredis.Client
	prefix string
}

// Open 連線到 Redis，回傳前 ping 一次。
func Open(ctx context.Context, url string) (*Client, error) {
	return OpenWithPrefix(ctx, url, "")
}

// OpenWithPrefix 和 Open 相同，但所有 key 都會加上 prefix。給 redistest 使用。
func OpenWithPrefix(ctx context.Context, url, prefix string) (*Client, error) {
	opts, err := goredis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("redis: parse url: %w", err)
	}
	rdb := goredis.NewClient(opts)
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("redis: ping: %w", err)
	}
	return &Client{rdb: rdb, prefix: prefix}, nil
}

// Close 關閉連線。
func (c *Client) Close() error {
	return c.rdb.Close()
}

func (c *Client) key(k string) string {
	return c.prefix + k
}

// Set 寫入 key；ttl 為 0 表示不過期。
func (c *Client) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return c.rdb.Set(ctx, c.key(key), value, ttl).Err()
}

// Get 取得 key；不存在時回傳 ErrNil。
func (c *Client) Get(ctx context.Context, key string) (string, error) {
	return c.rdb.Get(ctx, c.key(key)).Result()
}

// GetEx 取得 key 並把過期時間重設為 ttl；不存在時回傳 ErrNil。
func (c *Client) GetEx(ctx context.Context, key string, ttl time.Duration) (string, error) {
	return c.rdb.GetEx(ctx, c.key(key), ttl).Result()
}

// GetDel 取得 key 並刪除；不存在時回傳 ErrNil。
func (c *Client) GetDel(ctx context.Context, key string) (string, error) {
	return c.rdb.GetDel(ctx, c.key(key)).Result()
}

// HSetEx 寫入 Hash 的一個 field，並把這個 field 的過期時間設為 ttl。
// value 不能是空字串：HGETEX 的回覆分不出空字串和不存在的 field。
func (c *Client) HSetEx(ctx context.Context, key, field, value string, ttl time.Duration) error {
	if value == "" {
		return errors.New("redis: empty hash value")
	}
	return c.rdb.HSetEXWithArgs(ctx, c.key(key), &goredis.HSetEXOptions{
		ExpirationType: goredis.HSetEXExpirationEX,
		ExpirationVal:  int64(ttl / time.Second),
	}, field, value).Err()
}

// HGetEx 取得 field 並把它的過期時間重設為 ttl；不存在時回傳 ErrNil。
func (c *Client) HGetEx(ctx context.Context, key, field string, ttl time.Duration) (string, error) {
	values, err := c.rdb.HGetEXWithArgs(ctx, c.key(key), &goredis.HGetEXOptions{
		ExpirationType: goredis.HGetEXExpirationEX,
		ExpirationVal:  int64(ttl / time.Second),
	}, field).Result()
	if err != nil {
		return "", err
	}
	if values[0] == "" {
		return "", ErrNil
	}
	return values[0], nil
}

// HDel 刪除 Hash 的 fields。
func (c *Client) HDel(ctx context.Context, key string, fields ...string) error {
	return c.rdb.HDel(ctx, c.key(key), fields...).Err()
}

// HTTL 回傳 field 剩下的存活時間，只給測試使用；不存在時回傳 ErrNil，沒有過期時間時回傳負值。
func (c *Client) HTTL(ctx context.Context, key, field string) (time.Duration, error) {
	seconds, err := c.rdb.HTTL(ctx, c.key(key), field).Result()
	if err != nil {
		return 0, err
	}
	// -2 表示 key 或 field 不存在。
	if seconds[0] == -2 {
		return 0, ErrNil
	}
	return time.Duration(seconds[0]) * time.Second, nil
}

// Del 刪除 keys。
func (c *Client) Del(ctx context.Context, keys ...string) error {
	full := make([]string, len(keys))
	for i, k := range keys {
		full[i] = c.key(k)
	}
	return c.rdb.Del(ctx, full...).Err()
}

// Incr 把 key 加 1 並回傳新的值；key 不存在時從 0 開始。
func (c *Client) Incr(ctx context.Context, key string) (int64, error) {
	return c.rdb.Incr(ctx, c.key(key)).Result()
}

// IncrWithTTL 把 key 加 1 並回傳新的值；key 還沒有過期時間時設為 ttl。
// 兩個指令在同一個 MULTI 裡執行，不會留下「加了 1 卻沒有過期時間」的 key。
func (c *Client) IncrWithTTL(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	var incr *goredis.IntCmd
	_, err := c.rdb.TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
		incr = pipe.Incr(ctx, c.key(key))
		pipe.ExpireNX(ctx, c.key(key), ttl)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return incr.Val(), nil
}

// Expire 設定 key 的過期時間。
func (c *Client) Expire(ctx context.Context, key string, ttl time.Duration) error {
	return c.rdb.Expire(ctx, c.key(key), ttl).Err()
}

// TTL 回傳 key 剩下的存活時間。
func (c *Client) TTL(ctx context.Context, key string) (time.Duration, error) {
	return c.rdb.TTL(ctx, c.key(key)).Result()
}

// DeleteByPrefix 刪除這個客戶端前綴底下的所有 key，只給測試清理使用；前綴是空字串時拒絕執行。
func (c *Client) DeleteByPrefix(ctx context.Context) error {
	if c.prefix == "" {
		return errors.New("redis: refusing to delete keys without a prefix")
	}
	var keys []string
	iter := c.rdb.Scan(ctx, 0, c.prefix+"*", 100).Iterator()
	for iter.Next(ctx) {
		keys = append(keys, iter.Val())
	}
	if err := iter.Err(); err != nil {
		return err
	}
	if len(keys) == 0 {
		return nil
	}
	return c.rdb.Del(ctx, keys...).Err()
}

# Email 帳號登入 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 依 `docs/superpowers/specs/2026-12-09-email-auth-design.md`，完成 email + 密碼的註冊／登入／登出、Redis session、API 認證，以及 App 的登入畫面。

**Architecture:** 後端新增 `auth` 領域（users 資料表、argon2id、Redis session、登入失敗計數）和 `platform/redis`；handler 用 strict middleware 依內嵌 OpenAPI 規格決定哪些 operation 需要 bearer token，錯誤統一轉成 Problem。App 用 Zustand + expo-secure-store 保存 token，`fetcher` 自動帶 token、非 2xx 丟 `ApiError`，Expo Router 的 `Stack.Protected` 切換登入前後的頁面。

**Tech Stack:** Go 1.27、bun、pgx、go-redis v9.24.1、golang.org/x/crypto v0.60.0（argon2）、google/uuid v1.6.0（UUIDv7）、oapi-codegen strict server、Redis 8.12.2、Expo SDK 58、expo-router、Zustand、expo-secure-store、Jest（jest-expo）+ React Native Testing Library

## Global Constraints

- 錯誤 `code` 與 HTTP status（逐字使用）：`INVALID_EMAIL` 422、`WEAK_PASSWORD` 422、`EMAIL_TAKEN` 409、`INVALID_CREDENTIALS` 401、`TOO_MANY_ATTEMPTS` 429、`UNAUTHENTICATED` 401、`BAD_REQUEST` 400、`INTERNAL` 500。
- 登入失敗時不區分 email 不存在或密碼錯誤，一律 `INVALID_CREDENTIALS`。
- email：去掉前後空白、轉小寫；需符合 `net/mail.ParseAddress` 且只有位址本身；最長 254。密碼長度 8–128 個字元（rune）。
- argon2id 參數：`time=1`、`memory=64*1024`（KiB）、`threads=4`、`keyLen=32`、`saltLen=16`；PHC 格式 `$argon2id$v=19$m=65536,t=1,p=4$<salt>$<hash>`（base64 無 padding）。
- session：token 為 32 bytes `crypto/rand`、base64url 無 padding；Redis key `session:<token 的 SHA-256 hex>`，value 為 user id，TTL 30 天，每次驗證重設。
- 登入失敗計數：Redis key `login_fail:<正規化後的 email>`，15 分鐘內達 5 次就回 `TOO_MANY_ATTEMPTS`；登入成功刪除。
- Redis：映像檔 `redis:8.12.2-alpine`；port `${MORROW_REDIS_PORT:-6379}:6379`；`REDIS_URL` / `TEST_REDIS_URL` 預設 `redis://localhost:6379/0`。
- 分層以根目錄 `CLAUDE.md` 為準：只有 `handler` import `api/gen`；`platform/` 不 import 領域；App 依 `app/` → `features/` → `ui/`、`api/`、`lib/`。
- App 的 token 只存在 `expo-secure-store`，不存 AsyncStorage 或 MMKV；畫面顯示的錯誤依 `code` 對應中文，不顯示後端的 `title`。
- App 套件一律用 `npx expo install` 安裝（挑選和 SDK 58 相容的版本）；台灣時間 2026-12-10 08:00 以前執行 pnpm / npx expo install 時加上環境變數 `npm_config_minimum_release_age=0`（使用者同意的暫時做法，不寫進設定檔）。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。
- 所有指令在這輪的 worktree 內執行：server 部分在 `.worktrees/email-auth`，App 部分在 `.worktrees/email-auth-app`；開始前資料庫要在執行（`make db-up`）。

---

## server 部分（Task 1–4）

### Task 1: Redis 基礎建設

**Files:**
- Modify: `compose.yaml`（新增 `redis` 服務）
- Modify: `Makefile`（Redis 變數、`db-up` 同時啟動 redis）
- Modify: `.env.example`
- Modify: `.github/workflows/ci.yml`（`server` job 一併啟動 redis）
- Modify: `CLAUDE.md`（`## 資料庫` 一節）
- Create: `server/internal/platform/redis/redis.go`
- Create: `server/internal/platform/redis/redistest/redistest.go`
- Test: `server/internal/platform/redis/redis_test.go`

**Interfaces:**
- Consumes: 無
- Produces:
  - `redis.Open(ctx context.Context, url string) (*redis.Client, error)`
  - `redis.OpenWithPrefix(ctx context.Context, url, prefix string) (*redis.Client, error)`
  - `redis.ErrNil`（key 不存在，用 `errors.Is` 判斷）
  - `(*Client)` 方法：`Set(ctx, key, value string, ttl time.Duration) error`、`Get(ctx, key string) (string, error)`、`GetEx(ctx, key string, ttl time.Duration) (string, error)`、`Del(ctx, keys ...string) error`、`Incr(ctx, key string) (int64, error)`、`Expire(ctx, key string, ttl time.Duration) error`、`TTL(ctx, key string) (time.Duration, error)`、`DeleteByPrefix(ctx) error`、`Close() error`
  - `redistest.New(t *testing.T) *redis.Client`
  - `make db-up` 同時啟動並等待 `db`、`redis`

- [ ] **Step 1: compose 新增 redis 服務**

在 `compose.yaml` 的 `services:` 底下、`db` 服務之後加入：

```yaml
  redis:
    image: redis:8.12.2-alpine
    ports:
      - "${MORROW_REDIS_PORT:-6379}:6379"
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 2s
      timeout: 3s
      retries: 30
```

- [ ] **Step 2: Makefile**

把這一行：

```makefile
export MORROW_DB_PORT DATABASE_URL TEST_DATABASE_URL
```

換成：

```makefile
REDIS_PORT := $(or $(MORROW_REDIS_PORT),6379)
REDIS_URL ?= redis://localhost:$(REDIS_PORT)/0
TEST_REDIS_URL ?= redis://localhost:$(REDIS_PORT)/0
export MORROW_DB_PORT DATABASE_URL TEST_DATABASE_URL MORROW_REDIS_PORT REDIS_URL TEST_REDIS_URL
```

把 `db-up` 和 `db-down` 兩個目標（含上面的 `##` 說明）換成：

```makefile
## 啟動本機 Postgres 和 Redis，等到可以連線才返回
db-up:
	docker compose up -d --wait db redis

## 停止本機 Postgres 和 Redis（保留資料）
db-down:
	docker compose down
```

- [ ] **Step 3: `.env.example`**

在 `# MORROW_DB_PORT=5433` 這一行後面加上：

```
# Redis 的 port 同理。
# MORROW_REDIS_PORT=6380
```

- [ ] **Step 4: CI**

在 `.github/workflows/ci.yml` 的 `server` job，把：

```yaml
      - name: 啟動 Postgres
        run: docker compose up -d --wait db
```

換成：

```yaml
      - name: 啟動 Postgres 和 Redis
        run: docker compose up -d --wait db redis
```

（保留下一行的 `working-directory: .`）

- [ ] **Step 5: CLAUDE.md**

在 `## 資料庫` 一節，把第一個項目：

```
- 本機資料庫：`make db-up` 啟動（Postgres 18 + PostGIS + pgvector），`make db-down` 停止。
```

換成：

```
- 本機資料庫：`make db-up` 啟動 Postgres 18（含 PostGIS、pgvector）和 Redis，`make db-down` 停止。
- Redis：程式用 `REDIS_URL`，測試用 `TEST_REDIS_URL`（預設都是 `redis://localhost:6379/0`），換 port 改 `MORROW_REDIS_PORT`。需要 Redis 的測試用 `redistest.New(t)`，每個測試有自己的 key 前綴，測完自動清掉。
```

- [ ] **Step 6: 啟動並加入依賴**

Run:
```bash
make db-up
docker compose ps --format '{{.Service}} {{.Health}}'
cd server && go get github.com/redis/go-redis/v9@v9.24.1
```
Expected: `db healthy`、`redis healthy`；`go.mod` 出現 `github.com/redis/go-redis/v9 v9.24.1`

- [ ] **Step 7: 寫失敗的測試 `server/internal/platform/redis/redis_test.go`**

```go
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
```

- [ ] **Step 8: 執行測試，確認失敗**

Run: `cd server && go test ./internal/platform/redis/...`
Expected: 編譯失敗（`redis` / `redistest` package 不存在）

- [ ] **Step 9: 實作 `server/internal/platform/redis/redis.go`**

```go
// Package redis 包裝 go-redis：每個 key 自動加上前綴。正式環境前綴是空字串，測試用隨機前綴互相隔離。
package redis

import (
	"context"
	"errors"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// ErrNil 表示 key 不存在，用 errors.Is 判斷。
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
```

- [ ] **Step 10: 實作 `server/internal/platform/redis/redistest/redistest.go`**

```go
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
```

- [ ] **Step 11: 執行測試，確認通過，且沒有殘留的 key**

Run:
```bash
cd server && go mod tidy && go vet ./... && go test -count=1 ./internal/platform/redis/...
cd .. && docker compose exec -T redis redis-cli --scan --pattern 'test:*' | wc -l
```
Expected: `ok  	github.com/yongde2900/morrow/server/internal/platform/redis`；殘留 key 數 `0`

- [ ] **Step 12: Commit**

```bash
git add compose.yaml Makefile .env.example .github/workflows/ci.yml CLAUDE.md server/go.mod server/go.sum server/internal/platform/redis
git commit -m "Add Redis to local infra with a prefixed client and test helper"
```

---

### Task 2: apperr 與 session

**Files:**
- Create: `server/internal/apperr/apperr.go`
- Test: `server/internal/apperr/apperr_test.go`
- Create: `server/internal/auth/model.go`
- Create: `server/internal/auth/service.go`
- Create: `server/internal/auth/service_session.go`
- Test: `server/internal/auth/service_session_test.go`

**Interfaces:**
- Consumes: `db.DB`（`platform/db`）、`redis.Client`、`redis.ErrNil`、`redistest.New`（Task 1）、`dbtest.New`
- Produces:
  - `apperr.Error{Code string; Status int; Title string}`、`apperr.New(code string, status int, title string) *apperr.Error`
  - `auth.ErrUnauthenticated`（以及 Task 3 會用到的其他錯誤變數，全部定義在 `model.go`）
  - `auth.NewService(d *db.DB, r *redis.Client) *auth.Service`
  - `(*Service).Authenticate(ctx, token string) (uuid.UUID, error)`
  - `(*Service).Logout(ctx) error`（從 ctx 取 session）
  - `auth.WithSession(ctx, userID uuid.UUID, token string) context.Context`
  - `auth.UserIDFrom(ctx) (uuid.UUID, bool)`
  - 未公開：`(*Service).createSession(ctx, userID uuid.UUID) (string, error)`、`sessionKey(token string) string`

- [ ] **Step 1: 加入依賴**

Run: `cd server && go get github.com/google/uuid@v1.6.0`

- [ ] **Step 2: 寫失敗的測試**

`server/internal/apperr/apperr_test.go`：

```go
package apperr_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/yongde2900/morrow/server/internal/apperr"
)

func TestErrorIsFoundThroughWrapping(t *testing.T) {
	want := apperr.New("EMAIL_TAKEN", 409, "這個 email 已經註冊過")
	err := fmt.Errorf("register: %w", want)

	var got *apperr.Error
	if !errors.As(err, &got) {
		t.Fatal("errors.As() = false, want true")
	}
	if got.Code != "EMAIL_TAKEN" || got.Status != 409 || got.Title != "這個 email 已經註冊過" {
		t.Fatalf("got %+v", got)
	}
	if !errors.Is(err, want) {
		t.Fatal("errors.Is() = false, want true")
	}
}

func TestErrorMessageIncludesCode(t *testing.T) {
	if got := apperr.New("X", 400, "標題").Error(); got != "X: 標題" {
		t.Fatalf("Error() = %q, want %q", got, "X: 標題")
	}
}
```

`server/internal/auth/service_session_test.go`：

```go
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
```

- [ ] **Step 3: 執行測試，確認失敗**

Run: `cd server && go test ./internal/apperr/... ./internal/auth/...`
Expected: 編譯失敗（`apperr`、`auth` package 不存在）

- [ ] **Step 4: 實作 `server/internal/apperr/apperr.go`**

```go
// Package apperr 定義領域回傳給 handler 的錯誤；handler 把它轉成 RFC 9457 Problem。
package apperr

// Error 是會回給 App 的錯誤：Code 給 App 判斷，Status 是 HTTP status，Title 是給人看的說明。
type Error struct {
	Code   string
	Status int
	Title  string
}

// New 建立一個 Error。領域通常把它宣告成 package 層級的變數，再用 errors.Is 比對。
func New(code string, status int, title string) *Error {
	return &Error{Code: code, Status: status, Title: title}
}

func (e *Error) Error() string {
	return e.Code + ": " + e.Title
}
```

- [ ] **Step 5: 實作 `server/internal/auth/model.go`**

```go
package auth

import (
	"net/http"

	"github.com/yongde2900/morrow/server/internal/apperr"
)

// 回給 App 的錯誤。
var (
	ErrInvalidEmail       = apperr.New("INVALID_EMAIL", http.StatusUnprocessableEntity, "email 格式不正確")
	ErrWeakPassword       = apperr.New("WEAK_PASSWORD", http.StatusUnprocessableEntity, "密碼長度需要 8 到 128 個字元")
	ErrEmailTaken         = apperr.New("EMAIL_TAKEN", http.StatusConflict, "這個 email 已經註冊過")
	ErrInvalidCredentials = apperr.New("INVALID_CREDENTIALS", http.StatusUnauthorized, "email 或密碼不正確")
	ErrTooManyAttempts    = apperr.New("TOO_MANY_ATTEMPTS", http.StatusTooManyRequests, "登入失敗次數過多，請稍後再試")
	ErrUnauthenticated    = apperr.New("UNAUTHENTICATED", http.StatusUnauthorized, "請先登入")
)
```

- [ ] **Step 6: 實作 `server/internal/auth/service.go`**

```go
// Package auth 負責使用者帳號、登入和 session。
package auth

import (
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

// Service 是 auth 領域對外的入口。
type Service struct {
	db    *db.DB
	redis *redis.Client
}

// NewService 建立 auth.Service。
func NewService(d *db.DB, r *redis.Client) *Service {
	return &Service{db: d, redis: r}
}
```

- [ ] **Step 7: 實作 `server/internal/auth/service_session.go`**

```go
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

// sessionTTL 是 session 沒有使用多久就失效；每次驗證成功都會重新計算。
const sessionTTL = 30 * 24 * time.Hour

type sessionCtxKey struct{}

type session struct {
	userID uuid.UUID
	token  string
}

// WithSession 把已驗證的 session 放進 context，由認證 middleware 呼叫。
func WithSession(ctx context.Context, userID uuid.UUID, token string) context.Context {
	return context.WithValue(ctx, sessionCtxKey{}, session{userID: userID, token: token})
}

// UserIDFrom 取出目前登入的 user id。
func UserIDFrom(ctx context.Context) (uuid.UUID, bool) {
	s, ok := ctx.Value(sessionCtxKey{}).(session)
	return s.userID, ok
}

// Authenticate 驗證 token，成功時延長 session 並回傳 user id；失敗回傳 ErrUnauthenticated。
func (s *Service) Authenticate(ctx context.Context, token string) (uuid.UUID, error) {
	if token == "" {
		return uuid.Nil, ErrUnauthenticated
	}
	value, err := s.redis.GetEx(ctx, sessionKey(token), sessionTTL)
	if errors.Is(err, redis.ErrNil) {
		return uuid.Nil, ErrUnauthenticated
	}
	if err != nil {
		return uuid.Nil, err
	}
	userID, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, fmt.Errorf("auth: invalid session value: %w", err)
	}
	return userID, nil
}

// Logout 刪除 context 裡目前的 session，讓它的 token 立刻失效。
func (s *Service) Logout(ctx context.Context) error {
	sess, ok := ctx.Value(sessionCtxKey{}).(session)
	if !ok {
		return ErrUnauthenticated
	}
	return s.redis.Del(ctx, sessionKey(sess.token))
}

// createSession 建立新的 session，回傳要交給 App 的 token。
func (s *Service) createSession(ctx context.Context, userID uuid.UUID) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	if err := s.redis.Set(ctx, sessionKey(token), userID.String(), sessionTTL); err != nil {
		return "", err
	}
	return token, nil
}

// sessionKey 回傳 session 在 Redis 的 key。只存 token 的雜湊，Redis 的資料外洩也拿不到可用的 token。
func sessionKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "session:" + hex.EncodeToString(sum[:])
}
```

- [ ] **Step 8: 執行測試，確認通過**

Run: `cd server && go mod tidy && go vet ./... && go test -count=1 ./internal/apperr/... ./internal/auth/...`
Expected: 兩個 package 都 `ok`

- [ ] **Step 9: Commit**

```bash
git add server/go.mod server/go.sum server/internal/apperr server/internal/auth
git commit -m "Add apperr and Redis-backed sessions to the auth domain"
```

---

### Task 3: 使用者、註冊與登入

**Files:**
- Create: `server/db/migrations/20261209100000_create_users.tx.up.sql`
- Create: `server/db/migrations/20261209100000_create_users.tx.down.sql`
- Modify: `server/internal/auth/model.go`（加入 `User`、`AuthResult`）
- Modify: `server/internal/auth/service.go`（加入 store、`Register`、`Login`、`Me`）
- Create: `server/internal/auth/service_password.go`
- Create: `server/internal/auth/store.go`
- Test: `server/internal/auth/service_password_test.go`
- Test: `server/internal/auth/service_test.go`
- Modify: `server/internal/platform/redis/redis.go`（新增 `IncrWithTTL`）
- Test: `server/internal/platform/redis/redis_test.go`（新增兩個測試）

> 2026-12-10 修訂（使用者核准）：登入失敗計數改用原子的 `IncrWithTTL`（MULTI: INCR + EXPIRE NX），避免 INCR 和 EXPIRE 之間程序中斷，留下沒有期限的計數而永久鎖住帳號。
> 2026-12-10 修訂（使用者核准）：Login 改成先計數再比對（並行請求也不能超過上限）；verifyPassword 拒絕異常的 argon2 參數；store 出錯時只回傳錯誤；Login 的 email 最長 254。

**Interfaces:**
- Consumes: Task 2 的 `Service`、`createSession`、`UserIDFrom`、錯誤變數
- Produces:
  - `auth.User{ID uuid.UUID; Email string; PasswordHash string; EmailVerifiedAt *time.Time; CreatedAt, UpdatedAt time.Time}`
  - `auth.AuthResult{Token string; User *User}`
  - `(*Service).Register(ctx, email, password string) (*AuthResult, error)`
  - `(*Service).Login(ctx, email, password string) (*AuthResult, error)`
  - `(*Service).Me(ctx) (*User, error)`（從 ctx 取 user id；沒有或使用者不存在 → `ErrUnauthenticated`）
  - `(*redis.Client).IncrWithTTL(ctx, key string, ttl time.Duration) (int64, error)`

- [ ] **Step 0: `platform/redis` 新增 `IncrWithTTL`（先寫測試）**

在 `server/internal/platform/redis/redis_test.go` 最後加上：

```go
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
```

Run: `cd server && go test ./internal/platform/redis/...` → 編譯失敗（`IncrWithTTL` 未定義）。

在 `server/internal/platform/redis/redis.go` 的 `Incr` 方法後面加上：

```go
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
```

Run: `cd server && go test -count=1 ./internal/platform/redis/...` → `ok`。

- [ ] **Step 1: 加入依賴與 migration**

Run: `cd server && go get golang.org/x/crypto@v0.60.0`

`server/db/migrations/20261209100000_create_users.tx.up.sql`：

```sql
CREATE TABLE users (
    id uuid PRIMARY KEY,
    email text NOT NULL,
    password_hash text NOT NULL,
    email_verified_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_email_key UNIQUE (email)
);
```

`server/db/migrations/20261209100000_create_users.tx.down.sql`：

```sql
DROP TABLE users;
```

- [ ] **Step 2: 寫失敗的測試**

`server/internal/auth/service_password_test.go`：

```go
package auth

import (
	"strings"
	"testing"
)

func TestHashPasswordUsesArgon2idPHCFormat(t *testing.T) {
	hash, err := hashPassword("correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=1,p=4$") {
		t.Fatalf("hash = %q, want argon2id PHC string with the configured parameters", hash)
	}
}

func TestHashPasswordIsSalted(t *testing.T) {
	a, _ := hashPassword("same-password")
	b, _ := hashPassword("same-password")
	if a == b {
		t.Fatal("two hashes of the same password are equal, want different salts")
	}
}

func TestVerifyPassword(t *testing.T) {
	hash, err := hashPassword("correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := verifyPassword("correct-horse", hash); err != nil || !ok {
		t.Fatalf("verify correct password = %v, %v; want true, nil", ok, err)
	}
	if ok, err := verifyPassword("wrong-horse", hash); err != nil || ok {
		t.Fatalf("verify wrong password = %v, %v; want false, nil", ok, err)
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	for _, hash := range []string{"", "plain", "$argon2i$v=19$m=65536,t=1,p=4$a$b", "$argon2id$v=19$m=x$a$b",
		"$argon2id$v=19$m=65536,t=0,p=4$YWFhYWFhYWFhYWFhYWFhYQ$YmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmI",
		"$argon2id$v=19$m=65536,t=1,p=0$YWFhYWFhYWFhYWFhYWFhYQ$YmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmI",
		"$argon2id$v=19$m=4194304,t=1,p=4$YWFhYWFhYWFhYWFhYWFhYQ$YmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmI",
	} {
		if _, err := verifyPassword("x", hash); err == nil {
			t.Fatalf("verifyPassword(%q) error = nil, want error", hash)
		}
	}
}
```

`server/internal/auth/service_test.go`：

```go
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

	res, err := s.Register(ctx, "  Amy@Example.COM ", "correct-horse")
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

	if _, err := s.Register(ctx, "amy@example.com", "correct-horse"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Register(ctx, "AMY@example.com", "another-pass"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("second Register() error = %v, want ErrEmailTaken", err)
	}
}

func TestRegisterValidatesInput(t *testing.T) {
	s := newTestService(t)
	tests := []struct {
		name, email, password string
		want                  error
	}{
		{"empty email", "", "correct-horse", ErrInvalidEmail},
		{"no at sign", "amy.example.com", "correct-horse", ErrInvalidEmail},
		{"display name", "Amy <amy@example.com>", "correct-horse", ErrInvalidEmail},
		{"too long email", strings.Repeat("a", 250) + "@x.co", "correct-horse", ErrInvalidEmail},
		{"short password", "amy@example.com", "1234567", ErrWeakPassword},
		{"long password", "amy@example.com", strings.Repeat("密", 129), ErrWeakPassword},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.Register(context.Background(), tt.email, tt.password); !errors.Is(err, tt.want) {
				t.Fatalf("Register() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestRegisterAcceptsPasswordLengthBoundaries(t *testing.T) {
	s := newTestService(t)
	if _, err := s.Register(context.Background(), "min@example.com", "12345678"); err != nil {
		t.Fatalf("8-char password: %v", err)
	}
	if _, err := s.Register(context.Background(), "max@example.com", strings.Repeat("密", 128)); err != nil {
		t.Fatalf("128-rune password: %v", err)
	}
}

func TestLoginWithCorrectPassword(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	reg, err := s.Register(ctx, "amy@example.com", "correct-horse")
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
	if _, err := s.Register(ctx, "amy@example.com", "correct-horse"); err != nil {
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
	if _, err := s.Register(ctx, "amy@example.com", "correct-horse"); err != nil {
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
	ttl, err := s.redis.TTL(ctx, loginFailKey("amy@example.com"))
	if err != nil || ttl <= 0 || ttl > loginFailWindow {
		t.Fatalf("failure counter TTL = %v, %v; want (0, %v]", ttl, err, loginFailWindow)
	}
}

func TestSuccessfulLoginClearsFailures(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	if _, err := s.Register(ctx, "amy@example.com", "correct-horse"); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		_, _ = s.Login(ctx, "amy@example.com", "wrong-horse")
	}
	if _, err := s.Login(ctx, "amy@example.com", "correct-horse"); err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if _, err := s.redis.Get(ctx, loginFailKey("amy@example.com")); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("failure counter after success: err = %v, want ErrNil", err)
	}
}

func TestMeReturnsLoggedInUser(t *testing.T) {
	s := newTestService(t)
	reg, err := s.Register(context.Background(), "amy@example.com", "correct-horse")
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
	reg, err := s.Register(context.Background(), "amy@example.com", "correct-horse")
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
	if _, err := s.Register(ctx, "amy@example.com", "correct-horse"); err != nil {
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
	if _, err := s.redis.Get(ctx, loginFailKey(email)); !errors.Is(err, redis.ErrNil) {
		t.Fatalf("failure counter for overlong email: err = %v, want ErrNil (nothing written)", err)
	}
}
```

- [ ] **Step 3: 執行測試，確認失敗**

Run: `cd server && go test ./internal/auth/...`
Expected: 編譯失敗（`hashPassword`、`Register`、`loginFailKey` 等未定義）

- [ ] **Step 4: `model.go` 加入型別**

在 `server/internal/auth/model.go` 的 import 加入 `"time"`、`"github.com/google/uuid"`、`"github.com/uptrace/bun"`，並在檔案最後加上：

```go
// User 是登入用的帳號。
type User struct {
	bun.BaseModel `bun:"table:users"`

	ID              uuid.UUID  `bun:"id,pk,type:uuid"`
	Email           string     `bun:"email,notnull"`
	PasswordHash    string     `bun:"password_hash,notnull"`
	EmailVerifiedAt *time.Time `bun:"email_verified_at"`
	CreatedAt       time.Time  `bun:"created_at,notnull"`
	UpdatedAt       time.Time  `bun:"updated_at,notnull"`
}

// AuthResult 是註冊或登入成功的結果：交給 App 的 token 和使用者。
type AuthResult struct {
	Token string
	User  *User
}
```

- [ ] **Step 5: 實作 `server/internal/auth/service_password.go`**

```go
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	argonTime    = 1
	argonMemory  = 64 * 1024 // KiB
	argonThreads = 4
	argonKeyLen  = 32
	argonSaltLen = 16

	maxArgonMemory = 1024 * 1024 // KiB（1 GiB），超過視為雜湊損壞
)

var errMalformedHash = errors.New("auth: malformed password hash")

// dummyHash 給「email 不存在」的登入做一次同樣成本的比對，讓回應時間和密碼錯誤時相近。
var dummyHash = sync.OnceValue(func() string {
	h, err := hashPassword("morrow-timing-equalizer")
	if err != nil {
		panic(err)
	}
	return h
})

// normalizeEmail 去掉前後空白並轉小寫，再檢查格式。
func normalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > maxEmailLength {
		return "", ErrInvalidEmail
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Name != "" || addr.Address != email {
		return "", ErrInvalidEmail
	}
	return email, nil
}

func validatePassword(password string) error {
	if n := utf8.RuneCountInString(password); n < 8 || n > 128 {
		return ErrWeakPassword
	}
	return nil
}

// hashPassword 用 argon2id 雜湊密碼，回傳 PHC 格式字串。
func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// verifyPassword 用雜湊裡記錄的參數重新計算，並以常數時間比較。
func verifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errMalformedHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errMalformedHash
	}
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false, errMalformedHash
	}
	if memory < 1 || memory > maxArgonMemory || time < 1 || threads < 1 {
		return false, errMalformedHash
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, errMalformedHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, errMalformedHash
	}
	got := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
```

- [ ] **Step 6: 實作 `server/internal/auth/store.go`**

```go
package auth

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yongde2900/morrow/server/internal/platform/db"
)

var errUserNotFound = errors.New("auth: user not found")

type store struct {
	db *db.DB
}

// insertUser 新增使用者；email 已存在時回傳 ErrEmailTaken（靠唯一索引判斷，不先查詢）。
func (s *store) insertUser(ctx context.Context, u *User) error {
	_, err := s.db.Conn(ctx).NewInsert().Model(u).Exec(ctx)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
		return ErrEmailTaken
	}
	return err
}

func (s *store) getUserByEmail(ctx context.Context, email string) (*User, error) {
	u := new(User)
	err := s.db.Conn(ctx).NewSelect().Model(u).Where("email = ?", email).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *store) getUserByID(ctx context.Context, id uuid.UUID) (*User, error) {
	u := new(User)
	err := s.db.Conn(ctx).NewSelect().Model(u).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}
```

- [ ] **Step 7: `service.go` 加入註冊、登入、Me**

把 `server/internal/auth/service.go` 整個換成：

```go
// Package auth 負責使用者帳號、登入和 session。
package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

const (
	maxLoginFailures = 5
	maxEmailLength   = 254
	loginFailWindow  = 15 * time.Minute
)

// Service 是 auth 領域對外的入口。
type Service struct {
	db    *db.DB
	redis *redis.Client
	store *store
}

// NewService 建立 auth.Service。
func NewService(d *db.DB, r *redis.Client) *Service {
	return &Service{db: d, redis: r, store: &store{db: d}}
}

// Register 用 email 和密碼建立帳號，成功後直接登入。
func (s *Service) Register(ctx context.Context, email, password string) (*AuthResult, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return nil, err
	}
	if err := validatePassword(password); err != nil {
		return nil, err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return nil, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	u := &User{ID: id, Email: email, PasswordHash: hash, CreatedAt: now, UpdatedAt: now}
	if err := s.store.insertUser(ctx, u); err != nil {
		return nil, err
	}
	return s.newAuthResult(ctx, u)
}

// Login 驗證 email 和密碼。email 不存在和密碼錯誤都回傳 ErrInvalidCredentials。
// 每次嘗試先計數再比對，所以並行的請求也無法超過 15 分鐘 5 次的上限；超過時回傳 ErrTooManyAttempts，不再比對密碼。
func (s *Service) Login(ctx context.Context, email, password string) (*AuthResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) > maxEmailLength {
		return nil, ErrInvalidCredentials
	}
	key := loginFailKey(email)

	attempts, err := s.redis.IncrWithTTL(ctx, key, loginFailWindow)
	if err != nil {
		return nil, err
	}
	if attempts > maxLoginFailures {
		return nil, ErrTooManyAttempts
	}

	u, err := s.store.getUserByEmail(ctx, email)
	if errors.Is(err, errUserNotFound) {
		_, _ = verifyPassword(password, dummyHash())
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	ok, err := verifyPassword(password, u.PasswordHash)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrInvalidCredentials
	}
	if err := s.redis.Del(ctx, key); err != nil {
		return nil, err
	}
	return s.newAuthResult(ctx, u)
}

// Me 回傳 context 裡目前登入的使用者；沒有 session 或使用者不存在時回傳 ErrUnauthenticated。
func (s *Service) Me(ctx context.Context) (*User, error) {
	id, ok := UserIDFrom(ctx)
	if !ok {
		return nil, ErrUnauthenticated
	}
	u, err := s.store.getUserByID(ctx, id)
	if errors.Is(err, errUserNotFound) {
		return nil, ErrUnauthenticated
	}
	return u, err
}

func (s *Service) newAuthResult(ctx context.Context, u *User) (*AuthResult, error) {
	token, err := s.createSession(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	return &AuthResult{Token: token, User: u}, nil
}

func loginFailKey(email string) string {
	return "login_fail:" + email
}
```

- [ ] **Step 8: 執行測試，確認通過**

Run: `cd server && go mod tidy && go vet ./... && go test -count=1 ./internal/auth/... ./db/migrations/...`
Expected: 兩個 package 都 `ok`

- [ ] **Step 9: Commit**

```bash
git add server/go.mod server/go.sum server/db/migrations server/internal/auth server/internal/platform/redis
git commit -m "Add users table, email registration and login with lockout"
```

---

### Task 4: API、認證 middleware 與 apisrv

**Files:**
- Modify: `api/openapi.yaml`（整份換成下方內容）
- Regenerate: `server/internal/api/gen/api.gen.go`、`apps/mobile/src/api/gen/**`（`make gen`）
- Modify: `server/internal/handler/handler.go`
- Create: `server/internal/handler/auth.go`
- Create: `server/internal/handler/middleware.go`
- Create: `server/internal/handler/problem.go`
- Create: `server/internal/handler/router.go`
- Modify: `server/internal/handler/handler_test.go`（整份換成下方內容）
- Modify: `server/cmd/apisrv/main.go`
- Modify: `Makefile`（新增 `api` 目標）
- Modify: `docs/tech-stack.md`（第 4 節「登入方式」）

**Interfaces:**
- Consumes: `auth.NewService`、`(*Service).Register / Login / Logout / Me / Authenticate`、`auth.WithSession`、`auth.ErrUnauthenticated`、`auth.AuthResult`、`auth.User`、`apperr.Error`、`db.Open`、`redis.Open`、`dbtest.New`、`redistest.New`
- Produces:
  - `handler.Config{MinSupportedAppVersion, LatestAppVersion string}`（不變）
  - `handler.NewRouter(cfg handler.Config, authSvc *auth.Service) (http.Handler, error)`（取代原本的 `handler.New`）
  - App 端產生的 `register`、`login`、`logout`、`getMe`、`useRegister`、`useLogin`、`useLogout`、`useGetMe`、`getGetMeQueryKey`，回應型別為 `{ data, status, headers }` 的聯集（成功時 `status` 為 201 / 200 / 204）
  - `make api`：用 `DATABASE_URL`、`REDIS_URL` 啟動 apisrv

- [ ] **Step 1: 換掉 `api/openapi.yaml`**

```yaml
openapi: 3.0.3
info:
  title: Morrow API
  version: 0.1.0
  description: |
    Morrow 的唯一 API 合約。先改這份規格，再執行 `make gen` 產生 Go 和 TS 程式碼。
    規範見 docs/tech-stack.md 第 3 節。
servers:
  - url: http://localhost:8080
    description: 本機開發

tags:
  - name: app
    description: App 啟動相關
  - name: auth
    description: 註冊、登入、登出、目前使用者

paths:
  /v1/app/config:
    get:
      operationId: getAppConfig
      tags: [app]
      summary: 取得 App 設定
      description: App 啟動時呼叫，檢查目前版本是否低於最低支援版本。
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/AppConfig"
        default:
          $ref: "#/components/responses/Problem"

  /v1/auth/register:
    post:
      operationId: register
      tags: [auth]
      summary: 用 email 和密碼註冊，成功後直接登入
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/Credentials"
      responses:
        "201":
          description: 註冊成功
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/AuthResult"
        default:
          $ref: "#/components/responses/Problem"

  /v1/auth/login:
    post:
      operationId: login
      tags: [auth]
      summary: 用 email 和密碼登入
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: "#/components/schemas/Credentials"
      responses:
        "200":
          description: 登入成功
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/AuthResult"
        default:
          $ref: "#/components/responses/Problem"

  /v1/auth/logout:
    post:
      operationId: logout
      tags: [auth]
      summary: 登出，讓目前的 token 立刻失效
      security:
        - bearerAuth: []
      responses:
        "204":
          description: 已登出
        default:
          $ref: "#/components/responses/Problem"

  /v1/me:
    get:
      operationId: getMe
      tags: [auth]
      summary: 取得目前登入的使用者
      security:
        - bearerAuth: []
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: "#/components/schemas/User"
        default:
          $ref: "#/components/responses/Problem"

components:
  securitySchemes:
    bearerAuth:
      type: http
      scheme: bearer
      description: 登入或註冊時取得的 token

  responses:
    Problem:
      description: 錯誤（RFC 9457）
      content:
        application/problem+json:
          schema:
            $ref: "#/components/schemas/Problem"

  schemas:
    AppConfig:
      type: object
      required: [minSupportedVersion, latestVersion]
      properties:
        minSupportedVersion:
          type: string
          description: 低於這個版本的 App 必須更新
          example: 1.0.0
        latestVersion:
          type: string
          description: 目前最新的 App 版本
          example: 1.2.0

    Credentials:
      type: object
      required: [email, password]
      properties:
        email:
          type: string
          example: amy@example.com
        password:
          type: string
          description: 8–128 個字元
          example: correct-horse-battery

    User:
      type: object
      required: [id, email, createdAt]
      properties:
        id:
          type: string
          example: 0193a7b2-5c1e-7d2f-9a10-3b4c5d6e7f80
        email:
          type: string
          example: amy@example.com
        createdAt:
          type: string
          format: date-time

    AuthResult:
      type: object
      required: [token, user]
      properties:
        token:
          type: string
          description: "之後的請求放在 `Authorization: Bearer <token>` header"
        user:
          $ref: "#/components/schemas/User"

    Problem:
      type: object
      required: [type, title, status, code]
      properties:
        type:
          type: string
          example: https://morrow.app/errors/booking-slot-taken
        title:
          type: string
          example: 這個時段已經被預約
        status:
          type: integer
          example: 409
        code:
          type: string
          description: App 依照這個欄位顯示對應的中文訊息
          example: BOOKING_SLOT_TAKEN
        detail:
          type: string
```

- [ ] **Step 2: 產生程式碼**

Run: `make gen`
Expected: 成功；`server/internal/api/gen/api.gen.go` 出現 `Register`、`Login`、`Logout`、`GetMe`；`apps/mobile/src/api/gen/endpoints/auth/auth.ts` 出現 `useLogin`、`useRegister`、`useLogout`、`useGetMe`。此時 `go build ./...` 會因為 `Handler` 沒有實作新方法而失敗，下面的步驟會修好。

- [ ] **Step 3: 寫失敗的測試——把 `server/internal/handler/handler_test.go` 整份換成**

```go
package handler_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yongde2900/morrow/server/internal/auth"
	"github.com/yongde2900/morrow/server/internal/handler"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
	"github.com/yongde2900/morrow/server/internal/platform/redis/redistest"
)

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	router, err := handler.NewRouter(
		handler.Config{MinSupportedAppVersion: "1.0.0", LatestAppVersion: "1.2.0"},
		auth.NewService(dbtest.New(t), redistest.New(t)),
	)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv
}

type response struct {
	status      int
	contentType string
	body        map[string]any
}

func call(t *testing.T, srv *httptest.Server, method, path, authorization, body string) response {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, srv.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := response{status: res.StatusCode, contentType: res.Header.Get("Content-Type")}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &out.body); err != nil {
			t.Fatalf("%s %s: invalid JSON %q: %v", method, path, raw, err)
		}
	}
	return out
}

func wantProblem(t *testing.T, got response, status int, code string) {
	t.Helper()
	if got.status != status || got.body["code"] != code {
		t.Fatalf("got %d %v, want %d code %s", got.status, got.body, status, code)
	}
	if got.contentType != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", got.contentType)
	}
}

func TestGetAppConfigNeedsNoToken(t *testing.T) {
	srv := newServer(t)
	got := call(t, srv, http.MethodGet, "/v1/app/config", "", "")
	if got.status != http.StatusOK || got.body["minSupportedVersion"] != "1.0.0" || got.body["latestVersion"] != "1.2.0" {
		t.Fatalf("got %d %v", got.status, got.body)
	}
}

func TestRegisterMeLogoutFlow(t *testing.T) {
	srv := newServer(t)

	reg := call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"Amy@Example.com","password":"correct-horse"}`)
	if reg.status != http.StatusCreated {
		t.Fatalf("register: %d %v", reg.status, reg.body)
	}
	token, _ := reg.body["token"].(string)
	user, _ := reg.body["user"].(map[string]any)
	if token == "" || user["email"] != "amy@example.com" || user["id"] == "" || user["createdAt"] == "" {
		t.Fatalf("register body = %v", reg.body)
	}

	me := call(t, srv, http.MethodGet, "/v1/me", "Bearer "+token, "")
	if me.status != http.StatusOK || me.body["id"] != user["id"] {
		t.Fatalf("me: %d %v", me.status, me.body)
	}

	out := call(t, srv, http.MethodPost, "/v1/auth/logout", "Bearer "+token, "")
	if out.status != http.StatusNoContent {
		t.Fatalf("logout: %d %v", out.status, out.body)
	}

	wantProblem(t, call(t, srv, http.MethodGet, "/v1/me", "Bearer "+token, ""), http.StatusUnauthorized, "UNAUTHENTICATED")
}

func TestLoginThenMe(t *testing.T) {
	srv := newServer(t)
	call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"amy@example.com","password":"correct-horse"}`)

	login := call(t, srv, http.MethodPost, "/v1/auth/login", "", `{"email":"amy@example.com","password":"correct-horse"}`)
	if login.status != http.StatusOK {
		t.Fatalf("login: %d %v", login.status, login.body)
	}
	token, _ := login.body["token"].(string)
	if me := call(t, srv, http.MethodGet, "/v1/me", "bearer "+token, ""); me.status != http.StatusOK {
		t.Fatalf("me with lowercase scheme: %d %v", me.status, me.body)
	}
}

func TestProtectedEndpointsRejectMissingOrBadTokens(t *testing.T) {
	srv := newServer(t)
	for _, authorization := range []string{"", "Basic abc", "Bearer", "Bearer not-a-token"} {
		wantProblem(t, call(t, srv, http.MethodGet, "/v1/me", authorization, ""), http.StatusUnauthorized, "UNAUTHENTICATED")
		wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/logout", authorization, ""), http.StatusUnauthorized, "UNAUTHENTICATED")
	}
}

func TestAuthErrorsAreProblems(t *testing.T) {
	srv := newServer(t)
	call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"amy@example.com","password":"correct-horse"}`)

	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"amy@example.com","password":"correct-horse"}`), http.StatusConflict, "EMAIL_TAKEN")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"not-an-email","password":"correct-horse"}`), http.StatusUnprocessableEntity, "INVALID_EMAIL")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/register", "", `{"email":"bob@example.com","password":"short"}`), http.StatusUnprocessableEntity, "WEAK_PASSWORD")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/login", "", `{"email":"amy@example.com","password":"wrong-horse"}`), http.StatusUnauthorized, "INVALID_CREDENTIALS")
	wantProblem(t, call(t, srv, http.MethodPost, "/v1/auth/login", "", `{"email":`), http.StatusBadRequest, "BAD_REQUEST")
}
```

- [ ] **Step 4: 執行測試，確認失敗**

Run: `cd server && go test ./internal/handler/...`
Expected: 編譯失敗（`handler.NewRouter` 未定義，或 `*Handler` 沒有實作 `Register` 等方法）

- [ ] **Step 5: 改寫 `server/internal/handler/handler.go`**

整份換成：

```go
// Package handler 實作 oapi-codegen 產生的 StrictServerInterface，負責 API 型別和領域型別的轉換。
package handler

import (
	"context"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/auth"
)

type Config struct {
	MinSupportedAppVersion string
	LatestAppVersion       string
}

type Handler struct {
	cfg  Config
	auth *auth.Service
}

var _ gen.StrictServerInterface = (*Handler)(nil)

func (h *Handler) GetAppConfig(ctx context.Context, _ gen.GetAppConfigRequestObject) (gen.GetAppConfigResponseObject, error) {
	return gen.GetAppConfig200JSONResponse{
		MinSupportedVersion: h.cfg.MinSupportedAppVersion,
		LatestVersion:       h.cfg.LatestAppVersion,
	}, nil
}
```

- [ ] **Step 6: 建立 `server/internal/handler/auth.go`**

```go
package handler

import (
	"context"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/auth"
)

func (h *Handler) Register(ctx context.Context, req gen.RegisterRequestObject) (gen.RegisterResponseObject, error) {
	res, err := h.auth.Register(ctx, req.Body.Email, req.Body.Password)
	if err != nil {
		return nil, err
	}
	return gen.Register201JSONResponse(toAuthResult(res)), nil
}

func (h *Handler) Login(ctx context.Context, req gen.LoginRequestObject) (gen.LoginResponseObject, error) {
	res, err := h.auth.Login(ctx, req.Body.Email, req.Body.Password)
	if err != nil {
		return nil, err
	}
	return gen.Login200JSONResponse(toAuthResult(res)), nil
}

func (h *Handler) Logout(ctx context.Context, _ gen.LogoutRequestObject) (gen.LogoutResponseObject, error) {
	if err := h.auth.Logout(ctx); err != nil {
		return nil, err
	}
	return gen.Logout204Response{}, nil
}

func (h *Handler) GetMe(ctx context.Context, _ gen.GetMeRequestObject) (gen.GetMeResponseObject, error) {
	u, err := h.auth.Me(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetMe200JSONResponse(toUser(u)), nil
}

func toUser(u *auth.User) gen.User {
	return gen.User{Id: u.ID.String(), Email: u.Email, CreatedAt: u.CreatedAt}
}

func toAuthResult(res *auth.AuthResult) gen.AuthResult {
	return gen.AuthResult{Token: res.Token, User: toUser(res.User)}
}
```

- [ ] **Step 7: 建立 `server/internal/handler/problem.go`**

```go
package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/apperr"
)

// writeProblem 寫出 RFC 9457 Problem。
func writeProblem(w http.ResponseWriter, status int, code, title string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(gen.Problem{Type: "about:blank", Title: title, Status: status, Code: code})
}

// requestErrorHandler 處理請求無法解析的情況（例如 JSON 格式錯誤）。
func requestErrorHandler(w http.ResponseWriter, r *http.Request, err error) {
	slog.InfoContext(r.Context(), "bad request", "path", r.URL.Path, "err", err)
	writeProblem(w, http.StatusBadRequest, "BAD_REQUEST", "請求格式不正確")
}

// responseErrorHandler 把領域錯誤轉成 Problem；其他錯誤一律 500，完整錯誤只寫進 log。
func responseErrorHandler(w http.ResponseWriter, r *http.Request, err error) {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		writeProblem(w, appErr.Status, appErr.Code, appErr.Title)
		return
	}
	slog.ErrorContext(r.Context(), "internal error", "path", r.URL.Path, "err", err)
	writeProblem(w, http.StatusInternalServerError, "INTERNAL", "伺服器發生錯誤")
}
```

- [ ] **Step 8: 建立 `server/internal/handler/middleware.go`**

```go
package handler

import (
	"context"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/auth"
)

// authMiddleware 只處理規格上標示 bearerAuth 的 operation：驗證 token，並把 session 放進 context。
func authMiddleware(authSvc *auth.Service, protected map[string]bool) gen.StrictMiddlewareFunc {
	return func(next gen.StrictHandlerFunc, operationID string) gen.StrictHandlerFunc {
		if !protected[strings.ToLower(operationID)] {
			return next
		}
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
			token, ok := bearerToken(r.Header.Get("Authorization"))
			if !ok {
				return nil, auth.ErrUnauthenticated
			}
			userID, err := authSvc.Authenticate(ctx, token)
			if err != nil {
				return nil, err
			}
			return next(auth.WithSession(ctx, userID, token), w, r, request)
		}
	}
}

// bearerToken 從 Authorization header 取出 token；scheme 不分大小寫。
func bearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return token, true
}

// protectedOperations 從 OpenAPI 規格找出需要 bearerAuth 的 operation，key 為小寫的 operationId。
// oapi-codegen 傳給 middleware 的 operationID 是 Go 名稱（例如 GetMe），所以兩邊都轉小寫比對。
func protectedOperations(spec *openapi3.T) map[string]bool {
	protected := map[string]bool{}
	for _, item := range spec.Paths.Map() {
		for _, op := range item.Operations() {
			reqs := spec.Security
			if op.Security != nil {
				reqs = *op.Security
			}
			for _, req := range reqs {
				if _, ok := req["bearerAuth"]; ok {
					protected[strings.ToLower(op.OperationID)] = true
				}
			}
		}
	}
	return protected
}
```

- [ ] **Step 9: 建立 `server/internal/handler/router.go`**

```go
package handler

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/yongde2900/morrow/server/internal/api/gen"
	"github.com/yongde2900/morrow/server/internal/auth"
)

// NewRouter 組裝 API：路由、認證 middleware、錯誤轉換。
func NewRouter(cfg Config, authSvc *auth.Service) (http.Handler, error) {
	spec, err := gen.GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("handler: load OpenAPI spec: %w", err)
	}
	h := &Handler{cfg: cfg, auth: authSvc}
	strict := gen.NewStrictHandlerWithOptions(h,
		[]gen.StrictMiddlewareFunc{authMiddleware(authSvc, protectedOperations(spec))},
		gen.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  requestErrorHandler,
			ResponseErrorHandlerFunc: responseErrorHandler,
		},
	)

	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.Recoverer)
	return gen.HandlerFromMux(strict, r), nil
}
```

- [ ] **Step 10: 改寫 `server/cmd/apisrv/main.go`**

```go
// apisrv 是 Morrow 的 REST API 伺服器。
package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"

	"github.com/yongde2900/morrow/server/internal/auth"
	"github.com/yongde2900/morrow/server/internal/handler"
	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/redis"
)

func main() {
	if err := run(context.Background()); err != nil {
		slog.Error("apisrv stopped", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	dbURL, redisURL := os.Getenv("DATABASE_URL"), os.Getenv("REDIS_URL")
	if dbURL == "" || redisURL == "" {
		return errors.New("DATABASE_URL 和 REDIS_URL 都要設定（用 make api 啟動會自動帶入）")
	}

	database, err := db.Open(ctx, dbURL)
	if err != nil {
		return err
	}
	defer database.Close()

	rdb, err := redis.Open(ctx, redisURL)
	if err != nil {
		return err
	}
	defer rdb.Close()

	router, err := handler.NewRouter(handler.Config{
		MinSupportedAppVersion: cmp.Or(os.Getenv("MIN_APP_VERSION"), "1.0.0"),
		LatestAppVersion:       cmp.Or(os.Getenv("LATEST_APP_VERSION"), "1.0.0"),
	}, auth.NewService(database, rdb))
	if err != nil {
		return err
	}

	addr := ":" + cmp.Or(os.Getenv("PORT"), "8080")
	slog.Info("apisrv listening", "addr", addr)
	return http.ListenAndServe(addr, router)
}
```

- [ ] **Step 11: Makefile 新增 `api`**

在 `.PHONY` 行加入 `api`，並在檔案最後加上：

```makefile

## 啟動 API 伺服器（先 make db-up、make migrate）
api:
	cd server && go run ./cmd/apisrv
```

- [ ] **Step 12: 更新 `docs/tech-stack.md` 第 4 節**

把這一行：

```
- **登入方式**：Sign in with Apple、LINE Login、手機 OTP。只要提供第三方登入，就必須同時提供 Apple 登入。
```

換成：

```
- **登入方式**：MVP 第一步是 email + 密碼（2026-12-09 決定，email 驗證和忘記密碼在接上寄信服務時加入）；之後加 Sign in with Apple、LINE Login。只要提供第三方登入，就必須同時提供 Apple 登入。手機 OTP 目前不做。
```

- [ ] **Step 13: 執行測試，確認通過，並用 curl 跑一次**

Run:
```bash
cd server && go mod tidy && go vet ./... && go test -count=1 ./...
cd .. && make migrate
(make api > /tmp/morrow-apisrv.log 2>&1 &) ; for i in $(seq 1 30); do curl -s localhost:8080/v1/app/config >/dev/null && break; sleep 0.5; done
TOKEN=$(curl -s -X POST localhost:8080/v1/auth/register -H 'Content-Type: application/json' -d '{"email":"curl-check@example.com","password":"correct-horse"}' | sed -E 's/.*"token":"([^"]+)".*/\1/')
curl -s localhost:8080/v1/me -H "Authorization: Bearer $TOKEN"; echo
curl -s -o /dev/null -w '%{http_code}\n' -X POST localhost:8080/v1/auth/logout -H "Authorization: Bearer $TOKEN"
curl -s -i localhost:8080/v1/me -H "Authorization: Bearer $TOKEN" | head -1
pkill -f 'cmd/apisrv' ; pkill -f '/apisrv$' ; true
docker compose exec -T db psql -U morrow -d morrow -c "DELETE FROM users WHERE email = 'curl-check@example.com'"
```
Expected: 所有 package `ok`；`/v1/me` 回 `{"createdAt":...,"email":"curl-check@example.com","id":...}`；logout `204`；之後 `/v1/me` 是 `HTTP/1.1 401`；最後刪掉測試帳號（`DELETE 1`）

- [ ] **Step 14: 確認 App 端型別仍通過**

Run: `cd apps/mobile && ../../node_modules/.bin/tsc --noEmit; echo "tsc exit=$?"`
Expected: `tsc exit=0`

- [ ] **Step 15: Commit**

```bash
git add api/openapi.yaml server apps/mobile/src/api/gen Makefile docs/tech-stack.md
git commit -m "Add auth API with bearer middleware and wire apisrv to Postgres and Redis"
```

---

## App 部分（Task 5–6）

> 2026-12-11 修訂：依 `CLAUDE.md`「一個 PR 只改一端」，Task 5–6 移到 App PR（`feat/email-auth-app`），在 server PR 合併後進行。已完成的程式碼保存在 `feat/email-auth-app-wip`；帶入的是 `git diff main feat/email-auth-app-wip` 中 server 端以外的變更，包括 `apps/mobile/`（`src/api/gen/` 除外），以及 `Makefile`、`.github/workflows/ci.yml` 的 `pnpm --filter mobile test --ci`、`pnpm-workspace.yaml` 的 `@parcel/watcher: false`、`pnpm-lock.yaml`、`docs/tech-stack.md` 的色票表和 `ui/theme.ts` 註記。`feat/email-auth-app-wip` 只在本機，App PR 完成前不能刪除。App PR 另外要修正設計文件「拆分」一節列出的問題。

### Task 5: App 的 token、fetcher 與測試環境

> 2026-12-10 修訂（使用者核准）：secure-store 讀寫失敗時不能卡在 loading 或停在已登入；舊 token 晚到的 401 不登出新的 session。

**Files:**
- Modify: `apps/mobile/package.json`（依賴、`test` script、`jest` 設定）
- Modify: `apps/mobile/tsconfig.json`（"types": ["jest"]，TypeScript 6 預設不載入全域型別）
- Modify: `pnpm-workspace.yaml`（@parcel/watcher 不跑安裝腳本）
- Modify: `Makefile`（`test` 目標加入 App 測試）
- Modify: `.github/workflows/ci.yml`（`mobile` job 加入 App 測試）
- Modify: `apps/mobile/src/api/fetcher.ts`（整份換成下方內容）
- Create: `apps/mobile/src/features/auth/store.ts`
- Create: `apps/mobile/src/features/auth/errors.ts`
- Test: `apps/mobile/src/api/fetcher.test.ts`
- Test: `apps/mobile/src/features/auth/store.test.ts`
- Test: `apps/mobile/src/features/auth/errors.test.ts`

**Interfaces:**
- Consumes: Task 4 產生的 orval 程式碼（呼叫 `fetcher<T>(url, init)`）
- Produces:
  - `ApiError`（`status: number`、`code: string`，`message` 為後端 title）
  - `configureFetcher({ getToken: () => string | null, onUnauthorized: () => void })`
  - `useAuthStore`（Zustand）：`status: 'loading' | 'signedOut' | 'signedIn'`、`token: string | null`、`hydrate(): Promise<void>`、`signIn(token: string): Promise<void>`、`signOut(): Promise<void>`
  - `authErrorMessage(error: unknown): string`
  - `make test` 會執行 App 的 Jest 測試

- [ ] **Step 1: 安裝套件**

Run:
```bash
cd apps/mobile
export npm_config_minimum_release_age=0
npx expo install expo-secure-store zustand
npx expo install jest-expo jest @types/jest @testing-library/react-native --dev
```
Expected: `package.json` 的 dependencies 出現 `expo-secure-store`、`zustand`，devDependencies 出現 `jest-expo`、`jest`、`@types/jest`、`@testing-library/react-native`

- [ ] **Step 2: `package.json` 加入 Jest 設定與 script**

用 node 修改（保留其他欄位）：

```bash
cd apps/mobile
node -e '
const fs = require("fs");
const pkg = JSON.parse(fs.readFileSync("package.json", "utf8"));
pkg.scripts.test = "jest";
pkg.jest = { preset: "jest-expo", moduleNameMapper: { "^@/(.*)$": "<rootDir>/src/$1" } };
fs.writeFileSync("package.json", JSON.stringify(pkg, null, 2) + "\n");
'
```

（`moduleNameMapper` 讓 Jest 認得 tsconfig 裡的 `@/` 路徑別名。）

- [ ] **Step 3: Makefile 與 CI**

`Makefile` 的 `test` 目標，在 `pnpm --filter mobile typecheck` 那一行後面加上一行：

```makefile
	pnpm --filter mobile test --ci
```

`.github/workflows/ci.yml` 的 `mobile` job，在 `- run: pnpm --filter mobile typecheck` 後面加上：

```yaml
      - run: pnpm --filter mobile test --ci
```

- [ ] **Step 4: 寫失敗的測試**

`apps/mobile/src/api/fetcher.test.ts`：

```ts
import { ApiError, configureFetcher, fetcher } from './fetcher';

const jsonResponse = (status: number, body?: unknown) =>
  new Response(body === undefined ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });

describe('fetcher', () => {
  const fetchMock = jest.fn();
  const onUnauthorized = jest.fn();
  let token: string | null = null;

  beforeEach(() => {
    fetchMock.mockReset();
    onUnauthorized.mockReset();
    token = null;
    global.fetch = fetchMock;
    configureFetcher({ getToken: () => token, onUnauthorized });
  });

  it('returns data, status and headers on success', async () => {
    fetchMock.mockResolvedValue(jsonResponse(200, { ok: true }));
    const res = await fetcher<{ data: unknown; status: number }>('/v1/me');
    expect(res.status).toBe(200);
    expect(res.data).toEqual({ ok: true });
  });

  it('sends the bearer token when there is one', async () => {
    token = 'tok-123';
    fetchMock.mockResolvedValue(jsonResponse(200, {}));
    await fetcher('/v1/me', { headers: { 'Content-Type': 'application/json' } });
    const headers = new Headers(fetchMock.mock.calls[0][1].headers);
    expect(headers.get('Authorization')).toBe('Bearer tok-123');
    expect(headers.get('Content-Type')).toBe('application/json');
  });

  it('sends no Authorization header without a token', async () => {
    fetchMock.mockResolvedValue(jsonResponse(200, {}));
    await fetcher('/v1/app/config');
    const headers = new Headers(fetchMock.mock.calls[0][1].headers);
    expect(headers.has('Authorization')).toBe(false);
  });

  it('throws ApiError with the problem code on non-2xx', async () => {
    fetchMock.mockResolvedValue(jsonResponse(409, { code: 'EMAIL_TAKEN', title: 'taken', status: 409 }));
    await expect(fetcher('/v1/auth/register')).rejects.toMatchObject({ status: 409, code: 'EMAIL_TAKEN' });
    await expect(fetcher('/v1/auth/register')).rejects.toBeInstanceOf(ApiError);
  });

  it('handles 204 without a body', async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    const res = await fetcher<{ data: unknown; status: number }>('/v1/auth/logout');
    expect(res.status).toBe(204);
    expect(res.data).toBeUndefined();
  });

  it('calls onUnauthorized when a signed-in request gets UNAUTHENTICATED', async () => {
    token = 'expired';
    fetchMock.mockResolvedValue(jsonResponse(401, { code: 'UNAUTHENTICATED', title: 'x', status: 401 }));
    await expect(fetcher('/v1/me')).rejects.toBeInstanceOf(ApiError);
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
  });

  it('does not sign out on other 401 codes such as a wrong password', async () => {
    fetchMock.mockResolvedValue(jsonResponse(401, { code: 'INVALID_CREDENTIALS', title: 'x', status: 401 }));
    await expect(fetcher('/v1/auth/login')).rejects.toMatchObject({ code: 'INVALID_CREDENTIALS' });
    expect(onUnauthorized).not.toHaveBeenCalled();
  });

  it('ignores UNAUTHENTICATED for a token that is no longer current', async () => {
    token = 'old';
    fetchMock.mockImplementation(async () => {
      token = 'new';
      return jsonResponse(401, { code: 'UNAUTHENTICATED', title: 'x', status: 401 });
    });
    await expect(fetcher('/v1/me')).rejects.toMatchObject({ code: 'UNAUTHENTICATED' });
    expect(onUnauthorized).not.toHaveBeenCalled();
  });

  it('uses UNKNOWN when the error body is not a problem', async () => {
    fetchMock.mockResolvedValue(new Response('oops', { status: 502 }));
    await expect(fetcher('/v1/me')).rejects.toMatchObject({ status: 502, code: 'UNKNOWN' });
  });
});
```

`apps/mobile/src/features/auth/store.test.ts`：

```ts
const mockSecureStore = new Map<string, string>();

jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async (key: string) => mockSecureStore.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => {
    mockSecureStore.set(key, value);
  }),
  deleteItemAsync: jest.fn(async (key: string) => {
    mockSecureStore.delete(key);
  }),
}));

import * as SecureStore from 'expo-secure-store';

import { fetcher } from '@/api/fetcher';

import { useAuthStore } from './store';

describe('auth store', () => {
  beforeEach(() => {
    mockSecureStore.clear();
    useAuthStore.setState({ status: 'loading', token: null });
  });

  it('starts signed out when secure-store has no token', async () => {
    await useAuthStore.getState().hydrate();
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null });
  });

  it('signIn persists the token and hydrate restores it', async () => {
    await useAuthStore.getState().signIn('tok-1');
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedIn', token: 'tok-1' });

    useAuthStore.setState({ status: 'loading', token: null });
    await useAuthStore.getState().hydrate();
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedIn', token: 'tok-1' });
  });

  it('signOut removes the token', async () => {
    await useAuthStore.getState().signIn('tok-1');
    await useAuthStore.getState().signOut();
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null });
    expect(mockSecureStore.size).toBe(0);
  });

  it('treats an unreadable secure-store as signed out', async () => {
    jest.mocked(SecureStore.getItemAsync).mockRejectedValueOnce(new Error('could not decrypt'));
    await useAuthStore.getState().hydrate();
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null });
  });

  it('signs out even when deleting the token fails', async () => {
    await useAuthStore.getState().signIn('tok-1');
    jest.mocked(SecureStore.deleteItemAsync).mockRejectedValueOnce(new Error('keychain locked'));
    await useAuthStore.getState().signOut();
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null });
  });

  it('feeds its token to the fetcher and signs out on UNAUTHENTICATED', async () => {
    const fetchMock = jest.fn().mockResolvedValue(
      new Response(JSON.stringify({ code: 'UNAUTHENTICATED', title: 'x', status: 401 }), { status: 401 }),
    );
    global.fetch = fetchMock;
    await useAuthStore.getState().signIn('tok-1');

    await expect(fetcher('/v1/me')).rejects.toMatchObject({ code: 'UNAUTHENTICATED' });

    expect(new Headers(fetchMock.mock.calls[0][1].headers).get('Authorization')).toBe('Bearer tok-1');
    await new Promise((resolve) => setImmediate(resolve));
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null });
  });
});
```

`apps/mobile/src/features/auth/errors.test.ts`：

```ts
import { ApiError } from '@/api/fetcher';

import { authErrorMessage } from './errors';

describe('authErrorMessage', () => {
  it.each([
    ['INVALID_EMAIL', 'Email 格式不正確'],
    ['WEAK_PASSWORD', '密碼需要 8 到 128 個字元'],
    ['EMAIL_TAKEN', '這個 Email 已經註冊過了'],
    ['INVALID_CREDENTIALS', 'Email 或密碼不正確'],
    ['TOO_MANY_ATTEMPTS', '登入失敗太多次，請 15 分鐘後再試'],
  ])('maps %s', (code, message) => {
    expect(authErrorMessage(new ApiError(400, code, 'backend title'))).toBe(message);
  });

  it('never shows the backend title for unknown codes', () => {
    expect(authErrorMessage(new ApiError(500, 'INTERNAL', 'stack trace here'))).toBe('發生錯誤，請稍後再試');
  });

  it('treats non-API errors as network problems', () => {
    expect(authErrorMessage(new TypeError('Network request failed'))).toBe('無法連線，請檢查網路');
  });
});
```

- [ ] **Step 5: 執行測試，確認失敗**

Run: `cd apps/mobile && pnpm test --ci`
Expected: FAIL（`configureFetcher`、`ApiError`、`./store`、`./errors` 不存在）

- [ ] **Step 6: 換掉 `apps/mobile/src/api/fetcher.ts`**

```ts
// orval 產生的 hooks 都透過這個函式呼叫 API。非 2xx 回應會丟出 ApiError，讓 TanStack Query 進入錯誤狀態。
const baseURL = process.env.EXPO_PUBLIC_API_URL ?? 'http://localhost:8080';

// ApiError 帶著後端 Problem 的 code；畫面依 code 顯示訊息，message（後端 title）只用於除錯。
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

type FetcherHooks = {
  getToken: () => string | null;
  onUnauthorized: () => void;
};

let hooks: FetcherHooks = { getToken: () => null, onUnauthorized: () => {} };

// configureFetcher 由 auth feature 呼叫，提供目前的 token 和 session 失效時的處理方式。
export const configureFetcher = (next: FetcherHooks) => {
  hooks = next;
};

export const fetcher = async <T>(url: string, init?: RequestInit): Promise<T> => {
  const headers = new Headers(init?.headers);
  const token = hooks.getToken();
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }

  const res = await fetch(`${baseURL}${url}`, { ...init, headers });
  const body = res.status === 204 ? undefined : await res.json().catch(() => undefined);

  if (!res.ok) {
    const code = typeof body?.code === 'string' ? body.code : 'UNKNOWN';
    // 只有當這個請求用的 token 仍是目前的 token 時才登出；舊 token 晚到的 401 不能登出新的 session。
    if (code === 'UNAUTHENTICATED' && token && token === hooks.getToken()) {
      hooks.onUnauthorized();
    }
    throw new ApiError(res.status, code, typeof body?.title === 'string' ? body.title : res.statusText);
  }
  return { data: body, status: res.status, headers: res.headers } as T;
};
```

- [ ] **Step 7: 建立 `apps/mobile/src/features/auth/store.ts`**

```ts
import * as SecureStore from 'expo-secure-store';
import { create } from 'zustand';

import { configureFetcher } from '@/api/fetcher';

const TOKEN_KEY = 'morrow.session-token';

type AuthState = {
  status: 'loading' | 'signedOut' | 'signedIn';
  token: string | null;
  // hydrate 在 App 啟動時從 secure-store 讀回 token。
  hydrate: () => Promise<void>;
  signIn: (token: string) => Promise<void>;
  signOut: () => Promise<void>;
};

export const useAuthStore = create<AuthState>((set) => ({
  status: 'loading',
  token: null,
  hydrate: async () => {
    let token: string | null = null;
    try {
      token = await SecureStore.getItemAsync(TOKEN_KEY);
    } catch {
      // 讀不到（例如重新安裝後 keystore 無法解密）就當成未登入，不能卡在 loading。
    }
    set({ token, status: token ? 'signedIn' : 'signedOut' });
  },
  signIn: async (token) => {
    await SecureStore.setItemAsync(TOKEN_KEY, token);
    set({ token, status: 'signedIn' });
  },
  signOut: async () => {
    // 先更新狀態：就算刪除 secure-store 失敗，也不能停在帶著失效 token 的登入狀態。
    set({ token: null, status: 'signedOut' });
    await SecureStore.deleteItemAsync(TOKEN_KEY).catch(() => {});
  },
}));

// 所有 API 請求都帶目前的 token；後端回 UNAUTHENTICATED 時登出，保護路由會帶回登入頁。
configureFetcher({
  getToken: () => useAuthStore.getState().token,
  onUnauthorized: () => {
    void useAuthStore.getState().signOut();
  },
});
```

- [ ] **Step 8: 建立 `apps/mobile/src/features/auth/errors.ts`**

```ts
import { ApiError } from '@/api/fetcher';

const messages: Record<string, string> = {
  INVALID_EMAIL: 'Email 格式不正確',
  WEAK_PASSWORD: '密碼需要 8 到 128 個字元',
  EMAIL_TAKEN: '這個 Email 已經註冊過了',
  INVALID_CREDENTIALS: 'Email 或密碼不正確',
  TOO_MANY_ATTEMPTS: '登入失敗太多次，請 15 分鐘後再試',
};

// authErrorMessage 依後端的 code 回傳中文訊息，不使用後端的 title。
export const authErrorMessage = (error: unknown): string => {
  if (error instanceof ApiError) {
    return messages[error.code] ?? '發生錯誤，請稍後再試';
  }
  return '無法連線，請檢查網路';
};
```

- [ ] **Step 9: 執行測試與型別檢查，確認通過**

Run:
```bash
cd apps/mobile && pnpm test --ci && ../../node_modules/.bin/tsc --noEmit; echo "tsc exit=$?"
cd ../.. && make test 2>&1 | grep -E '^(ok|FAIL)|Tests:|error TS'; echo "make test exit=${pipestatus[1]}"
```
Expected: Jest 三個測試檔全部通過；`tsc exit=0`；`make test` 顯示 Go 各 package `ok` 和 Jest 的 `Tests: … passed`，`make test exit=0`

- [ ] **Step 10: Commit**

```bash
git add apps/mobile/package.json pnpm-lock.yaml Makefile .github/workflows/ci.yml apps/mobile/src/api/fetcher.ts apps/mobile/src/api/fetcher.test.ts apps/mobile/src/features/auth
git commit -m "Add token storage, authenticated fetcher, and Jest to the mobile app"
```

---

### Task 6: App 登入畫面與保護路由

> 2026-12-10 修訂（使用者核准）：登出（不論原因）就清掉查詢快取；密碼欄位支援自動填入與鍵盤送出；測試改成 RNTL v14 的 async 寫法並設定 gcTime: 0 避免 Jest 不結束。

**Files:**
- Create: `apps/mobile/src/features/auth/hooks/useAuthActions.ts`
- Create: `apps/mobile/src/features/auth/hooks/useClearQueryCacheOnSignOut.ts`
- Create: `apps/mobile/src/features/auth/components/AuthForm.tsx`
- Test: `apps/mobile/src/features/auth/components/AuthForm.test.tsx`
- Test: `apps/mobile/src/features/auth/hooks/useAuthActions.test.tsx`
- Test: `apps/mobile/src/features/auth/hooks/useClearQueryCacheOnSignOut.test.tsx`
- Modify: `apps/mobile/src/app/_layout.tsx`（整份換成下方內容）
- Create: `apps/mobile/src/app/(auth)/_layout.tsx`
- Create: `apps/mobile/src/app/(auth)/login.tsx`
- Create: `apps/mobile/src/app/(auth)/register.tsx`
- Modify: `apps/mobile/src/app/index.tsx`（整份換成下方內容）

**Interfaces:**
- Consumes: Task 4 的 `useLogin`、`useRegister`、`useLogout`、`useGetMe`（`@/api/gen/endpoints/auth/auth`）；Task 5 的 `useAuthStore`、`authErrorMessage`
- Produces:
  - `useSignIn()`、`useSignUp()`：TanStack mutation，成功時把 token 存進 store；`mutate({ data: { email, password } })`
  - `useSignOut()`：回傳 `() => void`，呼叫後端登出、清除查詢快取、清除 token（後端失敗也會清除本機）
  - `useCurrentUser()`：回傳 `{ user?: User, isLoading: boolean }`
  - `<AuthForm title submitLabel pending error onSubmit footer />`

- [ ] **Step 1: 寫失敗的測試**

`apps/mobile/src/features/auth/components/AuthForm.test.tsx`：

```tsx
import { fireEvent, render, screen } from '@testing-library/react-native';
import { Text } from 'react-native';

import { AuthForm } from './AuthForm';

describe('AuthForm', () => {
  it('submits the trimmed email and the password', async () => {
    const onSubmit = jest.fn();
    await render(<AuthForm title="登入" submitLabel="登入" pending={false} onSubmit={onSubmit} />);

    await fireEvent.changeText(screen.getByLabelText('Email'), '  amy@example.com ');
    await fireEvent.changeText(screen.getByLabelText('密碼'), 'correct-horse');
    await fireEvent.press(screen.getByRole('button', { name: '登入' }));

    expect(onSubmit).toHaveBeenCalledWith('amy@example.com', 'correct-horse');
  });

  it('submits from the keyboard with the trimmed email and the password', async () => {
    const onSubmit = jest.fn();
    await render(<AuthForm title="登入" submitLabel="登入" pending={false} onSubmit={onSubmit} />);

    await fireEvent.changeText(screen.getByLabelText('Email'), '  amy@example.com ');
    await fireEvent.changeText(screen.getByLabelText('密碼'), 'correct-horse');
    await fireEvent(screen.getByLabelText('密碼'), 'submitEditing');

    expect(onSubmit).toHaveBeenCalledWith('amy@example.com', 'correct-horse');
  });

  it('does not submit from the keyboard while pending', async () => {
    const onSubmit = jest.fn();
    await render(<AuthForm title="登入" submitLabel="登入" pending onSubmit={onSubmit} />);

    await fireEvent(screen.getByLabelText('密碼'), 'submitEditing');

    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('shows the error message', async () => {
    await render(<AuthForm title="登入" submitLabel="登入" pending={false} error="Email 或密碼不正確" onSubmit={jest.fn()} />);
    expect(screen.getByText('Email 或密碼不正確')).toBeTruthy();
  });

  it('disables submit while pending', async () => {
    const onSubmit = jest.fn();
    await render(<AuthForm title="登入" submitLabel="登入" pending onSubmit={onSubmit} />);
    await fireEvent.press(screen.getByRole('button', { name: '登入' }));
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('renders the footer', async () => {
    await render(<AuthForm title="登入" submitLabel="登入" pending={false} onSubmit={jest.fn()} footer={<Text>還沒有帳號？</Text>} />);
    expect(screen.getByText('還沒有帳號？')).toBeTruthy();
  });
});
```

`apps/mobile/src/features/auth/hooks/useAuthActions.test.tsx`：

```tsx
jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async () => null),
  setItemAsync: jest.fn(async () => undefined),
  deleteItemAsync: jest.fn(async () => undefined),
}));

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import { useAuthStore } from '../store';
import { useSignIn, useSignOut } from './useAuthActions';
import { useClearQueryCacheOnSignOut } from './useClearQueryCacheOnSignOut';

const json = (status: number, body?: unknown) =>
  new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const wrapper = ({ children }: { children: ReactNode }) => (
  <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false, gcTime: 0 } } })}>{children}</QueryClientProvider>
);

describe('auth actions', () => {
  beforeEach(() => {
    useAuthStore.setState({ status: 'signedOut', token: null });
  });

  it('useSignIn stores the token on success', async () => {
    global.fetch = jest.fn().mockResolvedValue(
      json(200, { token: 'tok-9', user: { id: '1', email: 'amy@example.com', createdAt: '2026-12-09T00:00:00Z' } }),
    );
    const { result } = await renderHook(() => useSignIn(), { wrapper });

    await act(async () => result.current.mutate({ data: { email: 'amy@example.com', password: 'correct-horse' } }));

    await waitFor(() => expect(useAuthStore.getState()).toMatchObject({ status: 'signedIn', token: 'tok-9' }));
  });

  it('useSignIn exposes the ApiError on failure and stays signed out', async () => {
    global.fetch = jest.fn().mockResolvedValue(json(401, { code: 'INVALID_CREDENTIALS', title: 'x', status: 401 }));
    const { result } = await renderHook(() => useSignIn(), { wrapper });

    await act(async () => result.current.mutate({ data: { email: 'amy@example.com', password: 'wrong' } }));

    await waitFor(() => expect(result.current.error).toMatchObject({ code: 'INVALID_CREDENTIALS' }));
    expect(useAuthStore.getState().status).toBe('signedOut');
  });

  it('useSignOut clears the token even when the server call fails', async () => {
    useAuthStore.setState({ status: 'signedIn', token: 'tok-1' });
    global.fetch = jest.fn().mockRejectedValue(new TypeError('Network request failed'));
    const client = new QueryClient({ defaultOptions: { mutations: { retry: false, gcTime: 0 }, queries: { gcTime: Infinity } } });
    client.setQueryData(['/v1/me'], { status: 200, data: { email: 'a@example.com' } });
    const clientWrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );
    const { result } = await renderHook(
      () => {
        useClearQueryCacheOnSignOut();
        return useSignOut();
      },
      { wrapper: clientWrapper },
    );

    await act(async () => result.current());

    await waitFor(() => expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null }));
    await waitFor(() => expect(client.getQueryData(['/v1/me'])).toBeUndefined());
  });
});
```

`apps/mobile/src/features/auth/hooks/useClearQueryCacheOnSignOut.test.tsx`：

```tsx
jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async () => null),
  setItemAsync: jest.fn(async () => undefined),
  deleteItemAsync: jest.fn(async () => undefined),
}));

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import { useAuthStore } from '../store';
import { useClearQueryCacheOnSignOut } from './useClearQueryCacheOnSignOut';

describe('useClearQueryCacheOnSignOut', () => {
  beforeEach(() => {
    useAuthStore.setState({ status: 'signedIn', token: 'tok-1' });
  });

  it('clears cached queries when the store signs out', async () => {
    const client = new QueryClient({ defaultOptions: { queries: { gcTime: Infinity } } });
    client.setQueryData(['/v1/me'], { status: 200, data: { email: 'a@example.com' } });
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );
    await renderHook(() => useClearQueryCacheOnSignOut(), { wrapper });
    expect(client.getQueryData(['/v1/me'])).toBeDefined();

    await act(async () => {
      await useAuthStore.getState().signOut();
    });

    expect(client.getQueryData(['/v1/me'])).toBeUndefined();
  });
});
```

- [ ] **Step 2: 執行測試，確認失敗**

Run: `cd apps/mobile && pnpm test --ci`
Expected: FAIL（`./AuthForm`、`./useAuthActions` 不存在）

- [ ] **Step 3: 建立 `apps/mobile/src/features/auth/hooks/useAuthActions.ts`**

```ts
import { useGetMe, useLogin, useLogout, useRegister } from '@/api/gen/endpoints/auth/auth';
import type { ApiError } from '@/api/fetcher';

import { useAuthStore } from '../store';

// useSignIn 登入成功後把 token 存起來；保護路由會自動切到登入後的頁面。
export const useSignIn = () => {
  const signIn = useAuthStore((s) => s.signIn);
  return useLogin<ApiError>({
    mutation: {
      onSuccess: async (res) => {
        if (res.status === 200) {
          await signIn(res.data.token);
        }
      },
    },
  });
};

// useSignUp 註冊成功後直接登入。
export const useSignUp = () => {
  const signIn = useAuthStore((s) => s.signIn);
  return useRegister<ApiError>({
    mutation: {
      onSuccess: async (res) => {
        if (res.status === 201) {
          await signIn(res.data.token);
        }
      },
    },
  });
};

// useSignOut 通知後端登出；不論成功與否都清掉本機的 token（查詢快取由 useClearQueryCacheOnSignOut 清）。
export const useSignOut = () => {
  const signOut = useAuthStore((s) => s.signOut);
  const { mutate } = useLogout({
    mutation: {
      onSettled: async () => {
        await signOut();
      },
    },
  });
  return () => mutate();
};

// useCurrentUser 取得目前登入的使用者；token 失效時 fetcher 會登出。
export const useCurrentUser = () => {
  const { data, isLoading } = useGetMe();
  return { user: data?.status === 200 ? data.data : undefined, isLoading };
};
```

`apps/mobile/src/features/auth/hooks/useClearQueryCacheOnSignOut.ts`（登出後清掉查詢快取，在 `_layout.tsx` 的 `RootNavigator` 呼叫）：

```ts
import { useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';

import { useAuthStore } from '../store';

// useClearQueryCacheOnSignOut 在登出後清掉查詢快取，不論是使用者按登出還是 token 失效被登出，
// 避免下一個登入的帳號看到上一個帳號的資料。
export const useClearQueryCacheOnSignOut = () => {
  const queryClient = useQueryClient();
  const status = useAuthStore((s) => s.status);
  useEffect(() => {
    if (status === 'signedOut') {
      queryClient.clear();
    }
  }, [status, queryClient]);
};
```

- [ ] **Step 4: 建立 `apps/mobile/src/features/auth/components/AuthForm.tsx`**

```tsx
import { useState, type ReactNode } from 'react';
import { Pressable, StyleSheet, Text, TextInput, View } from 'react-native';

type Props = {
  title: string;
  submitLabel: string;
  pending: boolean;
  error?: string;
  onSubmit: (email: string, password: string) => void;
  footer?: ReactNode;
  passwordAutoComplete?: 'current-password' | 'new-password';
};

// AuthForm 是登入和註冊共用的表單，只負責畫面和輸入，不呼叫 API。
export function AuthForm({ title, submitLabel, pending, error, onSubmit, footer, passwordAutoComplete = 'current-password' }: Props) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');

  const submit = () => {
    if (!pending) {
      onSubmit(email.trim(), password);
    }
  };

  return (
    <View style={styles.container}>
      <Text style={styles.title}>{title}</Text>
      <TextInput
        accessibilityLabel="Email"
        style={styles.input}
        placeholder="Email"
        autoCapitalize="none"
        autoComplete="email"
        textContentType="emailAddress"
        returnKeyType="next"
        keyboardType="email-address"
        value={email}
        onChangeText={setEmail}
      />
      <TextInput
        accessibilityLabel="密碼"
        style={styles.input}
        placeholder="密碼（8 到 128 個字元）"
        secureTextEntry
        autoComplete={passwordAutoComplete}
        textContentType={passwordAutoComplete === 'new-password' ? 'newPassword' : 'password'}
        returnKeyType="go"
        value={password}
        onChangeText={setPassword}
        onSubmitEditing={submit}
      />
      {error ? <Text style={styles.error}>{error}</Text> : null}
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ disabled: pending }}
        disabled={pending}
        style={[styles.button, pending && styles.buttonDisabled]}
        onPress={submit}>
        <Text style={styles.buttonText}>{submitLabel}</Text>
      </Pressable>
      {footer}
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, justifyContent: 'center', gap: 12, padding: 24, backgroundColor: '#FFF7F8' },
  title: { fontSize: 28, color: '#2B1B24', marginBottom: 8 },
  input: { borderWidth: 1, borderColor: '#EBD5DD', borderRadius: 8, padding: 12, fontSize: 16, backgroundColor: '#fff' },
  error: { color: '#D6336C' },
  button: { backgroundColor: '#D6336C', borderRadius: 8, padding: 14, alignItems: 'center' },
  buttonDisabled: { opacity: 0.5 },
  buttonText: { color: '#fff', fontSize: 16 },
});
```

- [ ] **Step 5: 執行測試，確認通過**

Run: `cd apps/mobile && pnpm test --ci`
Expected: 所有測試檔通過（包含 Task 5 的三個）

- [ ] **Step 6: 頁面與路由**

`apps/mobile/src/app/_layout.tsx` 整份換成：

```tsx
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Stack } from 'expo-router';
import { useEffect } from 'react';

import { useClearQueryCacheOnSignOut } from '@/features/auth/hooks/useClearQueryCacheOnSignOut';
import { useAuthStore } from '@/features/auth/store';

const queryClient = new QueryClient();

function RootNavigator() {
  useClearQueryCacheOnSignOut();
  const status = useAuthStore((s) => s.status);
  const hydrate = useAuthStore((s) => s.hydrate);

  useEffect(() => {
    void hydrate();
  }, [hydrate]);

  // 讀取 secure-store 期間先不顯示任何頁面，避免閃一下登入頁。
  if (status === 'loading') {
    return null;
  }

  return (
    <Stack screenOptions={{ headerShown: false }}>
      <Stack.Protected guard={status === 'signedIn'}>
        <Stack.Screen name="index" />
      </Stack.Protected>
      <Stack.Protected guard={status === 'signedOut'}>
        <Stack.Screen name="(auth)" />
      </Stack.Protected>
    </Stack>
  );
}

export default function RootLayout() {
  return (
    <QueryClientProvider client={queryClient}>
      <RootNavigator />
    </QueryClientProvider>
  );
}
```

`apps/mobile/src/app/(auth)/_layout.tsx`：

```tsx
import { Stack } from 'expo-router';

// 未登入時先顯示登入頁。
export const unstable_settings = { initialRouteName: 'login' };

export default function AuthLayout() {
  return <Stack screenOptions={{ headerShown: false }} />;
}
```

`apps/mobile/src/app/(auth)/login.tsx`：

```tsx
import { Link } from 'expo-router';
import { Text } from 'react-native';

import { AuthForm } from '@/features/auth/components/AuthForm';
import { authErrorMessage } from '@/features/auth/errors';
import { useSignIn } from '@/features/auth/hooks/useAuthActions';

export default function LoginScreen() {
  const signIn = useSignIn();
  return (
    <AuthForm
      title="登入 Morrow"
      submitLabel="登入"
      pending={signIn.isPending}
      error={signIn.error ? authErrorMessage(signIn.error) : undefined}
      onSubmit={(email, password) => signIn.mutate({ data: { email, password } })}
      footer={
        <Link href="/register">
          <Text>還沒有帳號？註冊</Text>
        </Link>
      }
    />
  );
}
```

`apps/mobile/src/app/(auth)/register.tsx`：

```tsx
import { Link } from 'expo-router';
import { Text } from 'react-native';

import { AuthForm } from '@/features/auth/components/AuthForm';
import { authErrorMessage } from '@/features/auth/errors';
import { useSignUp } from '@/features/auth/hooks/useAuthActions';

export default function RegisterScreen() {
  const signUp = useSignUp();
  return (
    <AuthForm
      title="建立帳號"
      submitLabel="註冊"
      passwordAutoComplete="new-password"
      pending={signUp.isPending}
      error={signUp.error ? authErrorMessage(signUp.error) : undefined}
      onSubmit={(email, password) => signUp.mutate({ data: { email, password } })}
      footer={
        <Link href="/login">
          <Text>已經有帳號？登入</Text>
        </Link>
      }
    />
  );
}
```

`apps/mobile/src/app/index.tsx` 整份換成：

```tsx
import { Pressable, StyleSheet, Text, View } from 'react-native';

import { useCurrentUser, useSignOut } from '@/features/auth/hooks/useAuthActions';

// 暫時的首頁：確認登入狀態，等 2.2 短影音流再替換。
export default function HomeScreen() {
  const { user, isLoading } = useCurrentUser();
  const signOut = useSignOut();

  return (
    <View style={styles.container}>
      <Text style={styles.title}>Morrow</Text>
      <Text style={styles.text}>{isLoading ? '載入中…' : user ? `已登入：${user.email}` : ''}</Text>
      <Pressable accessibilityRole="button" style={styles.button} onPress={signOut}>
        <Text style={styles.buttonText}>登出</Text>
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 16, backgroundColor: '#FFF7F8' },
  title: { fontSize: 32, color: '#2B1B24' },
  text: { fontSize: 16, color: '#6E5763' },
  button: { borderWidth: 1, borderColor: '#D6336C', borderRadius: 8, paddingVertical: 10, paddingHorizontal: 24 },
  buttonText: { color: '#D6336C', fontSize: 16 },
});
```

- [ ] **Step 7: 驗證型別、測試與 iOS 打包**

Run:
```bash
cd apps/mobile
../../node_modules/.bin/tsc --noEmit; echo "tsc exit=$?"
pnpm test --ci 2>&1 | tail -5
npx expo export --platform ios --output-dir "$TMPDIR/morrow-expo-export" 2>&1 | tail -3; echo "export exit=${pipestatus[1]}"
grep -rnE "from '@/api/gen" src/app; echo "app-imports-gen exit=$?"
```
Expected: `tsc exit=0`；Jest 全部通過；`export exit=0`；`src/app` 沒有直接 import `@/api/gen`（`app-imports-gen exit=1`，符合分層規則）

- [ ] **Step 8: Commit**

```bash
git add apps/mobile/src
git commit -m "Add login and registration screens with protected routes"
```

- [x] **Step 9: 手動驗證（由協調者與使用者在模擬器上進行，不交給 implementer）**

> 2026-12-10 已在 iPhone 17 Pro（iOS 26.5）模擬器以 Maestro 驗證通過；發現的問題由 Task 7、8 修正。

在 worktree 依序執行 `make db-up`、`make migrate`、`make api`，另開終端機執行 `cd apps/mobile && npx expo start --ios`，在 iOS 模擬器確認：註冊 → 首頁顯示 email → 登出 → 回到登入頁 → 登入 → 關掉 App 再打開仍是登入狀態 → 輸入錯誤密碼顯示「Email 或密碼不正確」。

## App 修正（Task 7–8）

> 2026-12-11 修訂：App PR（`feat/email-auth-app`）在 Task 5–6 之外，修正 server PR 審查和模擬器驗證時發現的問題。這一節的決定：
> - 字型：打包 Noto Sans TC 400、500、700，品牌字樣「Morrow」用 DM Serif Display（使用者決定，安裝檔約多 21 MB）。
> - `ios.bundleIdentifier`：這一輪不加，準備上架時再決定（使用者決定）。驗證時 `expo prebuild` 自動寫入 `app.json` 的值要還原，不 commit。
> - 註冊成功後先進首頁；畫布上「註冊後接 00 歡迎與風格偏好」留到 2.2。
> - 畫面以 [Morrow App 介面設計](https://claude.ai/artifact/TGh3UM5pq6hdryEefizz8E) 畫布的 M1 登入、M2 註冊為準。

### App 修正的 Global Constraints

- 所有指令在 `.worktrees/email-auth-app` 執行；App 指令在 `apps/mobile`。
- Expo SDK 58：新增套件用 `pnpm exec expo install <套件>`（在 `apps/mobile`），寫 Expo API 前查 `https://docs.expo.dev/versions/v58.0.0/`。不要建立或修改 `ios/`、`android/`。
- 顏色只從 `ui/theme.ts` 的 `colors` 取用（`ui/theme.test.ts` 會檢查）；字型只從 `ui/theme.ts` 的 `fonts` 取用。
- 依賴方向：`app/` → `features/` → `ui/`；`ui/` 不 import feature、不呼叫 API。
- 不加 `ios.bundleIdentifier`；不做歡迎與風格偏好頁。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。

### App 修正的 Review Focus

- 鍵盤彈出時，底部的送出按鈕要往上推到鍵盤上方，不能被蓋住（iPhone 17 Pro 上原本就會蓋住「還沒有帳號？註冊」）。
- 點表單以外的空白處要收起鍵盤；點輸入框、按鈕、連結時不能被這個手勢吃掉。
- 送出失敗後，錯誤訊息和紅色邊框要出現；重新輸入時不必自動清掉（沿用 mutation 的 error 狀態即可），但再次送出成功後不能殘留。
- 字型名稱在 iOS 和 Android 不同：iOS 用 PostScript 名稱、Android 用檔名；名稱錯了不會報錯，只會悄悄變回系統字型。
- 註冊頁的返回鍵要回到登入頁，不能離開 `(auth)` 群組。

---

### Task 7: 字型與字型 token

**Files:**
- Modify: `apps/mobile/package.json`、`pnpm-lock.yaml`（新增 `@expo-google-fonts/noto-sans-tc`、`@expo-google-fonts/dm-serif-display`）
- Modify: `apps/mobile/app.json`（`expo-font` config plugin）
- Modify: `apps/mobile/src/ui/theme.ts`（新增 `fonts`）
- Test: `apps/mobile/src/ui/theme.test.ts`

**Interfaces:**
- Produces: `ui/theme.ts` 匯出 `fonts: { regular: string; medium: string; bold: string; brand: string }`，值由 `Platform.select` 依平台決定。Task 8 的所有文字都用它。

- [ ] **Step 1: 安裝字型套件**

在 `apps/mobile` 執行 `pnpm exec expo install @expo-google-fonts/noto-sans-tc @expo-google-fonts/dm-serif-display`。確認這四個檔案存在（`node_modules` 在 repo 根目錄，pnpm 用 hoisted）：
- `node_modules/@expo-google-fonts/noto-sans-tc/400Regular/NotoSansTC_400Regular.ttf`
- `node_modules/@expo-google-fonts/noto-sans-tc/500Medium/NotoSansTC_500Medium.ttf`
- `node_modules/@expo-google-fonts/noto-sans-tc/700Bold/NotoSansTC_700Bold.ttf`
- `node_modules/@expo-google-fonts/dm-serif-display/400Regular/DMSerifDisplay_400Regular.ttf`

實際路徑或檔名不同時，以實際為準，並在報告寫明。

- [ ] **Step 2: 寫失敗的測試（`ui/theme.test.ts` 新增兩個 `it`）**

```ts
it('embeds the four font files through the expo-font config plugin', () => {
  // 讀 apps/mobile/app.json，找出 plugins 裡的 ["expo-font", { fonts }]
  // 斷言 fonts 恰好是 Step 1 的四個檔案（相對於 apps/mobile 的路徑，例如 ../../node_modules/...），
  // 且每個路徑以 apps/mobile 為基準 fs.existsSync 為 true
});

it('pins the font family names per platform', () => {
  // Jest（jest-expo）預設 Platform.OS 是 ios
  expect(fonts).toEqual({
    regular: 'NotoSansTC-Regular',
    medium: 'NotoSansTC-Medium',
    bold: 'NotoSansTC-Bold',
    brand: 'DMSerifDisplay-Regular',
  });
});
```

另外把既有的「不寫死色碼」檢查擴充成也檢查字型：除了 `ui/theme.ts` 和這個測試，`src` 底下（`api/gen/` 除外）不能出現 `fontFamily:` 後面直接接字串字面值（例如 `fontFamily: 'NotoSansTC-Bold'`）。測試名稱：`screens and components take fonts from ui/theme instead of hard-coding them`。

- [ ] **Step 3: 執行測試確認失敗**

Run: `pnpm --filter mobile test -- src/ui/theme.test.ts`
Expected: 新增的兩個 `it` FAIL（`fonts` 未定義、app.json 沒有 expo-font plugin）。

- [ ] **Step 4: 實作**

- `app.json` 的 `plugins` 加 `["expo-font", { "fonts": [<Step 1 的四個路徑，相對於 apps/mobile>] }]`。
- `ui/theme.ts` 匯出 `fonts`：iOS 用 PostScript 名稱（上面測試的值），Android 用檔名去掉副檔名（`NotoSansTC_400Regular`、`NotoSansTC_500Medium`、`NotoSansTC_700Bold`、`DMSerifDisplay_400Regular`）。
- 這一步不改任何畫面。

- [ ] **Step 5: 執行測試確認通過**

Run: `pnpm --filter mobile test -- src/ui/theme.test.ts` 和 `pnpm --filter mobile typecheck`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add apps/mobile/package.json pnpm-lock.yaml apps/mobile/app.json apps/mobile/src/ui/theme.ts apps/mobile/src/ui/theme.test.ts
git commit -m "Embed Noto Sans TC and DM Serif Display and add font tokens"
```

---

### Task 8: 依畫布重做登入、註冊畫面與鍵盤處理

**Files:**
- Create: `apps/mobile/src/ui/Logo.tsx`（logo 圖形加「Morrow」字樣）
- Create: `apps/mobile/src/ui/Logo.test.tsx`
- Modify: `apps/mobile/src/features/auth/components/AuthForm.tsx`
- Modify: `apps/mobile/src/features/auth/components/AuthForm.test.tsx`
- Modify: `apps/mobile/src/app/(auth)/login.tsx`、`apps/mobile/src/app/(auth)/register.tsx`、`apps/mobile/src/app/(auth)/_layout.tsx`
- Modify: `apps/mobile/src/app/index.tsx`（只把文字換成 `fonts` token）

**Interfaces:**
- Consumes: Task 7 的 `fonts`；既有的 `colors`。
- Produces:
  - `ui/Logo.tsx`：`export function Logo(): JSX.Element`。畫布的 logo：寬 32 的半圓（`colors.accent`）在上、粗 1.8 的圓角橫線（`colors.ink`）在下，用 View 畫，不新增 SVG 套件；右側間距 10，接「Morrow」字樣（`fonts.brand`、32/40、letterSpacing 0.5、`colors.ink`）。整體 `accessibilityRole="header"`、`accessibilityLabel="Morrow"`。
  - `AuthForm` 的 props 改為：
    ```ts
    type Props = {
      header?: ReactNode;          // 標題上方：登入頁放 <Logo />，註冊頁放返回鍵
      title: string;
      subtitle: string;
      submitLabel: string;
      pending: boolean;
      error?: string;
      passwordHint?: string;       // 密碼欄下方的提示（註冊頁用）
      passwordAutoComplete?: 'current-password' | 'new-password';
      onSubmit: (email: string, password: string) => void;
      footer?: ReactNode;          // 送出按鈕下方的連結
    };
    ```

畫面規格（取自畫布 M1、M2，單位 pt）：
- 背景 `colors.ground`；上方內容 padding：左右 24，上方為安全區域 + 72（有 `header` 是 Logo 時）或安全區域 + 16（返回鍵）。
- 標題：`fonts.bold`、28/38、`colors.ink`，和 header 間距 40（Logo）或 24（返回鍵）。副標：`fonts.regular`、15/22、`colors.muted`，和標題間距 8。
- 表單和副標間距 32；兩個欄位之間 16；每個欄位是「標籤（`fonts.medium`、13/18、`colors.ink`）＋間距 6＋輸入框」。
- 輸入框：高 48、圓角 12、左右 padding 14、`colors.surface` 背景、1pt 邊框 `colors.border`；有 `error` 時兩個輸入框邊框都用 `colors.error`。文字 `fonts.regular` 16、`colors.ink`。Email placeholder `you@example.com`；密碼欄沒有 placeholder。
- `passwordHint`：密碼輸入框下方間距 6，`fonts.regular`、12/16、`colors.muted`。
- 錯誤訊息：表單最後，`fonts.regular`、14/20、`colors.error`，`accessibilityRole="alert"`。
- 底部區：左右 24、底部為安全區域 + 32，送出按鈕和 footer 間距 8。送出按鈕：高 52、圓角 26、`colors.accent`，文字 `fonts.bold` 16 `colors.onAccent`；pending 時 opacity 0.5。footer 連結：高 44、置中、`fonts.regular` 14、`colors.muted`。
- 返回鍵：44×44，`accessibilityRole="button"`、`accessibilityLabel="返回登入"`，左邊 -10 讓圖形對齊內容；圖形是 `colors.ink` 的向左 chevron（用 View 畫）。

行為：
- 整個畫面包在 `KeyboardAvoidingView`（iOS `behavior="padding"`）裡，鍵盤彈出時底部區被推到鍵盤上方。
- 點畫面空白處呼叫 `Keyboard.dismiss()`；輸入框、按鈕、連結照常可以點。
- Email 欄 `returnKeyType="next"`，按下後焦點移到密碼欄（`submitBehavior="submit"` 或 `blurOnSubmit={false}`，以 SDK 58 的 TextInput 為準）；密碼欄 `returnKeyType="go"`，按下後送出（既有行為）。

頁面：
- `login.tsx`：`header={<Logo />}`、title「歡迎回來」、subtitle「用 email 登入，繼續看你收藏的風格。」、submitLabel「登入」、footer 是連到 `/register` 的「還沒有帳號？註冊」。
- `register.tsx`：header 是返回鍵（`router.back()`；沒有上一頁時 `router.replace('/login')`）、title「建立帳號」、subtitle「註冊後就能按讚、收藏風格、追蹤喜歡的設計師。」、`passwordHint="8 到 128 個字元"`、`passwordAutoComplete="new-password"`、submitLabel「註冊」、footer 是連到 `/login` 的「已經有帳號？登入」。
- `(auth)/_layout.tsx`：`unstable_settings` 的 `initialRouteName: 'login'` 改成 `anchor: 'login'`。
- `index.tsx`：只把文字樣式加上 `fonts`（標題 `fonts.brand`，其他 `fonts.regular`），版面不變。

- [ ] **Step 1: 寫失敗的測試**

`AuthForm.test.tsx`：既有六個測試改用新 props（補 `subtitle`），保留原本的斷言；新增：
- `shows the field labels`：`getByText('Email')`、`getByText('密碼')` 存在。
- `shows the subtitle and the password hint`：傳 `passwordHint="8 到 128 個字元"`，兩段文字都存在。
- `marks the error as an alert`：有 `error` 時 `getByRole('alert')` 的文字是錯誤訊息。
- `moves focus to the password field when pressing next on the email field`：spy `TextInput.prototype.focus`（或密碼欄的 ref），對 Email 欄 `fireEvent(..., 'submitEditing')` 後，密碼欄的 focus 被呼叫一次，且 `onSubmit` 沒被呼叫。
- `dismisses the keyboard when tapping outside the fields`：`jest.spyOn(Keyboard, 'dismiss')`，對空白區（給它 `testID="auth-form-background"`）`fireEvent.press` 後被呼叫。

`Logo.test.tsx`：
- `renders the Morrow wordmark with the brand font`：`getByText('Morrow')` 的 style 含 `fontFamily: fonts.brand`；`getByLabelText('Morrow')` 存在。

- [ ] **Step 2: 執行測試確認失敗**

Run: `pnpm --filter mobile test -- src/features/auth/components src/ui/Logo.test.tsx`
Expected: 新增的測試 FAIL。

- [ ] **Step 3: 實作 `ui/Logo.tsx`、`AuthForm.tsx`、三個 `(auth)` 頁面和 `index.tsx`**

依上面的畫面規格和行為。

- [ ] **Step 4: 執行測試確認通過**

Run: `pnpm --filter mobile test` 和 `pnpm --filter mobile typecheck`
Expected: 全部 PASS（包括 `ui/theme.test.ts` 的色碼和字型檢查）。

- [ ] **Step 5: Commit**

```bash
git add apps/mobile/src
git commit -m "Rebuild login and register screens from the design canvas"
```

- [ ] **Step 6: 模擬器驗證（由協調者進行，不交給 implementer）**

`make db-up`、`make migrate`、`make api`；`cd apps/mobile && pnpm exec expo run:ios`。用 Maestro 跑註冊 → 首頁 → 登出 → 登入錯誤密碼 → 登入 → 重開 App 仍登入；用 `xcrun simctl io booted screenshot` 截圖（Maestro 的截圖拍不到鍵盤），對照畫布 M1、M2，並確認：鍵盤彈出時送出按鈕在鍵盤上方、點空白處收起鍵盤、Email 按「下一個」跳到密碼欄、文字是 Noto Sans TC 而不是系統字型。驗證後還原 `expo prebuild` 改動的 `app.json`、`package.json`、`.gitignore`、`expo-env.d.ts`。

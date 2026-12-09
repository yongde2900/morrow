# Postgres infra Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 依 `docs/superpowers/specs/2026-12-09-postgres-infra-design.md`，建立本機 Postgres（含 PostGIS、pgvector）、`platform/db` 連線與交易、bun migrate、測試用資料庫與 CI。

**Architecture:** docker compose 起一個 Postgres 18 容器。Go 端用 pgx 連線池，bun 透過 database/sql 共用同一個池；`platform/db` 把交易放進 context。migration 用 bun migrate 的成對 SQL 檔，`dbtest` 用共用的範本資料庫為每個測試複製一份獨立資料庫。

**Tech Stack:** Docker Compose、Postgres 18、PostGIS 3.7、pgvector 1.0、Go 1.27、bun v1.3.0、pgx v5.13.0

## Global Constraints

- 基底映像檔：`pgvector/pgvector:1.0.0-pg18-trixie`，用 apt 安裝 `postgresql-18-postgis-3`。
- 本機與 CI 的資料庫帳號、密碼、名稱都是 `morrow`；port `${MORROW_DB_PORT:-5432}:5432`；volume `morrow-db`。
- 連線字串：`postgres://morrow:morrow@localhost:5432/morrow?sslmode=disable`。正式程式讀 `DATABASE_URL`，測試讀 `TEST_DATABASE_URL`，未設定時都用這個值。
- 套件版本：`github.com/uptrace/bun` v1.3.0、`github.com/uptrace/bun/dialect/pgdialect` v1.3.0、`github.com/jackc/pgx/v5` v5.13.0。
- migration 檔名 `YYYYMMDDHHMMSS_<名稱>.tx.up.sql` / `.tx.down.sql` 成對；只有不能在交易裡執行的語句才用 `.up.sql` / `.down.sql`。
- 範本資料庫名稱 `morrow_tpl_<SHA-256 前 8 碼>`；每個測試的資料庫 `test_<隨機字串>`；連不上資料庫時 `t.Fatal`，不用 `t.Skip`。
- 分層規則以根目錄 `CLAUDE.md` 為準：`platform/` 不 import 任何領域或流程 package。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。
- 所有指令在 worktree 根目錄（或其下的 `server/`）執行，不要動 main checkout。

---

### Task 1: 本機資料庫（docker compose）

**Files:**
- Create: `infra/postgres/Dockerfile`
- Create: `compose.yaml`
- Create: `.env.example`
- Modify: `Makefile`（新增 `db-up`、`db-down`）

**Interfaces:**
- Consumes: 無
- Produces: `make db-up` 啟動並等到資料庫就緒；連線字串 `postgres://morrow:morrow@localhost:5432/morrow?sslmode=disable` 可以連到一個裝得了 `postgis`、`vector` 的 Postgres 18。

- [ ] **Step 1: 確認目前沒有 `db-up` 目標**

Run: `make -n db-up; echo "exit=$?"`
Expected: `make: *** No rule to make target 'db-up'.`，exit 不為 0

- [ ] **Step 2: 建立 `infra/postgres/Dockerfile`**

```dockerfile
# Postgres 18 + pgvector + PostGIS。postgis/postgis 沒有 arm64 映像檔，所以以 pgvector 為基底再裝 PostGIS。
FROM pgvector/pgvector:1.0.0-pg18-trixie

RUN apt-get update \
 && apt-get install -y --no-install-recommends postgresql-18-postgis-3 \
 && rm -rf /var/lib/apt/lists/*
```

- [ ] **Step 3: 建立 `compose.yaml`**

```yaml
name: morrow

services:
  db:
    build: ./infra/postgres
    environment:
      POSTGRES_USER: morrow
      POSTGRES_PASSWORD: morrow
      POSTGRES_DB: morrow
    ports:
      - "${MORROW_DB_PORT:-5432}:5432"
    volumes:
      # Postgres 18 映像檔的資料目錄在 /var/lib/postgresql/18/docker，所以掛在上一層
      - morrow-db:/var/lib/postgresql
    healthcheck:
      # 走 TCP：初始化時的暫時 server 只聽 Unix socket，不能讓它通過檢查
      test: ["CMD-SHELL", "pg_isready -h 127.0.0.1 -U morrow -d morrow"]
      interval: 2s
      timeout: 3s
      retries: 30

volumes:
  morrow-db:
```

- [ ] **Step 4: 建立 `.env.example`**

```
# 複製成 .env 後依需要修改。.env 不會被 commit。
# 本機 5432 被占用時，設定 MORROW_DB_PORT 改 compose 對外的 port，並把 DATABASE_URL 的 port 改成一樣的值。
# MORROW_DB_PORT=5432
DATABASE_URL=postgres://morrow:morrow@localhost:5432/morrow?sslmode=disable
```

- [ ] **Step 5: Makefile 新增 `db-up`、`db-down`**

在 `Makefile` 的 `.PHONY` 行加入 `db-up db-down`，並在檔案最後加上：

```makefile

## 啟動本機 Postgres，等到可以連線才返回
db-up:
	docker compose up -d --wait db

## 停止本機 Postgres（保留資料）
db-down:
	docker compose down
```

- [ ] **Step 6: 啟動並確認 extension 可用**

Run:
```bash
make db-up
docker compose exec -T db psql -U morrow -d morrow -tAc "SELECT name FROM pg_available_extensions WHERE name IN ('postgis','vector') ORDER BY name"
docker compose exec -T db psql -U morrow -d morrow -tAc "SELECT version()"
```
Expected: `make db-up` 結束時 `db` 為 healthy；第一個查詢輸出 `postgis` 和 `vector` 兩行；第二個查詢顯示 `PostgreSQL 18.`

- [ ] **Step 7: Commit**

```bash
git add infra/postgres/Dockerfile compose.yaml .env.example Makefile
git commit -m "Add local Postgres with PostGIS and pgvector via docker compose"
```

---

### Task 2: 連線、migration 與測試資料庫

**Files:**
- Create: `server/internal/platform/db/db.go`
- Create: `server/db/migrations/migrations.go`
- Create: `server/db/migrations/20261209000000_extensions.tx.up.sql`
- Create: `server/db/migrations/20261209000000_extensions.tx.down.sql`
- Create: `server/internal/platform/db/dbtest/dbtest.go`
- Test: `server/internal/platform/db/db_test.go`
- Test: `server/db/migrations/migrations_test.go`
- Modify: `server/go.mod`、`server/go.sum`

**Interfaces:**
- Consumes: Task 1 的資料庫（先執行 `make db-up`）
- Produces:
  - `db.Open(ctx context.Context, url string) (*db.DB, error)`
  - `(*db.DB).Close()`
  - `(*db.DB).Bun() *bun.DB`
  - `migrations.Migrations *migrate.Migrations`
  - `migrations.FS() fs.FS`
  - `migrations.Up(ctx context.Context, db *bun.DB) (*migrate.MigrationGroup, error)`
  - `migrations.Down(ctx context.Context, db *bun.DB) (*migrate.MigrationGroup, error)`
  - `dbtest.New(t *testing.T) *db.DB`

- [ ] **Step 1: 加入依賴**

Run:
```bash
cd server
go get github.com/uptrace/bun@v1.3.0 github.com/uptrace/bun/dialect/pgdialect@v1.3.0 github.com/jackc/pgx/v5@v5.13.0
```
Expected: `go.mod` 出現這三個模組

- [ ] **Step 2: 寫失敗的測試 `server/internal/platform/db/db_test.go`**

```go
package db_test

import (
	"context"
	"testing"

	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
)

func TestOpenFailsWhenUnreachable(t *testing.T) {
	_, err := db.Open(context.Background(), "postgres://morrow:morrow@localhost:1/morrow?sslmode=disable")
	if err == nil {
		t.Fatal("Open() error = nil, want error for unreachable database")
	}
}

func TestExtensionsInstalled(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	rows, err := d.Bun().QueryContext(ctx,
		"SELECT extname FROM pg_extension WHERE extname IN ('postgis', 'vector') ORDER BY extname")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var got []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		got = append(got, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "postgis" || got[1] != "vector" {
		t.Fatalf("extensions = %v, want [postgis vector]", got)
	}
}

func TestDatabasesAreIsolated(t *testing.T) {
	a := dbtest.New(t)
	b := dbtest.New(t)
	ctx := context.Background()

	if _, err := a.Bun().ExecContext(ctx, "CREATE TABLE only_in_a (id int)"); err != nil {
		t.Fatal(err)
	}

	var exists bool
	if err := b.Bun().QueryRowContext(ctx, "SELECT to_regclass('only_in_a') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("table created in one test database is visible in another")
	}
}
```

另外建立 `server/db/migrations/migrations_test.go`：

```go
package migrations_test

import (
	"context"
	"testing"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/migrate"

	"github.com/yongde2900/morrow/server/db/migrations"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
)

func TestDownThenUpRoundTrip(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	group, err := migrations.Down(ctx, d.Bun())
	if err != nil {
		t.Fatalf("Down() error = %v", err)
	}
	if group.IsZero() {
		t.Fatal("Down() rolled back nothing, want the migrations applied by the template")
	}
	if applied := status(t, d.Bun()).Applied(); len(applied) != 0 {
		t.Fatalf("after Down: applied = %v, want none", applied)
	}

	group, err = migrations.Up(ctx, d.Bun())
	if err != nil {
		t.Fatalf("Up() error = %v", err)
	}
	if group.IsZero() {
		t.Fatal("Up() applied nothing after Down")
	}
	if unapplied := status(t, d.Bun()).Unapplied(); len(unapplied) != 0 {
		t.Fatalf("after Up: unapplied = %v, want none", unapplied)
	}
}

func status(t *testing.T, db *bun.DB) migrate.MigrationSlice {
	t.Helper()
	ms, err := migrate.NewMigrator(db, migrations.Migrations).MigrationsWithStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return ms
}
```

- [ ] **Step 3: 執行測試，確認失敗**

Run: `cd server && go test ./internal/platform/db/...`
Expected: 編譯失敗，訊息包含 `no required module provides package .../internal/platform/db` 或 `undefined: db.Open`、`undefined: dbtest`

- [ ] **Step 4: 實作 `server/internal/platform/db/db.go`**

```go
// Package db 提供 Postgres 連線與交易。store 一律透過 Conn 執行查詢。
package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

// DB 包裝 pgx 連線池和使用同一個池的 bun。
type DB struct {
	pool *pgxpool.Pool
	bun  *bun.DB
}

// Open 建立 pgx 連線池，bun 透過 database/sql 使用同一個池。回傳前會 ping 一次。
func Open(ctx context.Context, url string) (*DB, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("db: open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	return &DB{
		pool: pool,
		bun:  bun.NewDB(stdlib.OpenDBFromPool(pool), pgdialect.New()),
	}, nil
}

// Close 關閉連線池，會等到所有借出的連線歸還。
func (d *DB) Close() {
	_ = d.bun.Close()
	d.pool.Close()
}

// Bun 回傳底層的 *bun.DB，給 migration 這類需要直接操作連線池的程式使用；store 用 Conn。
func (d *DB) Bun() *bun.DB {
	return d.bun
}
```

- [ ] **Step 5: 建立 migration**

`server/db/migrations/20261209000000_extensions.tx.up.sql`：

```sql
CREATE EXTENSION IF NOT EXISTS postgis;
CREATE EXTENSION IF NOT EXISTS vector;
```

`server/db/migrations/20261209000000_extensions.tx.down.sql`：

```sql
DROP EXTENSION IF EXISTS vector;
DROP EXTENSION IF EXISTS postgis;
```

`server/db/migrations/migrations.go`：

```go
// Package migrations 收錄所有資料庫 migration。新增請執行 `make migrate-create name=<名稱>`。
package migrations

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/migrate"
)

//go:embed *.sql
var sqlFiles embed.FS

// Migrations 是所有 migration 的集合。新檔案會建立在這個檔案所在的目錄。
var Migrations = migrate.NewMigrations()

func init() {
	if err := Migrations.Discover(sqlFiles); err != nil {
		panic(err)
	}
}

// FS 回傳所有 migration 檔案；dbtest 用它計算範本資料庫的版本。
func FS() fs.FS {
	return sqlFiles
}

// Up 套用所有尚未執行的 migration。
func Up(ctx context.Context, db *bun.DB) (group *migrate.MigrationGroup, err error) {
	m, err := lockedMigrator(ctx, db)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, unlock(ctx, m)) }()
	return m.Migrate(ctx)
}

// Down 回滾最後一批 migration。
func Down(ctx context.Context, db *bun.DB) (group *migrate.MigrationGroup, err error) {
	m, err := lockedMigrator(ctx, db)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, unlock(ctx, m)) }()
	return m.Rollback(ctx)
}

func lockedMigrator(ctx context.Context, db *bun.DB) (*migrate.Migrator, error) {
	m := migrate.NewMigrator(db, Migrations)
	if err := m.Init(ctx); err != nil {
		return nil, err
	}
	if err := m.Lock(ctx); err != nil {
		return nil, err
	}
	return m, nil
}

// unlock 用不會被取消的 context 解鎖：migration 中途被中斷時鎖也要解開，否則之後每次執行都會失敗。
func unlock(ctx context.Context, m *migrate.Migrator) error {
	if err := m.Unlock(context.WithoutCancel(ctx)); err != nil {
		return fmt.Errorf("migrate: 解除鎖定: %w", err)
	}
	return nil
}
```

- [ ] **Step 6: 實作 `server/internal/platform/db/dbtest/dbtest.go`**

```go
// Package dbtest 提供測試用的 Postgres 資料庫：所有測試共用一個範本資料庫，每個測試從範本複製一份獨立的資料庫。
package dbtest

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/yongde2900/morrow/server/db/migrations"
	"github.com/yongde2900/morrow/server/internal/platform/db"
)

const defaultURL = "postgres://morrow:morrow@localhost:5432/morrow?sslmode=disable"

// templateLockKey 是建立範本時使用的 advisory lock，避免不同 package 的測試同時建立範本。
const templateLockKey int64 = 2026120901

// New 回傳一個專屬於這個測試、已套用所有 migration 的資料庫，測試結束時自動刪除。
func New(t *testing.T) *db.DB {
	t.Helper()
	ctx := context.Background()
	adminURL := cmp.Or(os.Getenv("TEST_DATABASE_URL"), defaultURL)

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("dbtest: 連不上測試資料庫（%v），請先執行 make db-up", err)
	}
	defer admin.Close(ctx)

	tpl, err := ensureTemplate(ctx, admin, adminURL)
	if err != nil {
		t.Fatalf("dbtest: 準備範本資料庫: %v", err)
	}

	name := "test_" + strings.ToLower(rand.Text()[:12])
	if _, err := admin.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", name, tpl)); err != nil {
		t.Fatalf("dbtest: 建立測試資料庫: %v", err)
	}

	var d *db.DB
	t.Cleanup(func() {
		if d != nil {
			d.Close()
		}
		ctx := context.Background()
		c, err := pgx.Connect(ctx, adminURL)
		if err != nil {
			t.Errorf("dbtest: 刪除 %s 時連線失敗: %v", name, err)
			return
		}
		defer c.Close(ctx)
		if _, err := c.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", name)); err != nil {
			t.Errorf("dbtest: 刪除 %s: %v", name, err)
		}
	})

	testURL, err := withDatabase(adminURL, name)
	if err != nil {
		t.Fatalf("dbtest: %v", err)
	}
	d, err = db.Open(ctx, testURL)
	if err != nil {
		t.Fatalf("dbtest: 連線測試資料庫: %v", err)
	}
	return d
}

// ensureTemplate 確保目前 migration 版本的範本資料庫存在，回傳它的名稱。
// 範本先建在暫時的名稱，套用完 migration 才改名，所以中途失敗的範本不會被拿來用。
func ensureTemplate(ctx context.Context, admin *pgx.Conn, adminURL string) (string, error) {
	name, err := templateName()
	if err != nil {
		return "", err
	}

	if _, err := admin.Exec(ctx, "SELECT pg_advisory_lock($1)", templateLockKey); err != nil {
		return "", fmt.Errorf("取得 advisory lock: %w", err)
	}
	defer admin.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", templateLockKey) //nolint:errcheck

	var exists bool
	if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil {
		return "", err
	}
	if exists {
		return name, nil
	}

	build := name + "_build"
	if _, err := admin.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", build)); err != nil {
		return "", err
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+build); err != nil {
		return "", err
	}
	buildURL, err := withDatabase(adminURL, build)
	if err != nil {
		return "", err
	}
	if err := migrateDatabase(ctx, buildURL); err != nil {
		return "", fmt.Errorf("套用 migration: %w", err)
	}
	// 複製範本時不能有其他連線連到範本，migrateDatabase 已經關閉自己的連線。
	if _, err := admin.Exec(ctx, fmt.Sprintf("ALTER DATABASE %s RENAME TO %s", build, name)); err != nil {
		return "", err
	}
	return name, nil
}

func migrateDatabase(ctx context.Context, url string) error {
	d, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer d.Close()
	_, err = migrations.Up(ctx, d.Bun())
	return err
}

// templateName 依所有 migration 檔名和內容的 SHA-256 決定範本名稱；migration 有變動就會用新的範本。
func templateName() (string, error) {
	h := sha256.New()
	err := fs.WalkDir(migrations.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(migrations.FS(), path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", path, len(content))
		h.Write(content)
		return nil
	})
	if err != nil {
		return "", err
	}
	return "morrow_tpl_" + hex.EncodeToString(h.Sum(nil))[:8], nil
}

func withDatabase(rawURL, name string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("解析連線字串: %w", err)
	}
	u.Path = "/" + name
	return u.String(), nil
}
```

- [ ] **Step 7: 執行測試，確認通過**

Run: `make db-up && cd server && go mod tidy && go test -count=1 ./internal/platform/db/... ./db/migrations/...`
Expected: `ok  	github.com/yongde2900/morrow/server/internal/platform/db`

- [ ] **Step 8: 確認範本共用且測試資料庫有被刪除**

Run:
```bash
cd server && go test -count=1 ./internal/platform/db/... >/dev/null
docker compose exec -T db psql -U morrow -d morrow -tAc "SELECT datname FROM pg_database WHERE datname LIKE 'morrow_tpl_%' OR datname LIKE 'test_%' ORDER BY 1"
```
Expected: 只有一行 `morrow_tpl_<8 碼>`，沒有任何 `test_` 開頭或 `_build` 結尾的資料庫

- [ ] **Step 9: 確認連不上資料庫時是失敗而不是略過**

Run: `cd server && TEST_DATABASE_URL='postgres://morrow:morrow@localhost:1/morrow?sslmode=disable' go test -count=1 -run TestExtensionsInstalled ./internal/platform/db/ 2>&1 | tail -4`
Expected: 出現 `請先執行 make db-up` 和 `FAIL`，沒有 `SKIP`

- [ ] **Step 10: Commit**

```bash
git add server/go.mod server/go.sum server/internal/platform/db server/db/migrations
git commit -m "Add Postgres connection, migrations, and per-test databases"
```

---

### Task 3: 交易（Conn、RunInTx）

**Files:**
- Create: `server/internal/platform/db/tx.go`
- Test: `server/internal/platform/db/tx_test.go`

**Interfaces:**
- Consumes: `db.Open`、`(*db.DB).Bun()`、`dbtest.New(t *testing.T) *db.DB`（Task 2）
- Produces:
  - `(*db.DB).Conn(ctx context.Context) bun.IDB`：ctx 裡有交易回傳 `bun.Tx`，否則回傳 `*bun.DB`
  - `(*db.DB).RunInTx(ctx context.Context, fn func(ctx context.Context) error) error`

- [ ] **Step 1: 寫失敗的測試 `server/internal/platform/db/tx_test.go`**

```go
package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
)

var errBoom = errors.New("boom")

func setupItems(t *testing.T) (*db.DB, context.Context) {
	t.Helper()
	d := dbtest.New(t)
	ctx := context.Background()
	if _, err := d.Bun().ExecContext(ctx, "CREATE TABLE items (name text NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	return d, ctx
}

func insertItem(t *testing.T, ctx context.Context, d *db.DB) {
	t.Helper()
	if _, err := d.Conn(ctx).ExecContext(ctx, "INSERT INTO items (name) VALUES ('x')"); err != nil {
		t.Fatal(err)
	}
}

// countItems 在交易外查詢，只看得到已 commit 的資料。
func countItems(t *testing.T, d *db.DB) int {
	t.Helper()
	var n int
	if err := d.Bun().QueryRowContext(context.Background(), "SELECT count(*) FROM items").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRunInTxCommits(t *testing.T) {
	d, ctx := setupItems(t)

	err := d.RunInTx(ctx, func(ctx context.Context) error {
		insertItem(t, ctx, d)
		return nil
	})
	if err != nil {
		t.Fatalf("RunInTx() error = %v", err)
	}
	if n := countItems(t, d); n != 1 {
		t.Fatalf("items = %d, want 1", n)
	}
}

func TestRunInTxRollsBackOnError(t *testing.T) {
	d, ctx := setupItems(t)

	err := d.RunInTx(ctx, func(ctx context.Context) error {
		insertItem(t, ctx, d)
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("RunInTx() error = %v, want %v", err, errBoom)
	}
	if n := countItems(t, d); n != 0 {
		t.Fatalf("items = %d, want 0", n)
	}
}

func TestRunInTxRollsBackOnPanic(t *testing.T) {
	d, ctx := setupItems(t)

	func() {
		defer func() {
			if r := recover(); r != "boom" {
				t.Fatalf("recover() = %v, want boom", r)
			}
		}()
		_ = d.RunInTx(ctx, func(ctx context.Context) error {
			insertItem(t, ctx, d)
			panic("boom")
		})
	}()

	if n := countItems(t, d); n != 0 {
		t.Fatalf("items = %d, want 0", n)
	}
}

func TestNestedRunInTxJoinsOuterTransaction(t *testing.T) {
	d, ctx := setupItems(t)

	err := d.RunInTx(ctx, func(outer context.Context) error {
		outerConn := d.Conn(outer)
		if err := d.RunInTx(outer, func(inner context.Context) error {
			if d.Conn(inner) != outerConn {
				t.Error("nested RunInTx opened a new transaction, want the outer one")
			}
			insertItem(t, inner, d)
			return nil
		}); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("RunInTx() error = %v, want %v", err, errBoom)
	}
	if n := countItems(t, d); n != 0 {
		t.Fatalf("items = %d, want 0: inner write must roll back with the outer transaction", n)
	}
}

func TestConnOutsideTransactionIsPool(t *testing.T) {
	d := dbtest.New(t)
	if _, ok := d.Conn(context.Background()).(*bun.DB); !ok {
		t.Fatalf("Conn() outside RunInTx = %T, want *bun.DB", d.Conn(context.Background()))
	}
}

func TestConnInsideTransactionIsTx(t *testing.T) {
	d := dbtest.New(t)
	err := d.RunInTx(context.Background(), func(ctx context.Context) error {
		if _, ok := d.Conn(ctx).(bun.Tx); !ok {
			t.Errorf("Conn() inside RunInTx = %T, want bun.Tx", d.Conn(ctx))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
```

- [ ] **Step 2: 執行測試，確認失敗**

Run: `cd server && go test -count=1 ./internal/platform/db/...`
Expected: 編譯失敗，訊息包含 `d.RunInTx undefined` 或 `d.Conn undefined`

- [ ] **Step 3: 實作 `server/internal/platform/db/tx.go`**

```go
package db

import (
	"context"

	"github.com/uptrace/bun"
)

type txKey struct{}

// Conn 回傳目前 context 裡的交易；沒有交易時回傳連線池。store 一律用它執行查詢。
func (d *DB) Conn(ctx context.Context) bun.IDB {
	if tx, ok := ctx.Value(txKey{}).(bun.Tx); ok {
		return tx
	}
	return d.bun
}

// RunInTx 在交易裡執行 fn，fn 拿到的 ctx 帶著這個交易。
// fn 回傳 nil 就 commit；回傳錯誤或 panic 就 rollback（panic 會繼續往上拋）。
// ctx 裡已經有交易時，直接在同一個交易裡執行 fn，由最外層決定 commit 或 rollback。
func (d *DB) RunInTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(bun.Tx); ok {
		return fn(ctx)
	}
	return d.bun.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
}
```

- [ ] **Step 4: 執行測試，確認通過**

Run: `cd server && go test -count=1 ./internal/platform/db/...`
Expected: `ok  	github.com/yongde2900/morrow/server/internal/platform/db`

- [ ] **Step 5: Commit**

```bash
git add server/internal/platform/db/tx.go server/internal/platform/db/tx_test.go
git commit -m "Add context-scoped transactions to platform/db"
```

---

### Task 4: `dbmigrate` 指令

**Files:**
- Create: `server/cmd/dbmigrate/main.go`
- Modify: `Makefile`（新增 `DATABASE_URL` 預設值、`migrate`、`migrate-create`）

**Interfaces:**
- Consumes: `db.Open`、`(*db.DB).Bun()`、`migrations.Migrations`、`migrations.Up`、`migrations.Down`（Task 2）
- Produces: `go run ./cmd/dbmigrate up|down|status|create <名稱>`；`make migrate`、`make migrate-create name=<名稱>`

- [ ] **Step 1: 確認目前沒有 `migrate` 目標**

Run: `make -n migrate; echo "exit=$?"`
Expected: `No rule to make target 'migrate'`，exit 不為 0

- [ ] **Step 2: 實作 `server/cmd/dbmigrate/main.go`**

```go
// dbmigrate 管理資料庫 migration：up、down、status、create。
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/uptrace/bun/migrate"

	"github.com/yongde2900/morrow/server/db/migrations"
	"github.com/yongde2900/morrow/server/internal/platform/db"
)

const usage = "用法：dbmigrate up | down | status | create <名稱>"

func main() {
	// Ctrl-C / SIGTERM 轉成 context 取消：進行中的 migration 會 rollback，鎖也會在 migrations.Up/Down 裡解開。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "dbmigrate:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	if args[0] == "create" {
		if len(args) != 2 {
			return errors.New(usage)
		}
		return create(ctx, args[1])
	}
	if len(args) != 1 {
		return errors.New(usage)
	}
	switch args[0] {
	case "up", "down", "status":
	default:
		return errors.New(usage)
	}

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL 未設定")
	}
	d, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer d.Close()

	switch args[0] {
	case "up":
		group, err := migrations.Up(ctx, d.Bun())
		if err != nil {
			return err
		}
		report("已套用", group)
	case "down":
		group, err := migrations.Down(ctx, d.Bun())
		if err != nil {
			return err
		}
		report("已回滾", group)
	case "status":
		return status(ctx, d)
	default:
		return errors.New(usage)
	}
	return nil
}

// create 在 server/db/migrations/ 建立一對空的交易式 migration 檔案，不需要連資料庫。
func create(ctx context.Context, name string) error {
	files, err := migrate.NewMigrator(nil, migrations.Migrations).CreateTxSQLMigrations(ctx, name)
	if err != nil {
		return err
	}
	for _, f := range files {
		fmt.Println("已建立", f.Path)
	}
	return nil
}

func status(ctx context.Context, d *db.DB) error {
	m := migrate.NewMigrator(d.Bun(), migrations.Migrations)
	if err := m.Init(ctx); err != nil {
		return err
	}
	ms, err := m.MigrationsWithStatus(ctx)
	if err != nil {
		return err
	}
	fmt.Println("已套用：", ms.Applied())
	fmt.Println("未套用：", ms.Unapplied())
	return nil
}

func report(action string, group *migrate.MigrationGroup) {
	if group.IsZero() {
		fmt.Println("沒有需要處理的 migration")
		return
	}
	fmt.Println(action, group)
}
```

- [ ] **Step 3: Makefile 新增 migration 目標**

在 `Makefile` 的變數區（`BASE_REF ?= origin/main` 下一行）加入：

```makefile
DATABASE_URL ?= postgres://morrow:morrow@localhost:$(or $(MORROW_DB_PORT),5432)/morrow?sslmode=disable
export DATABASE_URL
```

在 `.PHONY` 行加入 `migrate migrate-create`，並在檔案最後加上：

```makefile

## 套用所有尚未執行的 migration
migrate:
	cd server && go run ./cmd/dbmigrate up

## 建立一對新的 migration 檔案：make migrate-create name=create_users
migrate-create:
	cd server && go run ./cmd/dbmigrate create $(name)
```

- [ ] **Step 4: 驗證 up / status / down / 再 up**

Run:
```bash
make db-up
make migrate
cd server && export DATABASE_URL=postgres://morrow:morrow@localhost:5432/morrow?sslmode=disable && go run ./cmd/dbmigrate status && go run ./cmd/dbmigrate down && go run ./cmd/dbmigrate status && cd .. && make migrate
docker compose exec -T db psql -U morrow -d morrow -tAc "SELECT extname FROM pg_extension WHERE extname IN ('postgis','vector') ORDER BY 1"
```
Expected:
- 第一次 `make migrate` 印出 `已套用` 和 `20261209000000_extensions`（如果之前已經套用過，印出 `沒有需要處理的 migration` 也算正確）
- 第一次 `status` 的「已套用」包含 `20261209000000_extensions`
- `down` 印出 `已回滾`，之後的 `status` 把它列在「未套用」
- 最後的 `make migrate` 再次套用；psql 輸出 `postgis`、`vector` 兩行

- [ ] **Step 5: 驗證 create 和錯誤處理**

Run:
```bash
make migrate-create name=probe_only
ls server/db/migrations/ | grep probe_only
rm server/db/migrations/*_probe_only.tx.*.sql
cd server && go run ./cmd/dbmigrate; echo "no-args exit=$?"
DATABASE_URL= go run ./cmd/dbmigrate foo; echo "bad-subcommand exit=$?"
DATABASE_URL= go run ./cmd/dbmigrate up; echo "no-url exit=$?"
```
Expected: 建立兩個檔案 `<時間戳>_probe_only.tx.up.sql`、`<時間戳>_probe_only.tx.down.sql`（驗證後已刪除）；沒有參數時印出用法、exit 1；`DATABASE_URL` 未設定時執行 `go run ./cmd/dbmigrate foo` 也是印出用法、exit 1；`DATABASE_URL` 為空時印出 `DATABASE_URL 未設定`、exit 1

- [ ] **Step 6: 確認測試仍通過、沒有殘留檔案**

Run: `cd server && go vet ./... && go test -count=1 ./... && cd .. && git status --short`
Expected: 所有 package `ok` 或 `[no test files]`；`git status` 只列出 `server/cmd/dbmigrate/main.go` 和 `Makefile`

- [ ] **Step 7: Commit**

```bash
git add server/cmd/dbmigrate/main.go Makefile
git commit -m "Add dbmigrate command and migration make targets"
```

---

### Task 5: CI 與文件

**Files:**
- Modify: `.github/workflows/ci.yml`（`server` job）
- Modify: `CLAUDE.md`
- Modify: `docs/tech-stack.md`（第 5 節 Migration 一列）

**Interfaces:**
- Consumes: Task 1 的 `compose.yaml`、Task 2 的測試、Task 4 的 make 目標
- Produces: CI 的「後端」job 對真的 Postgres 跑測試；`CLAUDE.md` 記載資料庫指令和 migration 規則

- [ ] **Step 1: CI 的 `server` job 啟動資料庫**

在 `.github/workflows/ci.yml` 的 `server` job 裡，`- run: go vet ./...` 這一步之前插入：

```yaml
      - name: 啟動 Postgres
        run: docker compose up -d --wait db
        working-directory: .
```

- [ ] **Step 2: 更新 `CLAUDE.md`**

在 `## API 變更` 這一節之前插入：

```markdown
## 資料庫

- 本機資料庫：`make db-up` 啟動（Postgres 18 + PostGIS + pgvector），`make db-down` 停止。
- migration 放在 `server/db/migrations/`，用 `make migrate-create name=<名稱>` 建立，`make migrate` 套用。
- migration 一律是成對的 `.tx.up.sql` / `.tx.down.sql`，在交易裡執行；只有不能在交易裡執行的語句（例如 `CREATE INDEX CONCURRENTLY`）才用 `.up.sql` / `.down.sql`。
- 需要資料庫的測試用 `dbtest.New(t)` 取得專屬的資料庫，不要直接連開發用的 `morrow` 資料庫。
- migration 被中斷後如果出現 `migrations table is already locked`：確認沒有其他 migration 正在執行，再執行 `docker compose exec -T db psql -U morrow -d morrow -c "DELETE FROM bun_migration_locks"`。
```

並把 `## 完成前` 這一節的內容換成：

```markdown
宣告完成之前，先 `make db-up`，再實際執行 `make check-gen` 和 `make test` 並確認通過。Node 版本以 `.nvmrc` 為準。
```

- [ ] **Step 3: 更新 `docs/tech-stack.md` 第 5 節**

把這一列：

```
| Migration | bun migrate 或 goose | `YYYYMMDDHHMMSS_name.up.sql` / `.down.sql` 成對 |
```

換成：

```
| Migration | bun migrate | `YYYYMMDDHHMMSS_name.tx.up.sql` / `.tx.down.sql` 成對，在交易裡執行 |
```

- [ ] **Step 4: 驗證**

Run:
```bash
grep -n -A4 'name: 啟動 Postgres' .github/workflows/ci.yml
grep -n '^## 資料庫' CLAUDE.md
grep -n 'bun migrate 或 goose' docs/tech-stack.md; echo "old-row exit=$?"
make db-up && make test 2>&1 | grep -E '^(ok|FAIL)|error TS'; echo "test exit=${pipestatus[1]}"
```
Expected: CI 步驟出現在 `server` job 裡且 `working-directory: .`；`## 資料庫` 出現一次；舊的 Migration 列不存在（`old-row exit=1`）；`make test` 中 `internal/platform/db` 和 `internal/handler` 都是 `ok`，沒有 `FAIL` 或 `error TS`，`test exit=0`

- [ ] **Step 5: Commit**

```bash
git add .github/workflows/ci.yml CLAUDE.md docs/tech-stack.md
git commit -m "Run backend tests against Postgres in CI and document database workflow"
```

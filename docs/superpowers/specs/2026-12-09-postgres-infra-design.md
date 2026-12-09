# Postgres infra 設計

> 日期：2026-12-09
> 狀態：待審閱

這一輪只處理 Postgres 這條線：本機資料庫、連線與交易、migration、測試資料庫、CI。Redis、River、Meilisearch 等到第一個用到的功能再加（Redis：2.1 認證；Meilisearch：2.2 搜尋；River：2.3 上傳）。

---

## 1. 本機資料庫（docker compose）

### 1.1 檔案

```
compose.yaml                    # repo 根目錄
infra/postgres/Dockerfile       # Postgres 18 + PostGIS + pgvector
.env.example                    # 本機連線設定範例
```

### 1.2 映像檔

- `infra/postgres/Dockerfile` 以 `pgvector/pgvector:1.0.0-pg18-trixie` 為基底，用 apt 安裝 `postgresql-18-postgis-3`。（`postgis/postgis` 沒有 arm64 映像檔，Apple Silicon 無法使用；這個組合已實測可在交易內建立 postgis 3.7.0 和 vector 1.0.0。）
- 選 Postgres 18：正式環境是 Cloud SQL，19 太新。上線前要確認 Cloud SQL 支援的版本，必要時調整。
- 映像檔只負責「有這兩個 extension 可以裝」。真正的 `CREATE EXTENSION` 由 migration 執行（見 3.3），讓正式環境和本機走同一條路。

### 1.3 compose 服務

- 只有一個服務 `db`，從 `infra/postgres/Dockerfile` build。
- 帳號、密碼、資料庫名稱都是 `morrow`（只用於本機和 CI）。
- port：`${MORROW_DB_PORT:-5432}:5432`，本機 5432 被占用時可以用環境變數改。
- 資料存在 named volume `morrow-db`。
- healthcheck 用 `pg_isready`，讓 `docker compose up -d --wait db` 會等到資料庫就緒才返回。

### 1.4 連線設定

- 一律用環境變數 `DATABASE_URL`。
- `.env.example` 內容：`DATABASE_URL=postgres://morrow:morrow@localhost:5432/morrow?sslmode=disable`
- `.env` 已列在 `.gitignore`。

---

## 2. `platform/db`：連線與交易

位置：`server/internal/platform/db/`

### 2.1 介面

```go
// Open 建立 pgx 連線池，bun 透過 database/sql 使用同一個池。
func Open(ctx context.Context, url string) (*DB, error)

// Conn 回傳目前 context 裡的交易；沒有交易時回傳連線池。store 一律用它執行查詢。
func (d *DB) Conn(ctx context.Context) bun.IDB

// RunInTx 在交易裡執行 fn，fn 拿到的 ctx 帶著這個交易。
func (d *DB) RunInTx(ctx context.Context, fn func(ctx context.Context) error) error

// Close 關閉連線池。
func (d *DB) Close()

// Bun 回傳底層的 *bun.DB，給 migration 這類需要直接操作連線池的程式使用；store 用 Conn。
func (d *DB) Bun() *bun.DB
```

### 2.2 行為

- **連線**：`pgxpool` → `stdlib.OpenDBFromPool` → `bun.NewDB(sqldb, pgdialect.New())`。之後 River 可以共用同一個 `pgxpool`，也能透過 database/sql 的交易在 bun 交易裡排工作。
- `Open` 在回傳前 ping 一次，連不上就回傳錯誤。
- **RunInTx**：
  - `fn` 回傳 nil → commit。
  - `fn` 回傳錯誤 → rollback，回傳 `fn` 的錯誤。
  - `fn` panic → rollback，再把 panic 往上拋。
  - **巢狀呼叫**：ctx 裡已經有交易時，直接用同一個交易執行 `fn`，不開新交易、不建立 savepoint；由最外層決定 commit 或 rollback。
- **Conn**：ctx 裡有 `RunInTx` 放入的交易就回傳它，否則回傳 `*bun.DB`。

---

## 3. Migration（bun migrate）

### 3.1 檔案

```
server/db/migrations/
├── migrations.go                              # var Migrations；embed *.sql 並 Discover；Up / Down 給 dbmigrate 和 dbtest 共用
├── 20261209000000_extensions.tx.up.sql
└── 20261209000000_extensions.tx.down.sql
server/cmd/dbmigrate/main.go                   # 子指令 up / down / status / create
```

### 3.2 規則

- 檔名：`YYYYMMDDHHMMSS_<名稱>.tx.up.sql` 和 `.tx.down.sql` 成對，在交易裡執行。
- 只有不能在交易裡執行的語句（例如 `CREATE INDEX CONCURRENTLY`）才用 `.up.sql`、`.down.sql`。
- 這兩條規則寫進根目錄 `CLAUDE.md`；`docs/tech-stack.md` 的 Migration 一列改成 bun migrate。

### 3.3 第一個 migration

- up：`CREATE EXTENSION IF NOT EXISTS postgis;`、`CREATE EXTENSION IF NOT EXISTS vector;`
- down：`DROP EXTENSION IF EXISTS vector;`、`DROP EXTENSION IF EXISTS postgis;`

### 3.4 `cmd/dbmigrate`

- 從 `DATABASE_URL` 讀取連線，用 `platform/db.Open` 連線。
- 子指令：
  - `up`：初始化 migration 資料表（第一次）、上鎖、套用所有未執行的 migration、解鎖。
  - `down`：回滾最後一批 migration。
  - `status`：列出已套用和未套用的 migration。
  - `create <名稱>`：在 `server/db/migrations/` 建立一對空的 `.tx.up.sql`、`.tx.down.sql`。

### 3.5 Makefile

| 目標 | 動作 |
|---|---|
| `make db-up` | `docker compose up -d --wait db` |
| `make db-down` | `docker compose down`（保留 volume） |
| `make migrate` | `cd server && go run ./cmd/dbmigrate up` |
| `make migrate-create name=<名稱>` | `cd server && go run ./cmd/dbmigrate create <名稱>` |

`DATABASE_URL` 沒設定時，Makefile 預設用 `.env.example` 裡的本機連線字串。

---

## 4. 測試資料庫與 CI

### 4.1 `dbtest`

位置：`server/internal/platform/db/dbtest/`

```go
// New 回傳一個專屬於這個測試、已跑完所有 migration 的資料庫，測試結束時自動刪除。
func New(t *testing.T) *db.DB
```

### 4.2 行為

- **連線來源**：環境變數 `TEST_DATABASE_URL`，未設定時用 `postgres://morrow:morrow@localhost:5432/morrow?sslmode=disable`。用這個連線執行 `CREATE DATABASE` / `DROP DATABASE`。
- **共用的範本資料庫**：
  - 名稱 `morrow_tpl_<hash 前 8 碼>`，hash 是所有 migration 檔名和內容的 SHA-256。
  - 所有 package 的所有測試共用同一個範本；範本已存在就直接沿用，包括之後再次執行 `go test`。
  - 範本不存在時才建立並套用所有 migration。建立時用 Postgres advisory lock，避免不同 package 的測試同時建立。
  - 套用完 migration 後關閉所有連到範本的連線：Postgres 要求複製時範本沒有其他連線。
- **每個測試一份資料庫**：`CREATE DATABASE test_<隨機字串> TEMPLATE morrow_tpl_<hash>`，用 `t.Cleanup` 關閉連線並 `DROP DATABASE`。
- **連不上資料庫時**：`t.Fatal`，訊息提示先執行 `make db-up`。不用 `t.Skip`。

### 4.3 `platform/db` 的測試

用 `dbtest.New` 測：

1. `RunInTx` 的 `fn` 回傳 nil 時，寫入的資料在交易外查得到。
2. `fn` 回傳錯誤時，資料被 rollback，`RunInTx` 回傳同一個錯誤。
3. `fn` panic 時，資料被 rollback，panic 繼續往上拋。
4. 巢狀 `RunInTx`：內層寫入的資料，在外層 rollback 後也不存在。
5. `Conn` 在 `RunInTx` 內回傳交易、在外回傳 `*bun.DB`。
6. `postgis` 和 `vector` 兩個 extension 都已安裝（查 `pg_extension`）。

測試用的資料表在測試裡自己建立，不加到正式 migration。

### 4.4 CI

- 「後端」job 在 `go test` 之前執行 `docker compose up -d --wait db`。
- 其他 job 不變。

---

## 5. 範圍外

- Redis、River、Meilisearch 的容器和 Go 客戶端。
- apisrv 啟動時連資料庫（目前沒有 API 用到資料庫）。
- 正式環境 Cloud SQL 的設定與部署。

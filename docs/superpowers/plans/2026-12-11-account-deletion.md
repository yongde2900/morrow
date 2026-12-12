# 刪除帳號 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 依設計文件，讓使用者在 App 申請刪除帳號；帳號保留 14 天，期間登入可以用一次性的取消憑證取消；到期後由 River 背景工作依各領域的刪除方法永久刪除。

**Architecture:** `users` 加兩個刪除欄位，designer 指向 `users` 的外鍵改成擋下刪除。session 改存在每個使用者一個的 Redis Hash，token 帶 user id。`auth` 用「傳入函式」的方法控制交易、鎖和順序（`RequestDeletion`、`CancelDeletion`、`PurgeIfDue`），`flow/account` 只決定呼叫哪些領域。River 的表用 bun migration 建立，`cmd/worker` 每 24 小時跑一次到期刪除。App 在 `features/auth` 加上刪除與取消的 hooks、M6 和 M7 兩個畫面。

**Tech Stack:** Go 1.27、bun、pgx、go-redis v9.24（Redis 8 的 `HSETEX`／`HGETEX`）、River v0.51.2（`riverpgxv5`）、oapi-codegen strict server、Expo SDK 58、expo-router、TanStack Query（orval）、Zustand、Jest（jest-expo）+ React Native Testing Library

**Spec:** `docs/superpowers/specs/2026-12-11-account-deletion-design.md`

## Global Constraints

- 錯誤 `code` 與 HTTP status（逐字使用）：`INVALID_PASSWORD` 422「密碼不正確」、`ACCOUNT_PENDING_DELETION` 403、`INVALID_CANCEL_TOKEN` 401「請重新登入」；既有的 `UNAUTHENTICATED` 401、`INVALID_CREDENTIALS` 401、`TOO_MANY_ATTEMPTS` 429、`BAD_REQUEST` 400 不變。
- 時間：刪除保留期 14 天（`deletion_scheduled_at = deletion_requested_at + 14*24h`）；session 期限 30 天（不變）；取消憑證期限 10 分鐘；到期刪除每批 100 筆；periodic job 每 24 小時，啟動時也執行一次。
- token：session token 是 `<user id>.<secret>`，`secret` 是 32 bytes 隨機值的 base64url（不補 `=`）；取消憑證是 32 bytes 隨機值的 base64url。Redis 只存雜湊：session 存在 Hash `user_sessions:<user id>`，field 是 `sha256(secret)` 的 hex；取消憑證存在 `deletion_cancel:<sha256(憑證) hex>`，value 是 user id。
- 嘗試次數：申請刪除和登入共用 `login_fail:<email>`（15 分鐘 5 次）；取消刪除不計數。
- API 只做新增：`POST /v1/me/deletion`（`requestAccountDeletion`）、`POST /v1/auth/deletion/cancel`（`cancelAccountDeletion`）、schema `DeletionRequest`、`AccountDeletion`、`DeletionCancel`、`Problem` 新增選填 `deletionScheduledAt`、`deletionCancelToken`。`make breaking` 必須通過。
- 外鍵規則：同領域才 `ON DELETE CASCADE`；跨領域不寫 `ON DELETE`。
- 分層以 `CLAUDE.md` 為準：`auth`、`designer` 在 `internal/domain/`，`account` 在 `internal/flow/account/`，River 的 `Worker` 實作在 `internal/worker/`、`JobArgs` 在 `flow/account`。`auth` 不 import 其他領域或 `flow`。
- App 錯誤訊息依 `code` 對應中文，不顯示後端的 `title`；取消憑證只存在記憶體，不持久化、不放進路由參數；App 不保留密碼。
- App 文案照 spec §4.2 逐字使用。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。
- server 部分在 `.worktrees/account-deletion`，App 部分在 `.worktrees/account-deletion-app`；開始前 `make db-up`、`make migrate`。

## Review Focus

- 使用者在兩台手機登入，在其中一台申請刪除：另一台的下一個請求就要回 401 `UNAUTHENTICATED`（Task 3 的撤銷測試，用兩個 token）。
- 使用者每天開 App、超過 30 天沒重新登入：session 每次使用都延長，撤銷全部仍然有效（Task 2：延長的是 field，`DEL` 整個 Hash 一定帶走它）。
- M7 停太久才按「取消刪除並登入」：憑證過期回 `INVALID_CANCEL_TOKEN`，App 回登入頁並顯示「請重新登入」，不能卡住或登出別的狀態（Task 3、Task 8）。
- 剛好在第 14 天背景工作執行時，使用者按下取消：結果只能是「已取消、帳號在」或「已刪除、取消回 `INVALID_CANCEL_TOKEN`」，不能「已取消卻被刪掉」（Task 3 的並行測試）。
- 刪到一半出錯（例如 designer 的刪除失敗）：帳號和所有資料都還在，下一次排程會重試，其他使用者照常刪除（Task 4）。

---

## server 部分（Task 1–6）

### Task 1: 資料表、外鍵與 designer 的刪除方法

**Files:**
- Create: `server/db/migrations/<時間戳>_add_user_deletion.tx.up.sql`、`.tx.down.sql`（`make migrate-create name=add_user_deletion`）
- Create: `server/db/migrations/<時間戳>_river.tx.up.sql`、`.tx.down.sql`（`make migrate-create name=river`，時間戳在上一對之後）
- Modify: `server/internal/domain/auth/model.go`（`User` 加兩個欄位）
- Modify: `server/internal/domain/designer/service.go`、`store.go`
- Test: `server/internal/domain/designer/service_test.go`、`server/db/migrations/migrations_test.go`

**Interfaces:**
- Produces:
  - `auth.User` 新增 `DeletionRequestedAt *time.Time`（`bun:"deletion_requested_at"`）、`DeletionScheduledAt *time.Time`（`bun:"deletion_scheduled_at"`）
  - `(*designer.Service).DeleteUserData(ctx context.Context, userID uuid.UUID) error`：用 context 裡的連線（呼叫者負責交易），先刪 `designers`，再刪該使用者所有 `designer_applications`；沒有資料不是錯誤。

- [x] **Step 1: 寫失敗的測試**

`designer/service_test.go`：
- `TestDeleteUserDataRemovesDesignerAndApplications`：使用者申請兩次（第一次駁回、第二次核准）→ `DeleteUserData` → `IsDesigner` 為 false、`LatestApplication` 回 `nil, nil`；另一個使用者的申請不受影響。
- `TestDeleteUserDataWithoutDataSucceeds`：沒申請過的使用者 → 回 `nil`。
- `TestDeletingUserWithDesignerDataFails`：有申請時直接 `DELETE FROM users WHERE id = ?` → 錯誤是外鍵違反（`pgconn.PgError.Code == "23503"`）。

`migrations_test.go`（沿用既有的測試方式）：
- `users` 只設定其中一個刪除欄位 → 違反 check（`23514`）。
- `river_job` 表存在（`SELECT to_regclass('river_job') IS NOT NULL`）。

- [x] **Step 2: 確認測試失敗**

Run: `cd server && go test ./internal/domain/designer/ ./db/migrations/`
Expected: FAIL（`DeleteUserData` 未定義、刪除 `users` 成功、欄位不存在）

- [x] **Step 3: migration**

`add_user_deletion` up：
- `ALTER TABLE users ADD COLUMN deletion_requested_at timestamptz, ADD COLUMN deletion_scheduled_at timestamptz, ADD CONSTRAINT users_deletion_check CHECK ((deletion_requested_at IS NULL) = (deletion_scheduled_at IS NULL));`
- `CREATE INDEX users_deletion_scheduled ON users (deletion_scheduled_at) WHERE deletion_scheduled_at IS NOT NULL;`
- `designer_applications_user_id_fkey`、`designers_user_id_fkey`：`DROP CONSTRAINT` 後重新 `ADD CONSTRAINT … FOREIGN KEY (user_id) REFERENCES users (id)`（不寫 `ON DELETE`）。先用 `\d` 或 `pg_constraint` 確認實際的 constraint 名稱。

down 反向還原（外鍵改回 `ON DELETE CASCADE`）。

`river` up：`go run github.com/riverqueue/river/cmd/river@v0.51.2 migrate-get --all --up`（全部版本）的輸出；down：`--all --down` 的輸出。檔案開頭加一行註解寫明產生的指令和 River 版本。

- [x] **Step 4: 實作 `DeleteUserData` 和 `User` 欄位**

store 加兩個 `DELETE … WHERE user_id = ?`，service 依序呼叫（先 `designers`）。

- [x] **Step 5: 套用並確認測試通過**

Run: `make migrate && cd server && go test ./internal/domain/... ./db/migrations/`
Expected: PASS

- [x] **Step 6: Commit**

```bash
git add server/db/migrations server/internal/domain
git commit -m "Add user deletion columns, River tables, and designer data deletion"
```

### Task 2: session 改存每個使用者的 Redis Hash

**Files:**
- Modify: `server/internal/platform/redis/redis.go`、`redis_test.go`
- Modify: `server/internal/domain/auth/service_session.go`、`service_session_test.go`

**Interfaces:**
- Produces（`platform/redis.Client`，key 一樣自動加前綴）：
  - `HSetEx(ctx, key, field, value string, ttl time.Duration) error`（Redis `HSETEX key EX <秒> FIELDS 1 field value`）
  - `HGetEx(ctx, key, field string, ttl time.Duration) (string, error)`（`HGETEX key EX <秒> FIELDS 1 field`；不存在回 `ErrNil`）
  - `HDel(ctx, key string, fields ...string) error`
  - `HTTL(ctx, key, field string) (time.Duration, error)`（測試用；不存在回 `ErrNil`）
  - `GetDel(ctx, key string) (string, error)`（不存在回 `ErrNil`；Task 3 使用）
- Produces（`auth`，未公開）：
  - `createSession(ctx, userID uuid.UUID) (string, error)` 回 `<user id>.<secret>`
  - `revokeAllSessions(ctx, userID uuid.UUID) error`
  - `Authenticate`、`Logout` 簽名不變

- [x] **Step 1: 寫失敗的測試**

`redis_test.go`：`HSetEx` 後 `HGetEx` 讀到值且 `HTTL` 被重設為新的 ttl；不同 field 的期限互不影響；`HDel` 後讀不到；field 過期（用 1 秒 ttl，等待超過 1 秒）後讀不到；`GetDel` 第二次回 `ErrNil`。

`service_session_test.go`（改寫既有測試，加上）：
- token 格式符合 `^[0-9a-f-]{36}\.[A-Za-z0-9_-]{43}$`。
- 格式錯誤（沒有 `.`、user id 不是 UUID、secret 空白）→ `ErrUnauthenticated`。
- 用 A 的 secret 配 B 的 user id → `ErrUnauthenticated`。
- 同一個使用者兩個 session：驗證其中一個只延長它自己的 field（另一個的 `HTTL` 不變）；登出其中一個，另一個仍可驗證。
- `revokeAllSessions` 後該使用者的兩個 token 都失效，另一個使用者的 token 仍有效。
- Redis 裡沒有 token 原文：建立後掃描這個測試的前綴下所有 key 和 field，都不包含 secret。

- [x] **Step 2: 確認測試失敗**

Run: `cd server && go test ./internal/platform/redis/ ./internal/domain/auth/`
Expected: FAIL

- [x] **Step 3: 實作**

`platform/redis` 用 go-redis 的 `HSetEXWithArgs`、`HGetEXWithArgs`、`HDel`、`HTTL`、`GetDel`。`auth`：session key 改成 `user_sessions:<user id>`；`Authenticate` 先拆 token（任一段不對就回 `ErrUnauthenticated`，不查 Redis），再 `HGetEx(…, sessionTTL)`；`Logout` 用 `HDel`；`revokeAllSessions` 用 `Del`。session context 裡改存 user id 和 field，`Logout` 才知道要刪哪個 field。

- [x] **Step 4: 確認測試通過**

Run: `cd server && go test ./internal/platform/redis/ ./internal/domain/auth/ ./internal/handler/`
Expected: PASS（handler 測試只把 token 當不透明字串，應該不用改）

- [x] **Step 5: Commit**

```bash
git add server/internal/platform/redis server/internal/domain/auth
git commit -m "Store sessions in a per-user Redis hash with the user id in the token"
```

### Task 3: auth 的刪除、取消與到期刪除

**Files:**
- Create: `server/internal/domain/auth/service_deletion.go`、`service_deletion_test.go`
- Modify: `server/internal/domain/auth/service.go`（`Login`）、`model.go`（錯誤）、`store.go`

**Interfaces:**
- Consumes: Task 1 的 `User` 欄位、Task 2 的 `createSession`、`revokeAllSessions`、`redis.Client.GetDel`、`db.DB.RunInTx`
- Produces:
  - `const DeletionGracePeriod = 14 * 24 * time.Hour`
  - `ErrInvalidPassword = apperr.New("INVALID_PASSWORD", 422, "密碼不正確")`
  - `ErrInvalidCancelToken = apperr.New("INVALID_CANCEL_TOKEN", 401, "請重新登入")`
  - `ErrAccountPendingDeletion = apperr.New("ACCOUNT_PENDING_DELETION", 403, "帳號刪除中")`（執行後修訂：取代原本的錯誤型別和常數）
  - 執行後修訂：`apperr.Error` 新增 `Extensions map[string]any`、`WithExtensions`（回傳副本）和依 code 比對的 `Is`
  - `(*Service).RequestDeletion(ctx, password string, hide func(ctx context.Context, userID uuid.UUID) error) (time.Time, error)`
  - `(*Service).CancelDeletion(ctx, cancelToken string, unhide func(ctx context.Context, userID uuid.UUID) error) (*AuthResult, error)`
  - `(*Service).UsersDueForDeletion(ctx, now time.Time, after uuid.UUID, limit int) ([]uuid.UUID, error)`（執行時修訂：游標分頁）
  - `(*Service).PurgeIfDue(ctx, userID uuid.UUID, now time.Time, deleteData func(ctx context.Context) error) (bool, error)`
  - `Login` 簽名不變，帳號刪除中時回帶 `Extensions` 的 `ErrAccountPendingDeletion`（執行後修訂）

各方法的步驟依 spec §3.3 的表格，順序不能改。三個帶函式的方法都先用 `SELECT … FOR UPDATE` 鎖住 `users` 那一列，才呼叫傳入的函式；交易提交之後才處理 Redis（撤銷或建立 session）。每個方法的註解寫明傳入的函式在哪個時間點、在哪個交易裡被呼叫。

- [x] **Step 1: 寫失敗的測試**

`service_deletion_test.go`（`dbtest`、`redistest`）：
- `RequestDeletion`：
  - 密碼正確 → 兩個欄位有值、`scheduled - requested == 14 天`、回傳值等於 `deletion_scheduled_at`、`hide` 被呼叫一次且收到正確的 user id；同一個使用者另一台裝置的 token 和這次的 token 都失效。
  - 密碼錯誤 → `ErrInvalidPassword`；`hide` 沒被呼叫；欄位不變；session 還在。
  - 連續 5 次錯誤後第 6 次 → `ErrTooManyAttempts`。
  - 已是刪除中再申請 → 兩個欄位不變。
  - `hide` 回傳錯誤 → 回傳該錯誤；欄位不變；session 還在。
  - 沒有 session 的 context → `ErrUnauthenticated`。
- `Login`（執行後修訂）：刪除中、密碼正確 → `ErrAccountPendingDeletion`，`Extensions` 的 `deletionScheduledAt`（UTC）正確、`deletionCancelToken` 非空；沒有建立 session（`user_sessions:<id>` 不存在）；`login_fail:<email>` 已歸零。密碼錯誤 → `ErrInvalidCredentials`。
- `CancelDeletion`：
  - 用登入拿到的憑證 → 欄位清空、`unhide` 被呼叫、回傳的 token 可以 `Authenticate`。
  - 同一張憑證第二次 → `ErrInvalidCancelToken`。
  - 憑證過期（直接把 Redis key 的 TTL 設成 1 秒後等待）→ `ErrInvalidCancelToken`。
  - 兩個 goroutine 同時用同一張憑證 → 恰好一個成功。
  - 憑證有效但帳號已不是刪除中（另一張憑證先取消）→ 成功、建立 session。
  - 帳號已被 `PurgeIfDue` 刪除 → `ErrInvalidCancelToken`，沒有建立 session。
  - `unhide` 回傳錯誤 → 欄位不變、沒有建立 session。
  - Redis 裡只有雜湊：`deletion_cancel:` 開頭的 key 不包含憑證原文。
- `UsersDueForDeletion`：只回 `deletion_scheduled_at <= now` 且 `id > after` 的使用者，依 `id` 排序，遵守 `limit`。
- `PurgeIfDue`：
  - 到期 → `deleteData` 被呼叫、`users` 那一列不見、session 失效、回 `true`。
  - 未到期、不是刪除中、不存在 → `deleteData` 沒被呼叫、回 `false`。
  - `deleteData` 回傳錯誤 → 回傳該錯誤、使用者和 session 都還在。
  - 和 `CancelDeletion` 並行（重複 20 次，每次重新建立刪除中且已到期的使用者）：結束後只會是「已取消且使用者存在」或「使用者不存在且取消回 `ErrInvalidCancelToken`」。

- [x] **Step 2: 確認測試失敗**

Run: `cd server && go test ./internal/domain/auth/`
Expected: FAIL（方法未定義）

- [x] **Step 3: 實作**

`now` 由呼叫端或 `time.Now().UTC().Truncate(time.Microsecond)` 取得，和既有程式一致。`RequestDeletion` 從 context 取得目前登入的使用者（`UserIDFrom`），用使用者的 email 計數。取消憑證的 Redis key 前綴 `deletion_cancel:`。

- [x] **Step 4: 確認測試通過**

Run: `cd server && go test -count=1 ./internal/domain/auth/`
Expected: PASS

- [x] **Step 5: Commit**

```bash
git add server/internal/domain/auth
git commit -m "Add account deletion, cancellation, and purge to auth"
```

### Task 4: account 流程

**Files:**
- Create: `server/internal/flow/account/account.go`、`account_test.go`

**Interfaces:**
- Consumes: Task 3 的 `auth` 方法、Task 1 的 `designer.DeleteUserData`
- Produces:
  - `account.NewService(authSvc *auth.Service, designerSvc *designer.Service) *account.Service`
    - 執行後修訂：簽名加上最後一個參數 `pause time.Duration`（`Purge` 在兩個帳號之間的停頓；`cmd/worker` 傳 100ms，其他傳 0）
  - `(*Service).RequestDeletion(ctx, password string) (time.Time, error)`：`hide` 這輪直接回 `nil`
  - `(*Service).CancelDeletion(ctx, cancelToken string) (*auth.AuthResult, error)`：`unhide` 這輪直接回 `nil`
  - `(*Service).Purge(ctx, now time.Time) (int, error)`
  - `type PurgeArgs struct{}`，`func (PurgeArgs) Kind() string { return "account_purge" }`（River `JobArgs`）

- [x] **Step 1: 寫失敗的測試**

`account_test.go`（`dbtest`、`redistest`，建立真的 `auth`、`designer` service）：
- 到期的使用者（有設計師資料和申請）→ `Purge` 回 1；`users`、`designers`、申請都不在；session 失效；同一個 email 可以 `Register`。
- 未到期、已取消的使用者不受影響。
- 超過一批：建立 101 個到期的使用者 → 回 101，全部刪除。
- 其中一個使用者刪除失敗：測試裡建立 `CREATE TABLE purge_blocker (user_id uuid REFERENCES designers (user_id))`，插入該使用者一筆，讓 `designer.DeleteUserData` 因外鍵失敗 → 其他使用者照常刪除；失敗的使用者、`users` 列和設計師資料都還在；`Purge` 回傳的錯誤不是 nil。
- `RequestDeletion` → `CancelDeletion` 走完一次：欄位清空，拿到可用的 token。

- [x] **Step 2: 確認測試失敗**

Run: `cd server && go test ./internal/flow/account/`
Expected: FAIL

- [x] **Step 3: 實作**

`Purge` 迴圈：`UsersDueForDeletion(ctx, now, after, 100)`，`after` 從 `uuid.Nil` 開始、每批換成最後一個 id → 每個呼叫 `PurgeIfDue`，`deleteData` 呼叫 `designer.DeleteUserData`；失敗記 `slog.Error`、收集進 `errors.Join`、繼續；拿到的筆數小於 100 就停止。（執行時修訂：原本「整批失敗就停止」會讓 100 個以上持續失敗的使用者擋住其他人。）

- [x] **Step 4: 確認測試通過**

Run: `cd server && go test -count=1 ./internal/flow/account/`
Expected: PASS

- [x] **Step 5: Commit**

```bash
git add server/internal/flow/account
git commit -m "Add the account flow for deletion, cancellation, and purge"
```

### Task 5: API、handler 與 apisrv

**Files:**
- Modify: `api/openapi.yaml`，再 `make gen`（commit `server/internal/api/gen/` 和 `apps/mobile/src/api/gen/`）
- Modify: `server/internal/handler/auth.go`、`handler.go`、`router.go`、`handler_test.go`
- Modify: `server/cmd/apisrv/main.go`

**Interfaces:**
- Consumes: Task 4 的 `account.Service`、Task 3 的 `auth.ErrAccountPendingDeletion`（執行後修訂）
- Produces: `handler.NewRouter(cfg Config, authSvc *auth.Service, designerSvc *designer.Service, accountSvc *account.Service) (http.Handler, error)`

- [x] **Step 1: 改規格並產生程式碼**

依 spec §2：
- `POST /v1/me/deletion`：`operationId: requestAccountDeletion`、tag `auth`、`security: bearerAuth`、body `DeletionRequest`（`required: [password]`、`password: string`）、200 `AccountDeletion`（`required: [scheduledAt]`、`scheduledAt: string, format: date-time`）、default `Problem`。
- `POST /v1/auth/deletion/cancel`：`operationId: cancelAccountDeletion`、tag `auth`、不需要登入、body `DeletionCancel`（`required: [cancelToken]`）、200 `AuthResult`、default `Problem`。
- `Problem` 加選填 `deletionScheduledAt`（date-time）、`deletionCancelToken`（string），description 寫明只在 `ACCOUNT_PENDING_DELETION` 時有值。

Run: `make gen && make breaking`
Expected: 產生成功；沒有破壞性變更。

- [x] **Step 2: 寫失敗的 handler 測試**

`handler_test.go`（httptest，沿用既有的 helper）：
- 申請刪除：未登入 → 401 `UNAUTHENTICATED`；body 沒有 `password` → 400 `BAD_REQUEST`；密碼錯誤 → 422 `INVALID_PASSWORD`；成功 → 200，`scheduledAt` 是現在加 14 天（容許幾秒誤差）；同一個 token 之後打 `GET /v1/me` → 401。
- 登入刪除中的帳號 → 403，`Content-Type: application/problem+json`，`code` 是 `ACCOUNT_PENDING_DELETION`，帶 `deletionScheduledAt`、`deletionCancelToken`。
- 取消刪除：用上一步的憑證 → 200 `AuthResult`，`user.isDesigner` 正確，token 可以打 `/v1/me`；再用一次 → 401 `INVALID_CANCEL_TOKEN`。

- [x] **Step 3: 實作**

- `RequestAccountDeletion`、`CancelAccountDeletion` 呼叫 `account.Service`；`CancelAccountDeletion` 的 `isDesigner` 呼叫 `designer.Service.IsDesigner`。
- `Login`（執行後修訂）：handler 不另寫分支，錯誤照舊交給既有的錯誤處理；`problem.go` 把 `apperr.Error` 的 `Extensions` 併進 problem（status 403，帶兩個擴充欄位）。
- `cmd/apisrv` 組裝 `account.NewService` 傳給 `NewRouter`；既有測試的 `NewRouter` 呼叫一起更新。

- [x] **Step 4: 確認測試通過**

Run: `cd server && go test -count=1 ./internal/handler/ && cd .. && make check-gen`
Expected: PASS

- [x] **Step 5: Commit**

```bash
git add api/openapi.yaml server apps/mobile/src/api/gen
git commit -m "Add the account deletion and cancellation API"
```

### Task 6: River worker 與文件

**Files:**
- Create: `server/internal/platform/river/river.go`、`river_test.go`
- Create: `server/internal/worker/account.go`、`account_test.go`
- Create: `server/cmd/worker/main.go`
- Modify: `server/internal/platform/db/db.go`（加 `Pool()`）
- Modify: `Makefile`（`worker` 目標）、`CLAUDE.md`、`docs/tech-stack.md`

**Interfaces:**
- Consumes: Task 4 的 `account.Service`、`account.PurgeArgs`
- Produces:
  - `(*db.DB).Pool() *pgxpool.Pool`
  - `platform/river`：`NewClient(d *db.DB, workers *river.Workers, periodic []*river.PeriodicJob) (*river.Client[pgx.Tx], error)`（package 名稱 `river` 和上游相同，import 上游時用別名）；client 的 queue 是 `river.QueueDefault`、`MaxWorkers: 10`
  - `worker.AccountPurge`：`river.Worker[account.PurgeArgs]` 的實作，`Work` 呼叫 `account.Purge(ctx, time.Now())`，回傳它的錯誤
  - `worker.PeriodicJobs() []*river.PeriodicJob`：一個 `AccountPurge`，`river.PeriodicInterval(24 * time.Hour)`，`RunOnStart: true`
  - 執行後修訂：`AccountPurge` 實作 `Timeout`，回傳 30 分鐘；`cmd/worker` 組裝 `account.NewService` 時停頓傳 100ms

- [x] **Step 1: 寫失敗的測試**

- `worker/account_test.go`：建立一個到期的使用者 → 直接呼叫 `(&AccountPurge{…}).Work(ctx, &river.Job[account.PurgeArgs]{})` → 使用者被刪除。
- `platform/river/river_test.go`：`NewClient` 能用 `dbtest` 的資料庫建立 client，`Start` 後 `Stop` 沒有錯誤（確認 River 的表由 migration 建好）。
- `worker` 測試確認 `PeriodicJobs()` 只有一個 job。

- [x] **Step 2: 確認測試失敗**

Run: `cd server && go test ./internal/worker/ ./internal/platform/river/`
Expected: FAIL

- [x] **Step 3: 實作**

`cmd/worker`：讀 `DATABASE_URL`、`REDIS_URL`（缺少時錯誤訊息比照 `cmd/apisrv`），組裝 `auth`、`designer`、`account`、River client，`Start` 後等 `SIGINT`／`SIGTERM` 再 `Stop`。`go get github.com/riverqueue/river@v0.51.2 github.com/riverqueue/river/riverdriver/riverpgxv5@v0.51.2`。

`Makefile`：

```make
## 啟動背景工作（先 make db-up、make migrate）
worker:
	cd server && go run ./cmd/worker
```

並加進 `.PHONY`。

- [x] **Step 4: 文件**

- `CLAUDE.md`「資料庫」加外鍵規則（spec §3.1 的四點）。
- `CLAUDE.md`「後端分層」加隱藏規則（spec §3.6：顯示使用者內容的領域在自己的表存隱藏狀態，提供 `HideUser`、`UnhideUser`，由 `account` 放進傳給 `auth` 的函式，在同一個交易裡設定；查詢只看自己的欄位）。
- `CLAUDE.md` 常用指令附近補上 `make worker`。
- `docs/tech-stack.md` 第 4 節依 spec §6。

- [x] **Step 5: 全部驗證**

Run: `make db-up && make migrate && make check-gen && make test && make breaking`
Expected: 全部通過。

手動：`make api`（`PORT` 用沒被占用的 port）和 `make worker` 同時啟動，用 curl 註冊 → 申請刪除 → 登入看到 403 → 取消 → 登入成功；把某個測試帳號的 `deletion_scheduled_at` 用 psql 改成過去的時間，重啟 `make worker`，確認帳號被刪除（啟動時會執行一次）。結果寫進報告。

- [x] **Step 6: Commit**

```bash
git add server Makefile CLAUDE.md docs/tech-stack.md
git commit -m "Run the account purge as a daily River job"
```

---

## App 部分（Task 7–8）

> server PR 合併後，從更新後的 main 開 `.worktrees/account-deletion-app`（分支 `feat/account-deletion-app`）。

### Task 7: auth feature 的刪除與取消

**Files:**
- Modify: `apps/mobile/src/api/fetcher.ts`（`ApiError` 帶 problem 本文）
- Create: `apps/mobile/src/features/auth/pendingDeletion.ts`（Zustand，不持久化）
- Modify: `apps/mobile/src/features/auth/hooks/useAuthActions.ts`、`errors.ts`
- Create: `apps/mobile/src/features/auth/components/DeleteAccountForm.tsx`（M6）、`PendingDeletionNotice.tsx`（M7）
- Create: `apps/mobile/src/lib/date.ts`、`apps/mobile/src/features/auth/deletionDates.ts`（執行後修訂）
- Test: 各檔案對應的 `.test.ts(x)`

**Interfaces:**
- Produces:
  - `ApiError` 新增 `problem: Record<string, unknown> | undefined`（fetcher 把解析後的本文傳進去）
  - `usePendingDeletion`：`{ pending: { scheduledAt: string; cancelToken: string } | null; setPending(p): void; clear(): void }`
  - `useSignIn` 收到 `ACCOUNT_PENDING_DELETION` 時呼叫 `setPending`（從 `error.problem` 取 `deletionScheduledAt`、`deletionCancelToken`）
  - `useRequestAccountDeletion()`：成功後呼叫 `signOut()`
  - `useCancelAccountDeletion()`：成功後 `signIn(token)`、`clear()`
  - `formatDate(iso: string): string` → `YYYY 年 M 月 D 日`（裝置時區），在 `lib/date.ts`
  - `requestDateOf(scheduledAt: string): string` = 減 14 天後的 `formatDate`，和 14 天常數放在 `features/auth/deletionDates.ts`（執行後修訂：刪除帳號專屬的規則不放 `lib/`）
  - `errors.ts` 新增 `INVALID_PASSWORD: '密碼不正確'`、`INVALID_CANCEL_TOKEN: '請重新登入'`
  - `DeleteAccountForm` props：`{ header?: ReactNode; onCancel: () => void }`（執行後修訂：送出成功後由保護路由導覽）
  - `PendingDeletionNotice` props：`{ scheduledAt: string }`（執行後修訂：導覽交給保護路由和 `pending`）

- [x] **Step 1: 寫失敗的測試**

- `fetcher`：錯誤回應的本文出現在 `error.problem`。
- `useSignIn`：403 `ACCOUNT_PENDING_DELETION` → `usePendingDeletion` 有值；token 沒有存。
- `useRequestAccountDeletion`：200 → 狀態變 `signedOut`；422 → 狀態不變。
- `useCancelAccountDeletion`：200 → `signedIn`、`pending` 清空；401 `INVALID_CANCEL_TOKEN` → 狀態仍是 `signedOut`。
- `formatDate('2026-12-25T03:00:00Z')` 在 `Asia/Taipei` → `2026 年 12 月 25 日`；`requestDateOf` 同一個時間 → `2026 年 12 月 11 日`。
- `DeleteAccountForm`：顯示 spec §4.2 的所有文案和六項清單；密碼空白時不送出；422 顯示「密碼不正確」；按「取消」呼叫 `onCancel`。
- `PendingDeletionNotice`：標題和說明帶入兩個日期；「取消刪除並登入」成功後狀態變 `signedIn`、`pending` 清空；`INVALID_CANCEL_TOKEN` 顯示「請重新登入」，按「好」後清掉 `pending`；「維持刪除」清掉 `pending`。（執行後修訂）

- [x] **Step 2: 確認測試失敗**

Run: `pnpm --filter mobile test -- features/auth api lib`
Expected: FAIL

- [x] **Step 3: 實作**

版面照畫布 M6、M7（標題、說明、卡片、按鈕位置與顏色；刪除按鈕 `#B4234F`），沿用 `AuthForm` 和 designer 頁面的鍵盤行為與樣式 token。

- [x] **Step 4: 確認測試通過**

Run: `pnpm --filter mobile typecheck && pnpm --filter mobile test --ci`
Expected: PASS

- [x] **Step 5: Commit**

```bash
git add apps/mobile/src
git commit -m "Add account deletion and cancellation to the auth feature"
```

### Task 8: 頁面、入口與模擬器驗證

**Files:**
- Create: `apps/mobile/src/app/account/delete.tsx`、`apps/mobile/src/app/(auth)/pending-deletion.tsx`
- Modify: `apps/mobile/src/app/index.tsx`（「刪除帳號」按鈕放在登出旁）、`apps/mobile/src/app/(auth)/login.tsx`（`pending` 有值時導到 `pending-deletion`）、`apps/mobile/src/app/_layout.tsx`（`account/delete` 放在 signedIn 保護下）
- Test: `apps/mobile/src/__tests__/account-deletion.test.tsx`

- [x] **Step 1: 寫失敗的測試**

頁面整合測試：首頁按「刪除帳號」到 M6 → 輸入密碼送出 → 回到登入頁；登入回 403 → 顯示 M7 和日期；「維持刪除」→ 回登入頁；再登入 →「取消刪除並登入」→ 首頁。

- [x] **Step 2: 確認測試失敗**

Run: `pnpm --filter mobile test -- __tests__/account-deletion`
Expected: FAIL

- [x] **Step 3: 實作頁面和入口**

- [x] **Step 4: 確認測試通過**

Run: `pnpm --filter mobile typecheck && pnpm --filter mobile test --ci`
Expected: PASS

- [x] **Step 5: 模擬器驗證**

本機 API 和 Metro（`EXPO_PUBLIC_API_URL` 指向本機 API）：註冊 → 首頁「刪除帳號」→ 輸入密碼 → 回到登入頁 → 登入看到 M7 → 維持刪除 → 再登入 → 取消刪除並登入 → 首頁。每一步截圖，給 PR 使用。

- [x] **Step 6: Commit**

```bash
git add apps/mobile/src
git commit -m "Add the account deletion pages and the home entry"
```

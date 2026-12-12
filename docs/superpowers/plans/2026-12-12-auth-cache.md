# auth 的 Redis 存取層與 logtest Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把 auth 的 Redis 操作集中到 `cache.go`，寫下「Redis 只放可遺失資料」的規則，並把四份測試 log 擷取換成 `logtest.Capture`（行為不變）；再加每個請求一行的 access log。

**Architecture:** auth 內新增未匯出的 `cache` 型別，service 只呼叫有業務意義的方法；新增測試用的 `platform/logtest`。

**Tech Stack:** Go 1.27、go-redis v9.24、slog

**Spec:** `docs/superpowers/specs/2026-12-12-auth-cache-design.md`

## Global Constraints

- 行為不變：API、Redis key 格式（`login_fail:<email>`、`user_sessions:<user id>`、`deletion_cancel:<sha256 hex>`）、期限（30 天、10 分鐘、15 分鐘）、錯誤都不變；既有測試的斷言不改（只改它們呼叫的 helper 或建構方式）。
- 雜湊留在 service；`cache` 收到的永遠是已雜湊的值。
- `cache` 和 `logtest` 的方法簽名照 spec 逐字使用。
- 分層以 `CLAUDE.md` 為準；`platform/logtest` 不 import 任何領域。
- commit 訊息只寫變更內容，不加署名行。
- 完成前：`make db-up`、`make check-gen`、`make test`。
- access log 不記 query string、header、body。

## Review Focus

- service 裡不能再出現 `s.redis.`、Redis key 字串或期限常數（Task 1 用 grep 確認）。
- `takeCancelToken` 仍是一次性（GETDEL），並行取消同一張憑證仍只成功一次（既有並行測試必須照樣通過）。
- 交易提交後才處理 Redis 的順序不變（既有「提交後請求中斷」測試照樣通過）。
- `logtest.Capture` 還原 `slog`、`log` 的 writer 和 flags（Task 2 的測試）。

---

### Task 1: auth 的 `cache` 與文件

**Files:**
- Create: `server/internal/domain/auth/cache.go`、`cache_test.go`
- Modify: `server/internal/domain/auth/service.go`、`service_session.go`、`service_deletion.go`
- Modify: `CLAUDE.md`、`docs/tech-stack.md`

**Interfaces:**
- Produces: spec §1 的 `cache` 方法（未匯出）。

- [x] **Step 1:** 寫 `cache_test.go`（`redistest`）：每個方法的行為（key 寫在哪、期限、`touchSession` 延長期限且不存在回 false、`takeCancelToken` 第二次回 false、`deleteAllSessions` 只刪該使用者）。
- [x] **Step 2:** 確認測試失敗（`cache` 未定義）。
- [x] **Step 3:** 實作 `cache.go`，service 改用它；key 函式和期限常數搬進 `cache.go`。
- [x] **Step 4:** `grep -n 's\.redis\.' server/internal/domain/auth/service*.go` 沒有結果；`cd server && go test -count=1 -race ./internal/domain/auth/ ./internal/handler/ ./internal/flow/...` 通過。
- [x] **Step 5:** 文件依 spec §1「文件」。
- [x] **Step 6:** Commit：`Move auth's Redis access into a cache type and document that Redis data may be lost`

### Task 2: `platform/logtest`

**Files:**
- Create: `server/internal/platform/logtest/logtest.go`、`logtest_test.go`
- Modify: `server/internal/handler/validate_test.go`、`server/internal/platform/river/river_test.go`、`server/internal/worker/account_test.go`、`server/internal/flow/account/account_test.go`

**Interfaces:**
- Produces: `logtest.Capture(t *testing.T) *bytes.Buffer`、`logtest.CaptureTo(t *testing.T, w io.Writer)`（執行時修訂：給需要自訂 writer 的測試）

- [x] **Step 1:** `logtest_test.go`：Capture 後 `slog.Info` 和 `log.Print` 都寫進 buffer；在子測試裡呼叫，子測試結束後 `slog.Default()`、`log.Writer()`、`log.Flags()` 都恢復原值。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作，四處改用 `logtest.Capture` 或 `logtest.CaptureTo`（需要自訂 writer 時），刪掉各自的 helper。
- [x] **Step 4:** `grep -rn 'slog.SetDefault' server --include=*_test.go` 只剩 `logtest`；`cd server && go test -count=1 ./...` 通過。
- [x] **Step 5:** Commit：`Share test log capture through platform/logtest`

### Task 3: access log（執行後新增：使用者要求加在這個 PR）

**Files:**
- Create: `server/internal/handler/accesslog.go`、`accesslog_test.go`
- Modify: `server/internal/handler/router.go`、`CLAUDE.md`

**Interfaces:**
- Consumes: `logtest.Capture(t *testing.T) *bytes.Buffer`（Task 2）
- Produces: `func accessLog(next http.Handler) http.Handler`（未匯出）

- [ ] **Step 1:** `accesslog_test.go`（用 `logtest.Capture`）：
  - 包住寫 201 和 `"ok"` 的 handler、前面掛 `middleware.RequestID`，打 `POST /v1/x?token=secret` → 恰好一筆 `msg=request`，含 `method=POST`、`path=/v1/x`、`status=201`、`bytes=2`、`duration=`、非空的 `request_id`；整段 log 不含 `secret`。
  - handler 什麼都不寫 → `status=200`。
  - `RequestID → accessLog → Recoverer →` 會 panic 的 handler → `status=500`。
  - 經過 `NewRouter`：`POST /v1/auth/login` 送不合法的 JSON → access log 有 `status=400`。
- [ ] **Step 2:** 確認失敗。
- [ ] **Step 3:** 實作 `accessLog`，router 改成 `r.Use(middleware.RequestID, accessLog, middleware.Recoverer, validator)`；`CLAUDE.md` 後端分層「錯誤」之後加一條：「**log**：每個請求由 `handler` 的 access log 寫一行（method、path、status、bytes、耗時、request id），不記 query、header、body。」
- [ ] **Step 4:** `cd server && go vet ./... && go test -count=1 ./...` 通過。
- [ ] **Step 5:** Commit：`Log one line per API request`


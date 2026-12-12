# auth 的 Redis 存取層與測試 log 擷取

> 日期：2026-12-12
> 狀態：設計確定

只改 server 端。前兩件是行為不變的整理，都是刪除帳號（PR #9）審查和討論後留下的；第三件是使用者要求加在同一個 PR 的 access log。

## 1. Redis 只放可以遺失的資料，存取集中到 `cache`

**為什麼**：auth 的 Redis 操作（指令、key 格式、期限）散在 `service.go`、`service_session.go`、`service_deletion.go`，讀業務流程時要同時看懂儲存細節。`store.go` 只放 bun 查詢，Redis 沒有對應的地方。

**規則（使用者決定）**：放在 Redis 的資料遺失了也能接受；遺失時要往安全的方向失敗（例如登出、要求重試），不能造成資料錯誤或權限錯誤。必須保留的資料放 Postgres。因此 Redis 的存取層叫 `cache`，部署不開持久化。

auth 目前的三種資料都符合：session 遺失 → 登出；取消憑證遺失 → 重新登入取得新的；登入失敗計數遺失 → 次數歸零（15 分鐘的時間窗本來就會歸零）。

**做法**

- `server/internal/domain/auth/cache.go`：`type cache struct { redis *redis.Client }`，只給同 package 使用。key 格式（`login_fail:`、`user_sessions:`、`deletion_cancel:`）和期限（session 30 天、取消憑證 10 分鐘、失敗計數 15 分鐘）都搬進來。
- 方法（名稱表達業務意義，不露出 Redis 指令）：
  - `recordLoginFailure(ctx, email string) (int64, error)`、`clearLoginFailures(ctx, email string) error`
  - `saveSession(ctx, userID uuid.UUID, field, createdAt string) error`、`touchSession(ctx, userID uuid.UUID, field string) (bool, error)`、`deleteSession(ctx, userID uuid.UUID, field string) error`、`deleteAllSessions(ctx, userID uuid.UUID) error`
  - `saveCancelToken(ctx, hash string, userID uuid.UUID) error`、`takeCancelToken(ctx, hash string) (uuid.UUID, bool, error)`（不存在回 `false`）
- 雜湊（`sha256` 成 hex）留在 service：service 拆 token、算雜湊，再交給 `cache`，「Redis 只存雜湊」這條規則留在 service 裡看得到。
- `Service` 不再直接持有 `*redis.Client`，改持有 `*cache`；`NewService` 簽名不變。
- 登入失敗計數的上限判斷（`maxLoginFailures`）留在 service，那是業務規則。Login 和申請刪除仍各自寫自己的順序（使用者決定：兩處重複先不抽）。

**文件**

- `CLAUDE.md`「後端分層」的領域 package：檔案加上 `cache.go`（Redis 操作，只給同 package 使用），並寫上上面的規則。
- `docs/tech-stack.md` 第 4 節：Redis 的資料可能遺失，不開持久化。
- `docs/tech-stack.md` 錯誤格式那一行：`type` 固定 `about:blank`，錯誤種類看 `code`，`title` 是給人看的中文說明（使用者決定：維持 `about:blank`，等開放第三方 API 再考慮每個 `code` 一個 `type` URI）。

## 2. 測試的 log 擷取：`platform/logtest`

**為什麼**：測試要檢查寫出的 log 時，要把 `slog.Default()` 換成寫進 buffer 的版本並在測完還原；`slog.SetDefault` 也會改掉 `log` package 的輸出，所以 `log` 的 writer 和 flags 也要還原。這段程式已經有四份（`handler/validate_test.go`、`platform/river/river_test.go`、`worker/account_test.go`、`flow/account/account_test.go` 的 `setLog`），超過使用者定的「第三次再抽」。

**做法**：`server/internal/platform/logtest/logtest.go`，`func Capture(t *testing.T) *bytes.Buffer`，以及給需要自訂 writer 的測試用的 `func CaptureTo(t *testing.T, w io.Writer)`（`Capture` 呼叫它），註解寫明會改動全域 logger、不能和 `t.Parallel()` 併用。四處都改用它。

## 3. 每個請求一行 access log

**為什麼**：`make api` 執行時只有啟動那一行和 400、500 的 log，App 打了哪些請求、拿到什麼狀態都看不到；開發時看不到 App 的行為，上線後也沒有請求紀錄可查。

**做法**：
- `server/internal/handler/accesslog.go`：`func accessLog(next http.Handler) http.Handler`，用 chi 的 `middleware.NewWrapResponseWriter` 取得狀態碼和寫出的位元組數。
- 每個請求結束時寫一筆 `slog.InfoContext(ctx, "request", ...)`，欄位：`method`、`path`（`r.URL.Path`）、`status`、`bytes`、`duration_ms`（毫秒，`float64`，例如 `0.367`；使用者要求，JSON 裡 `time.Duration` 是難讀的奈秒整數；worker 的 `account purge finished` 也一樣）；`request_id` 由 logger 加上（見下一小節）。handler 沒寫狀態碼時記 200；panic 中斷（例如 `http.ErrAbortHandler`，`Recoverer` 會再丟出）而沒寫狀態碼時記 500，所以 log 用 `defer` 寫。等級一律 Info；500 的錯誤內容仍由 `problem.go` 另外以 Error 記錄。
- 不記 query string、header、body：裡面可能有密碼、token、取消憑證。
- 順序：`r.Use(middleware.RequestID, accessLog, recoverPanic, validator)`（`recoverPanic` 取代 chi 的 `Recoverer`，見下一小節）。放在 panic 處理的外層，panic 變成的 500 也會記到；放在驗證外層，驗證擋下的 400 也會記到。
- `CLAUDE.md` 後端分層的「錯誤」之後加一條：每個請求由 handler 的 access log 寫一行，不記 query、header、body。

### 所有請求內的 log 都帶 `request_id`（使用者要求）

**為什麼**：只有 access log 有 `request_id` 時，`bad request`、`internal error`、panic 這些 log 對不回是哪個請求。

**做法**：
- `server/internal/platform/logctx/logctx.go`：`func NewHandler(next slog.Handler) slog.Handler`。`Handle` 從 context 取 `middleware.GetReqID(ctx)`，有值就加上 `request_id` 屬性；`WithAttrs`、`WithGroup` 回傳仍會加 `request_id` 的 handler。
- `logctx.New(w io.Writer) *slog.Logger` 回傳 JSON 格式（`slog.NewJSONHandler`）並包上 `NewHandler` 的 logger（使用者要求 JSON，log 平台可以直接解析欄位）。`cmd/apisrv` 和 `cmd/worker` 啟動時 `slog.SetDefault(logctx.New(os.Stderr))`；測試的 `logtest` 維持 text 格式，測試檢查的是欄位；worker 沒有請求，不會有 `request_id`，但用同一種 logger 讓格式一致。
- `accessLog` 不再自己加 `request_id`，改由 logger 加上。
- `logtest.CaptureTo` 也包上 `logctx.NewHandler`，測試看到的 log 和正式執行時一樣。
- 換掉 chi 的 `Recoverer`：它印 panic stack 時直接寫 stderr，不經過 slog。改成 `handler/recover.go` 的 `recoverPanic`：`slog.ErrorContext(ctx, "panic", "panic", 值, "stack", 堆疊)`，回應用和其他錯誤相同的 500 problem（`code` 為 `INTERNAL`）；`http.ErrAbortHandler` 照 chi 的做法不記錄、直接再丟出。
- 請求內的 log 一律用 `slog.*Context` 並傳入請求的 context；寫進 `CLAUDE.md` 的 log 規則。

## 不做的事

- 不把 `*slog.Logger` 改成建構式注入（要改所有 service、River、middleware，現在不值得）。
- 不改任何 API、資料表或 Redis 的 key 格式；既有的 session 不受影響。
- access log 不做取樣、不排除特定路徑，也不記使用者 id（之後需要再加）。

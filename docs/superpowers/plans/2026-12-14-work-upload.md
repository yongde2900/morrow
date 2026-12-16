# 作品上傳與發布 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 設計師可以上傳 120 秒以內的直式影片並發布成作品，作品出現在設計師頁，任何登入的人都可以播放。

**Architecture:** 新增 `work` 領域（作品、風格標籤、影片事件、對帳）、`moderation` 領域（審核紀錄）和 `flow/enforcement`（管理員下架、恢復）。影片服務是 `work.VideoHost` interface，有 `platform/cloudflare`（Cloudflare Stream）和 `platform/localvideo`（tusd + ffmpeg）兩個實作，依 `VIDEO_HOST` 組裝。轉檔結果由 webhook 和每 5 分鐘的對帳工作送進同一個 `HandleVideoEvent`。App 新增 `features/work`：上傳表單、tus 上傳、設計師頁的作品分頁、播放頁。先做 server 部分（Task 1–11），開 server PR、CI 通過後，從 server 分支開 `feat/work-upload-app` 做 App 部分（Task 12–15）。

**Tech Stack:** Go（chi、oapi-codegen strict、bun、River + `riverdatabasesql`、`github.com/tus/tusd/v2`、`golang.org/x/text/unicode/norm`）、Postgres、ffmpeg/ffprobe（只有本機影片服務用）；Expo Router、TanStack Query（orval）、`expo-image-picker`、`expo-video`、`expo-video-thumbnails`、`tus-js-client`、Jest

**Spec:** `docs/superpowers/specs/2026-12-14-work-upload-design.md`（實作時以它為準；本計畫和它衝突時照 spec，並回報協調者）

## Global Constraints

- 影片：120 秒以內、直式（寬 < 高）；`sizeBytes` 1 byte 到 1 GiB（`VIDEO_TOO_LARGE`，413）；長度超過 120.5 秒判定 `too_long`；寬度 ≥ 高度判定 `not_vertical`。
- 作品狀態只有 `processing`、`failed`、`published`、`hidden`；`failure_reason` 只有 `transcode_failed`、`upload_expired`、`not_vertical`、`too_long`。
- 描述 0–300 字、最多 10 行，每一行用 `textutil.Normalize`（`INVALID_DESCRIPTION`）。標籤 1–5 個（`INVALID_TAGS`）；每個標籤 NFKC → 去掉開頭 `#` → `textutil.Normalize` → 英文轉小寫，1–20 字，不能含空白或 `#`（`INVALID_TAG`，`detail` 帶出是哪一個）；正規化後重複的合併。`coverTimeMs` 0–120,000（`INVALID_COVER_TIME`）。關聯服務必須是自己的（`SERVICE_NOT_FOUND`，404）。不是設計師或設計師已隱藏：`NOT_DESIGNER`（403）。其他驗證錯誤都是 422。
- 其他錯誤碼：`WORK_NOT_FOUND`（404）、`WORK_NOT_CANCELLABLE`（409）、`WORK_STATUS_CONFLICT`（409）、`PAYLOAD_TOO_LARGE`（413）。
- 長度以 rune 計。
- webhook 簽章：`Webhook-Signature: time=<unix>,sig1=<hex>`，HMAC-SHA256(secret, `<time>.<body>`)，時間差超過 5 分鐘拒絕；簽章錯誤回 401。
- 對帳：每 5 分鐘，`created_at` 超過 10 分鐘還是 `processing` 的作品，由舊到新最多 100 個；超過 24 小時改成 `failed`（`upload_expired`）並 `Delete`。
- 請求本文上限 1 MiB（413 `PAYLOAD_TOO_LARGE`，problem+json），`/dev/video/uploads/` 不套用。
- 規格只新增，向下相容。除了 `POST /webhooks/video` 和 `/dev/video/*`，新 API 都要登入。
- 分層以 `CLAUDE.md` 為準：`work` 只能 import `designer`、`auth`、`moderation`、`platform/*`；`moderation` 不 import 任何領域；`VideoHost` 的方法只用標準型別和 `cloudflare.Event`；`JobArgs` 放在 `work`，`Worker` 放在 `worker`。
- 外鍵：`works.designer_id` → `designers(user_id)` 不寫 `ON DELETE`；`works.service_id` → `designer_services(id)` `ON DELETE SET NULL`；外鍵欄位都要有索引。標籤存在 `works.tag_ids uuid[]`（依填寫順序），不另建關聯表。
- App 依賴方向：`features/work` 不 import `features/designer`，反之亦然；設計師頁的作品分頁由 `app/designers/[id].tsx` 組合。
- 一個 PR 只改一端：Task 1–11 是 server PR（含 `.gitignore`、`Makefile`、`.env.example`、`docs/tech-stack.md`、`docs/cloudflare-stream.md`），Task 12–15 是 App PR。
- commit 訊息只寫變更內容，不加署名行。
- 完成前：`make db-up`、`make check-gen`、`make test`；改到 App 時加跑 `pnpm --filter mobile lint`。
- 測試不需要 Cloudflare 帳號：Cloudflare API 一律用 `httptest` 假的；需要 `ffmpeg`、`ffprobe` 的測試在找不到時 `t.Skip`。

## Review Focus

- 同一個 webhook 送兩次、或 webhook 和對帳同時處理同一支作品：只排一次審核工作、狀態只轉一次（Task 6）。
- `CreateUpload` 失敗時作品和新建的標籤都不留下（Task 5）。
- webhook 的狀態更新和排工作在同一個交易：排工作失敗時狀態不變（Task 1、6）。
- 已下架、處理中、失敗的作品不出現在 `GET /v1/designers/{id}/works`、`GET /v1/works/{id}`，也不給 `coverUrl`、`playbackUrl`（Task 7、8）。
- 刪除中帳號的作品從公開清單消失，取消刪除後恢復；到期刪除時作品隨帳號刪除，影片由 commit 之後的 `work_delete_video` 工作刪除並重試（Task 11）。
- 簽章：錯誤的 secret、過期時間、缺 header、格式錯誤都回 401；不洩漏 secret 到 log（Task 3、8）。

---

## Server 部分

### Task 1: 在交易裡排 River 工作

**Files:**
- Modify: `server/internal/platform/db/tx.go`、`tx_test.go`、`server/internal/platform/river/river.go`、`river_test.go`、`server/go.mod`、`go.sum`
- Modify: `CLAUDE.md`（「交易」那一項：把「目前……還不能在 `RunInTx` 裡排工作；第一次需要時先加……」改成「`platform/river` 的 `Inserter` 在 `RunInTx` 的交易裡排工作」）

**Interfaces:**
- Produces:
  - `func SQLTx(ctx context.Context) (*sql.Tx, bool)`（`platform/db`）：取出 `RunInTx` 放進 context 的 `bun.Tx` 底下的 `*sql.Tx`（`bun.Tx` 的 `Tx` 欄位）
  - `type Inserter struct`（`platform/river`）、`func NewInserter(d *db.DB) (*Inserter, error)`：用 `riverdatabasesql.New(d.Bun().DB)` 建立只排工作、不執行工作的 River client（`Config` 不設 `Queues`、`Workers`）
  - `func (i *Inserter) InsertTx(ctx context.Context, args upstream.JobArgs, opts *upstream.InsertOpts) error`：從 ctx 取 `*sql.Tx` 排工作；ctx 裡沒有交易時回傳錯誤（`river: InsertTx needs a transaction in ctx`），不自己開交易

- [x] **Step 1:** 測試：
  - `tx_test.go`：`RunInTx` 裡 `SQLTx` 回傳 `ok == true` 且和交易同一條連線（在交易裡 `INSERT` 一列後用 `*sql.Tx` 查得到）；交易外 `ok == false`。
  - `river_test.go`：用 `dbtest.New(t)`，定義測試用的 `testArgs{}`（`Kind() == "test_insert_tx"`）。`RunInTx` 裡 `InsertTx` 後 fn 回傳 `nil` → `river_job` 有一列 `kind = 'test_insert_tx'`；fn 回傳錯誤 → 沒有這一列；交易外呼叫 `InsertTx` 回傳錯誤。
- [x] **Step 2:** `cd server && go test ./internal/platform/...` 確認失敗。
- [x] **Step 3:** `cd server && go get github.com/riverqueue/river/riverdriver/riverdatabasesql@v0.51.2`（版本和 `river` 相同），實作。
- [x] **Step 4:** `make db-up && cd server && go vet ./... && go test -count=1 ./internal/platform/...` 通過。
- [x] **Step 5:** Commit：`Insert River jobs inside the request transaction`

### Task 2: 請求本文大小上限

**Files:**
- Create: `server/internal/handler/bodylimit.go`、`bodylimit_test.go`
- Modify: `server/internal/handler/router.go`

**Interfaces:**
- Produces: `func limitBody(max int64, skipPrefix string) func(http.Handler) http.Handler`；router 用 `limitBody(1<<20, "/dev/video/uploads/")`，掛在 `validator` 之前（`r.Use(middleware.RequestID, accessLog, recoverPanic, limitBody(...), validator)`）

- [x] **Step 1:** 測試（`httptest`，直接包一個回 200 的 handler）：
  - `Content-Length` 超過 1 MiB → 413，`Content-Type: application/problem+json`，`code == "PAYLOAD_TOO_LARGE"`，下一層沒被呼叫。
  - 沒有 `Content-Length`（chunked）、實際超過 1 MiB → 同上。
  - 剛好 1 MiB → 200，下一層讀到完整本文。
  - 路徑以 `/dev/video/uploads/` 開頭、本文 2 MiB → 200。
  - 用 `newServer(t)` 打 `POST /v1/auth/register` 帶 2 MiB 本文 → 413 `PAYLOAD_TOO_LARGE`（不是 400）。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作：`Content-Length > max` 直接回 413；否則用 `io.ReadAll(io.LimitReader(r.Body, max+1))`，讀到超過 `max` 回 413，沒超過就把本文換成 `bytes.NewReader` 交給下一層。錯誤用 `writeProblem(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "請求內容太大")`。
- [x] **Step 4:** `cd server && go vet ./... && go test -count=1 ./internal/handler/...` 通過。
- [x] **Step 5:** Commit：`Reject request bodies larger than 1 MiB`

### Task 3: Cloudflare Stream 客戶端、webhook 簽章、`make stream-webhook`

**Files:**
- Create: `server/internal/platform/cloudflare/stream.go`、`stream_test.go`、`webhook.go`、`webhook_test.go`、`server/cmd/stream-webhook/main.go`、`main_test.go`、`docs/cloudflare-stream.md`
- Modify: `Makefile`（`stream-webhook` 目標、`.PHONY`；`export` 加上 `VIDEO_HOST LOCAL_VIDEO_DIR LOCAL_VIDEO_BASE_URL CLOUDFLARE_ACCOUNT_ID CLOUDFLARE_STREAM_TOKEN CLOUDFLARE_STREAM_CUSTOMER_CODE CLOUDFLARE_STREAM_WEBHOOK_SECRET`）、`.env.example`（上面七個變數的註解範例，不放真的值，註明 `VIDEO_HOST` 是 `local` 或 `cloudflare`）

**Interfaces:**
- Produces（`platform/cloudflare`）：
  - `type Event struct { VideoID string; Ready, Failed bool; Duration time.Duration; Width, Height int }`
  - `var ErrVideoNotFound = errors.New("cloudflare: video not found")`
  - `type StreamConfig struct { AccountID, Token, CustomerCode string; APIBase string }`（`APIBase` 空字串時用 `https://api.cloudflare.com/client/v4`，測試填 `httptest` 的網址）
  - `func NewStream(cfg StreamConfig, client *http.Client) *Stream`
  - `func (s *Stream) CreateUpload(ctx context.Context, sizeBytes int64, maxDuration time.Duration) (videoID, uploadURL string, err error)`
  - `func (s *Stream) SetPublic(ctx context.Context, videoID string, public bool) error`
  - `func (s *Stream) Delete(ctx context.Context, videoID string) error`
  - `func (s *Stream) Status(ctx context.Context, videoID string) (Event, error)`
  - `func (s *Stream) PlaybackURL(videoID string) string`、`func (s *Stream) ThumbnailURL(videoID string, at time.Duration) string`
  - `func (s *Stream) SetWebhook(ctx context.Context, notificationURL string) (secret string, err error)`（給 `cmd/stream-webhook`）
  - `func ParseWebhook(header, body []byte, secret string, now time.Time) (Event, error)`；`var ErrInvalidSignature = errors.New("cloudflare: invalid webhook signature")`
  - `func SignWebhook(body []byte, secret string, now time.Time) string`：回傳 `Webhook-Signature` header 的值（給 `localvideo` 和測試）
- Produces（`cmd/stream-webhook`）：`func run(ctx context.Context, args []string, setter webhookSetter, envPath string, out io.Writer) error`，`type webhookSetter interface { SetWebhook(ctx context.Context, notificationURL string) (string, error) }`

- [x] **Step 1:** 測試：
  - `stream_test.go`（`httptest` 假的 Cloudflare API，驗證送出的 method、path、header、本文）：
    - `CreateUpload(ctx, 5_000_000, 120*time.Second)`：`POST /accounts/acc/stream?direct_user=true`，`Authorization: Bearer tok`、`Tus-Resumable: 1.0.0`、`Upload-Length: 5000000`、`Upload-Metadata` 解 base64 後含 `maxDurationSeconds 120`、`requiresignedurls`、`expiry`（RFC 3339，約 6 小時後）；回應 `Location` 和 `stream-media-id` header → 回傳 `uploadURL`、`videoID`。API 回 4xx → 回傳錯誤。
    - `SetPublic(ctx, "v1", true)`：`POST /accounts/acc/stream/v1`，本文 `{"requireSignedURLs":false}`；`false` → `true`。
    - `Delete`：`DELETE /accounts/acc/stream/v1`；404 → `nil`；500 → 錯誤。
    - `Status`：回應 `{"result":{...}}` 四種情況：`readyToStream: true` + `status.state: "ready"` → `Ready`，帶 `duration: 12.5`、`input.width: 1080`、`input.height: 1920` → `Duration == 12500*time.Millisecond`、寬高；`status.state: "error"` → `Failed`；`status.state: "inprogress"` → 兩個都 false；404 → `ErrVideoNotFound`。
    - `PlaybackURL("v1") == "https://customer-cc.cloudflarestream.com/v1/manifest/video.m3u8"`；`ThumbnailURL("v1", 1500*time.Millisecond) == "https://customer-cc.cloudflarestream.com/v1/thumbnails/thumbnail.jpg?time=1.5s"`。
    - `SetWebhook`：`PUT /accounts/acc/stream/webhook`，本文 `{"notificationUrl":"https://x.example/webhooks/video"}`，回傳 `result.secret`。
  - `webhook_test.go`：用 `SignWebhook` 產生的 header → `ParseWebhook` 成功並解析出和 `Status` 相同的欄位對應；錯誤的 secret、本文被改、時間差 5 分 1 秒（往前和往後）、沒有 header、`time=abc`、少了 `sig1` → `ErrInvalidSignature`；簽章對但本文不是 JSON → 非 `ErrInvalidSignature` 的錯誤。
  - `cmd/stream-webhook/main_test.go`（fake setter、`t.TempDir()` 裡的 `.env`）：`run(ctx, []string{"https://x.trycloudflare.com"}, …)` → setter 收到 `https://x.trycloudflare.com/webhooks/video`；`.env` 原本有 `CLOUDFLARE_STREAM_WEBHOOK_SECRET=old` → 換成新值，其他行不變；原本沒有這一行 → 加在最後；`out` 不含 secret，含「重啟」；setter 回錯誤 → `.env` 不變、回傳錯誤；沒有參數或網址不是 `https://` → 回傳用法錯誤。
- [x] **Step 2:** `cd server && go test ./internal/platform/cloudflare/... ./cmd/stream-webhook/...` 確認失敗。
- [x] **Step 3:** 實作。Cloudflare 的欄位依 spec「`platform/cloudflare`」和官方文件；`expiry` 的格式和上限有疑問時在註解寫出依據的文件網址。`ParseWebhook` 比對簽章用 `hmac.Equal`。`cmd/stream-webhook/main.go` 讀 `CLOUDFLARE_ACCOUNT_ID`、`CLOUDFLARE_STREAM_TOKEN`，`.env` 路徑是 repo 根目錄（make 從 `server/` 執行，所以傳 `../.env`）。Makefile：

  ```make
  ## 把 Cloudflare Stream 的 webhook 指向 url，並把新的 secret 寫進 .env：make stream-webhook url=https://xxx.trycloudflare.com（開發用）
  stream-webhook:
  	cd server && go run ./cmd/stream-webhook $(url)
  ```

  `docs/cloudflare-stream.md`：需要的四個變數和取得方式、一個帳號只能有一個 webhook、`PUT` 會換 secret、開發和正式各用一個帳號、本機步驟（`make api` → `cloudflared tunnel --url http://localhost:8080` → `make stream-webhook url=…` → 重啟 `make api`、`make worker`）、正式環境直接呼叫 API 並把 secret 放進部署平台。
- [x] **Step 4:** `cd server && go vet ./... && go test -count=1 ./internal/platform/cloudflare/... ./cmd/stream-webhook/...` 通過。
- [x] **Step 5:** Commit：`Add the Cloudflare Stream client and webhook verification`

### Task 4: 作品資料表與輸入驗證

**Files:**
- Create: `server/db/migrations/<時間>_create_works.tx.up.sql`、`.tx.down.sql`（`make migrate-create name=create_works`）、`server/db/migrations/<時間>_create_moderation_actions.tx.up.sql`、`.tx.down.sql`、`server/internal/domain/work/model.go`、`input.go`、`input_test.go`
- Modify: `server/db/migrations/migrations_test.go`、`docs/tech-stack.md`（`work` 的狀態改成這一輪的四個，註明 `pending_review` 在接自動審核時加入、`draft` 在作品管理那一輪加入）、`server/go.mod`（`golang.org/x/text` 改成直接依賴）

**Interfaces:**
- Produces（`domain/work`）：
  - `type Status string`：`StatusProcessing`、`StatusFailed`、`StatusPublished`、`StatusHidden`
  - `type FailureReason string`：`FailureTranscodeFailed`、`FailureUploadExpired`、`FailureNotVertical`、`FailureTooLong`
  - `type Work struct`（`bun:"table:works"`）：`ID`、`DesignerID uuid.UUID`、`VideoID string`、`Status Status`、`Description string`、`ServiceID *uuid.UUID`、`CoverTimeMS int`、`DurationMS, Width, Height *int`、`FailureReason *FailureReason`、`HiddenReason *string`、`OwnerHiddenAt *time.Time`、`CreatedAt time.Time`、`PublishedAt *time.Time`
  - `type StyleTag struct`（`bun:"table:style_tags"`）：`ID uuid.UUID`、`CategoryID string`、`Name string`、`CreatedAt time.Time`
  - `const CategoryHair = "hair"`
  - 錯誤：`ErrInvalidDescription`、`ErrInvalidTags`、`ErrInvalidTag`、`ErrInvalidCoverTime`（422）、`ErrVideoTooLarge`（413）、`ErrWorkNotFound`（404）、`ErrWorkNotCancellable`、`ErrWorkStatusConflict`（409），文字照 Global Constraints 的錯誤碼
  - `func normalizeDescription(s string) (string, error)`
  - `func normalizeTags(raw []string) ([]string, error)`：回傳正規化、去重、保留第一次出現順序的標籤；`INVALID_TAG` 用 `ErrInvalidTag.WithExtensions(map[string]any{"detail": <原本輸入的那個標籤>})`
  - `func normalizeTagQuery(q string) string`：和標籤相同的正規化，但不檢查長度和字元，給搜尋用
  - `func validateCoverTime(ms int) error`、`func validateSize(bytes int64) error`

- [x] **Step 1:** 測試：
  - `input_test.go`（table-driven）：
    - 描述：`""` 合法；`"  第一行\n第二行  "` → `"第一行\n第二行"`；300 字合法、301 字 → `ErrInvalidDescription`；11 行 → 錯；含 `\t` 或 `\x00` → 錯；含零寬字元的行去掉零寬字元。
    - 標籤：`["#層次剪", "層次剪"]` → `["層次剪"]`；`["ＡＢＣ"]`（全形）→ `["abc"]`；`["#Korean"]` → `["korean"]`；`[]` → `ErrInvalidTags`；6 個不同標籤 → `ErrInvalidTags`；`["層次 剪"]`、`["a#b"]`、`["#"]`、21 字 → `ErrInvalidTag` 且 `detail` 是原本那個字串；6 個但去重後 5 個 → 合法。
    - `coverTimeMs`：0、120000 合法；-1、120001 → `ErrInvalidCoverTime`。`sizeBytes`：1、1<<30 合法；0、1<<30+1 → `ErrVideoTooLarge`。
  - `migrations_test.go`：`works_service_id_fkey` 是 SET NULL（`n`）；`works_designer_id_fkey` 是 NO ACTION（`a`）；`works` 的 `designer_id`、`service_id`、`tag_ids`、`style_tags.category_id` 都有以它開頭的索引；`style_categories` 有 `hair`；`style_tags` 至少 15 個 `hair` 標籤；`works.status = 'draft'` 違反 CHECK（23514）；`moderation_actions` 存在且有 `(target_type, target_id)` 索引。原有的往返測試照樣通過。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作。migration 依 spec「資料」（`style_categories`、`style_tags`、`works`；`works` 的索引 `(designer_id, created_at DESC, id DESC)`、`service_id`、`(status, created_at)`、`tag_ids` 的 GIN 索引；`failure_reason` 加 CHECK）。初始標籤約 15 個台灣髮廊常見說法（層次剪、鎖骨髮、奶茶棕、霧感、挑染、羊毛捲、韓系、空氣瀏海……），名稱要符合 `normalizeTags` 的規則。`moderation_actions`（spec「下架和恢復」）放在自己的 migration：`id uuid PK`、`target_type text NOT NULL CHECK (target_type IN ('work'))`、`target_id uuid NOT NULL`（不設外鍵）、`action text NOT NULL CHECK (action IN ('hide','unhide'))`、`reason text`、`created_at timestamptz NOT NULL DEFAULT now()`。
- [x] **Step 4:** `make db-up && make migrate && cd server && go vet ./... && go test -count=1 ./db/... ./internal/domain/work/...` 通過。
- [x] **Step 5:** Commit：`Add the works, style tags and moderation actions tables`

### Task 5: 建立作品與取消上傳

**Files:**
- Create: `server/internal/domain/work/service.go`、`store.go`、`video.go`、`fake_test.go`、`service_test.go`
- Modify: `server/internal/domain/designer/service.go`、`service_items.go`、`store.go`、`service_test.go`、`service_items_test.go`

**Interfaces:**
- Consumes: Task 1 `river.Inserter`；Task 3 `cloudflare.Event`、`cloudflare.ErrVideoNotFound`；Task 4 的型別和驗證函式
- Produces（`domain/designer`）：
  - `func (s *Service) ActiveDesigner(ctx context.Context, userID uuid.UUID) (*Designer, error)`：不是設計師或 `hidden_at` 非 NULL → `ErrNotDesigner`
  - `func (s *Service) ServiceItemsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ServiceItem, error)`：不存在的 id 不在 map 裡
- Produces（`domain/work`）：
  - `type VideoHost interface { CreateUpload(ctx context.Context, sizeBytes int64, maxDuration time.Duration) (videoID, uploadURL string, err error); SetPublic(ctx context.Context, videoID string, public bool) error; Delete(ctx context.Context, videoID string) error; Status(ctx context.Context, videoID string) (cloudflare.Event, error); PlaybackURL(videoID string) string; ThumbnailURL(videoID string, at time.Duration) string }`（放在 `video.go`）
  - `const MaxDuration = 120 * time.Second`
  - `func NewService(d *db.DB, designerSvc *designer.Service, video VideoHost, inserter *river.Inserter) *Service`
  - `type CreateInput struct { Description string; Tags []string; ServiceID *uuid.UUID; CoverTimeMS int; SizeBytes int64 }`
  - `type Detail struct { Work Work; Tags []StyleTag; Service *designer.ServiceItem; Designer designer.Designer }`（`Tags` 依 `Work.TagIDs` 的順序）
  - `func (s *Service) Create(ctx context.Context, designerID uuid.UUID, in CreateInput) (detail *Detail, uploadURL string, err error)`
  - `func (s *Service) CancelUpload(ctx context.Context, designerID, workID uuid.UUID) error`
  - `fake_test.go`：`type fakeVideo struct`（記錄呼叫；可設定 `createErr`、`deleteErr`、`setPublicErr`、`statuses map[string]cloudflare.Event`）。Task 6、7、11 的測試共用它。

- [x] **Step 1:** 測試：
  - designer：`ActiveDesigner` 對設計師回傳資料、非設計師和 `HideUser` 後 → `ErrNotDesigner`；`ServiceItemsByID` 回傳存在的、略過不存在的、空 slice 回空 map。
  - work `Create`：
    - 成功：作品 `processing`、`video_id` 是 fake 回傳的、`uploadURL` 原樣回傳；fake 收到 `sizeBytes` 和 `MaxDuration`；標籤 `["層次剪", "新風格"]` → `層次剪` 用既有的、`新風格` 新建在 `hair`，`works.tag_ids` 依序是這兩個標籤；回傳的 `Detail` 有標籤、服務、設計師。
    - 每一條驗證錯誤各一個案例（描述、標籤、封面、大小），fake 沒被呼叫。
    - 非設計師、隱藏的設計師 → `designer.ErrNotDesigner`；別人的服務、不存在的服務 → `designer.ErrServiceNotFound`。
    - fake `createErr` → 回傳錯誤，`works` 沒有列，`新風格` 沒有被建立。
    - 兩個 goroutine 同時用同一個新標籤建立作品 → 都成功，`style_tags` 只有一列（`INSERT … ON CONFLICT (category_id, name) DO NOTHING` 再查）。
  - work `CancelUpload`：自己的 `processing` 作品 → 刪除，fake `Delete` 被呼叫；fake `deleteErr` → 仍然刪除作品、回傳 `nil`；`published` → `ErrWorkNotCancellable`；別人的、不存在的 → `ErrWorkNotFound`。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作。`Create`：`ActiveDesigner` → 驗證服務 → 呼叫 `CreateUpload`（在交易外）→ `RunInTx` 裡建立標籤和作品；交易失敗時不刪影片（網址沒交給 App，預扣的額度過期退回）。作品 id 用 `uuid.NewV7()`。`CancelUpload` 先在交易裡刪除再呼叫 `Delete`，`Delete` 失敗只 `slog.WarnContext`。
- [x] **Step 4:** `cd server && go vet ./... && go test -count=1 ./internal/domain/...` 通過。
- [x] **Step 5:** Commit：`Create works and cancel unfinished uploads`

### Task 6: 影片事件、審核工作與對帳

**Files:**
- Create: `server/internal/domain/work/service_video.go`、`service_video_test.go`、`server/internal/worker/work.go`、`work_test.go`
- Create: `server/cmd/internal/videohost/videohost.go`、`videohost_test.go`
- Modify: `server/internal/worker/account.go`（`PeriodicJobs` 加上對帳）、`server/cmd/worker/main.go`、`main_test.go`

**Interfaces:**
- Consumes: Task 5 `Service`、`VideoHost`、`fakeVideo`；Task 1 `Inserter`
- Produces（`domain/work`）：
  - `type ModerateArgs struct { WorkID uuid.UUID \`json:"work_id"\` }`，`Kind() == "work_moderate"`
  - `type ReconcileArgs struct{}`，`Kind() == "work_reconcile"`，`InsertOpts` 的 `MaxAttempts: 1`（下一輪會再跑）
  - `func (s *Service) HandleVideoEvent(ctx context.Context, ev cloudflare.Event) error`
  - `func (s *Service) Moderate(ctx context.Context, workID uuid.UUID) error`
  - `func (s *Service) Reconcile(ctx context.Context, now time.Time) error`
- Produces（`worker`）：`NewWorkModerate(*work.Service) *WorkModerate`、`NewWorkReconcile(*work.Service) *WorkReconcile`；`PeriodicJobs()` 多一個每 5 分鐘的 `work.ReconcileArgs{}`

- [x] **Step 1:** 測試：
  - `HandleVideoEvent`（spec「狀態」的「影片事件」）：
    - `Ready`、1080×1920、30 秒 → 填 `duration_ms`、`width`、`height`，仍是 `processing`，`river_job` 有一筆 `work_moderate` 帶這支作品的 id。
    - 同一個事件再送一次 → 什麼都不做，`work_moderate` 仍只有一筆。
    - `Failed` → `failed`／`transcode_failed`；寬 1920 高 1080 → `not_vertical`；寬高相等 → `not_vertical`；120.4 秒合法、120.6 秒 → `too_long`。
    - 不認識的 `VideoID`、作品不是 `processing`、`Ready` 和 `Failed` 都 false → 回傳 `nil` 不做事。
    - `cover_time_ms` 超過長度：`coverTimeMs` 30000、影片 10 秒 → 存 9000；影片 0.5 秒 → 0。
    - 排工作失敗時狀態不變：測試裡先 `ALTER TABLE river_job RENAME TO river_job_off`，送 `Ready` 事件 → 回傳錯誤，作品的長度欄位仍是 NULL。
  - `videohost`：`VIDEO_HOST=cloudflare` 且四個 `CLOUDFLARE_*` 都有 → 回傳 `*cloudflare.Stream`；缺 `CLOUDFLARE_STREAM_TOKEN` → 錯誤訊息含這個名稱；沒設定、`foo` → 錯誤。
  - `Moderate`：`processing` 且已填長度 → fake `SetPublic(videoID, true)`，作品 `published`、`published_at` 有值；再呼叫一次 → 不再呼叫 `SetPublic`；`SetPublic` 失敗 → 回傳錯誤、仍是 `processing`；作品已被取消（不存在）→ `nil`。
  - `Reconcile`（`now` 由測試給）：
    - 建立 5 分鐘的 `processing` → 不查。
    - 建立 20 分鐘、fake `statuses` 回 `Ready` → 走 `HandleVideoEvent`（有 `work_moderate`）。
    - 20 分鐘、回 `ErrVideoNotFound` → 不變。
    - 20 分鐘、`Status` 回一般錯誤 → 不變，其他作品照樣處理，`Reconcile` 回傳 `nil`（錯誤只寫 log）。
    - 25 小時 → `failed`／`upload_expired`，fake `Delete` 被呼叫；`Delete` 失敗仍是 `failed`。
    - 只處理最舊的 100 個（建 101 個 20 分鐘的作品，最新的那個沒被查）。
  - worker：`WorkModerate.Work` 呼叫 `Moderate`；`WorkReconcile.Work` 呼叫 `Reconcile`；`PeriodicJobs()` 含 `work_reconcile`、間隔 5 分鐘。`cmd/worker/main_test.go` 照現有方式確認組裝不出錯。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作。`HandleVideoEvent` 在 `RunInTx` 裡用 `SELECT … FOR UPDATE` 鎖住作品，只在 `processing` 且 `duration_ms IS NULL` 時處理，所以 webhook 和對帳同時來也只處理一次；排工作用 `Inserter.InsertTx`。`Moderate` 先查作品，`SetPublic` 成功後用 `UPDATE … WHERE status = 'processing'` 改狀態（這裡之後接 Rekognition，留一行註解）。`cmd/worker` 和 `cmd/apisrv` 都要依 `VIDEO_HOST` 組裝 `VideoHost`，共用的組裝函式放在 `server/cmd/internal/videohost/videohost.go`：`func New() (work.VideoHost, error)`（直接讀環境變數）。Task 6 先支援 `cloudflare`（缺任一個 `CLOUDFLARE_*` 時回傳錯誤並列出缺哪個），Task 9 加 `local`；`VIDEO_HOST` 沒設定或不認識 → 回傳錯誤，程式啟動失敗。
- [x] **Step 4:** `cd server && go vet ./... && go test -count=1 ./internal/domain/work/... ./internal/worker/... ./cmd/...` 通過。
- [x] **Step 5:** Commit：`Publish works after transcoding and reconcile missed webhooks`

### Task 7: 作品和風格標籤的查詢

**Files:**
- Create: `server/internal/domain/work/service_query.go`、`service_query_test.go`、`cursor.go`、`cursor_test.go`
- Modify: `server/internal/domain/designer/service.go`、`service_test.go`

**Interfaces:**
- Consumes: Task 5 `Detail`、`designer.ServiceItemsByID`
- Produces（`domain/designer`）：`func (s *Service) Designer(ctx context.Context, userID uuid.UUID) (*Designer, error)`：不看 `hidden_at`（作品已經用自己的 `owner_hidden_at` 過濾）；不存在 → `ErrDesignerNotFound`
- Produces（`domain/work`）：
  - `const pageSize = 30`
  - `type Page struct { Items []Detail; NextCursor string }`（沒有下一頁時 `NextCursor == ""`）
  - `var ErrInvalidCursor = apperr.New("INVALID_CURSOR", 422, "分頁參數不正確")`
  - `func (s *Service) ListMine(ctx context.Context, designerID uuid.UUID, cursor string) (*Page, error)`：四種狀態都有；不檢查是不是設計師（不是設計師就是空清單）
  - `func (s *Service) ListPublished(ctx context.Context, designerID uuid.UUID, cursor string) (*Page, error)`：`published` 且 `owner_hidden_at IS NULL`
  - `func (s *Service) Get(ctx context.Context, workID uuid.UUID) (*Detail, error)`：同上條件，否則 `ErrWorkNotFound`
  - `type TagSuggestion struct { Tag StyleTag; WorkCount int }`
  - `func (s *Service) SearchTags(ctx context.Context, category, q string) ([]TagSuggestion, error)`：最多 20 個
  - `func encodeCursor(createdAt time.Time, id uuid.UUID) string`、`func decodeCursor(s string) (time.Time, uuid.UUID, error)`（URL-safe base64）

- [x] **Step 1:** 測試：
  - designer：`Designer` 對隱藏的設計師也回傳資料；不存在 → `ErrDesignerNotFound`。
  - cursor：編碼再解碼相同；亂碼、空的 base64 → 錯誤。
  - `ListMine`：35 支作品 → 第一頁 30 支新的在前、`NextCursor` 非空；第二頁 5 支、`NextCursor` 空；兩支 `created_at` 相同時依 id 排序不重複不遺漏；四種狀態都出現；別人的不出現；壞的 cursor → `ErrInvalidCursor`。
  - `ListPublished`：只有 `published`；`owner_hidden_at` 有值的不出現。
  - `Get`：`published` 回傳標籤（依填寫順序）、服務、設計師；服務被刪掉（`service_id` 變 NULL）→ `Service == nil`；`processing`、`hidden`、`failed`、隱藏帳號、不存在 → `ErrWorkNotFound`。
  - `SearchTags`：`q` 空白 → 依 `workCount` 由多到少、同數量依名稱；`workCount` 只算 `published` 且沒隱藏的作品；`q = "剪"` → 名稱含「剪」的，以「剪」開頭的排前面；`q = "#ＫＯＲＥＡＮ"` 找得到 `korean`；`q` 含 `%`、`_` 時當成一般字元（用 `strpos` 或跳脫 LIKE）；最多 20 個。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作。清單查詢用 `(created_at, id) < (?, ?)` 搭配 `ORDER BY created_at DESC, id DESC LIMIT 31`；標籤用一次查詢取出這一頁所有作品的標籤，服務用 `ServiceItemsByID` 一次取，設計師用 `designer.Service.Designer` 取一次（同一頁都是同一位設計師）；不直接查 `designers` 表（跨領域）。
- [x] **Step 4:** `cd server && go vet ./... && go test -count=1 ./internal/domain/...` 通過。
- [x] **Step 5:** Commit：`List works and suggest style tags`

### Task 8: 作品 API、webhook 路由、apisrv 組裝

**Files:**
- Modify: `api/openapi.yaml`、`make gen` 的產出（`server/internal/api/gen/`、`apps/mobile/src/api/gen/`）、`server/internal/handler/handler.go`、`router.go`、`handler_test.go`、`server/cmd/apisrv/main.go`
- Create: `server/internal/handler/work.go`、`work_test.go`、`webhook.go`、`webhook_test.go`

**Interfaces:**
- Consumes: Task 5–7 的 `work.Service` 方法；Task 3 `cloudflare.ParseWebhook`
- Produces：
  - `handler.NewRouter(cfg Config, deps Deps) (http.Handler, error)`，`type Deps struct { Auth *auth.Service; Designer *designer.Service; Account *account.Service; Work *work.Service }`；`Config` 加上 `VideoWebhookSecret string`、`DevVideo http.Handler`（非 nil 時掛在 `/dev/video/`，Task 9 用）。現有的 `newServer(t)` 和 `cmd/apisrv` 改用新簽名。
  - `POST /webhooks/video`（chi route，不在規格裡）：讀原始本文 → `ParseWebhook(r.Header.Get("Webhook-Signature"), body, secret, time.Now())` → `ErrInvalidSignature` 回 401 problem `INVALID_SIGNATURE`；其他解析錯誤 400；`HandleVideoEvent` 錯誤 500；成功 200。
  - 規格（tag `work`）：
    - `GET /v1/style-tags`（`listStyleTags`，query `category` 必填、enum `[hair]`，`q` 選填）→ `StyleTagList { items: StyleTag[] }`，`StyleTag { id, name, workCount }`
    - `POST /v1/me/works`（`createMyWork`，本文 `WorkInput { description?, tags: string[], serviceId?, coverTimeMs: integer, sizeBytes: integer(int64) }`）→ 201 `CreatedWork { work: Work, uploadUrl }`
    - `DELETE /v1/me/works/{workId}`（`cancelMyWork`）→ 204
    - `GET /v1/me/works`（`listMyWorks`，query `cursor?`）→ `WorkPage { items: Work[], nextCursor? }`
    - `GET /v1/designers/{userId}/works`（`listDesignerWorks`，query `cursor?`）→ `WorkPage`
    - `GET /v1/works/{workId}`（`getWork`）→ `Work`
    - `Work { id, status: WorkStatus, description, tags: WorkTag[], service?: WorkService, coverUrl?, playbackUrl?, durationMs?, failureReason?: WorkFailureReason, hiddenReason?, createdAt, publishedAt?, designer: WorkDesigner }`；`WorkStatus` enum `[processing, failed, published, hidden]`；`WorkFailureReason` enum `[transcode_failed, upload_expired, not_vertical, too_long]`；`WorkTag { id, name }`；`WorkService { id, name, price, priceIsStarting, durationMinutes? }`；`WorkDesigner { userId, displayName }`
    - 都 `security: bearerAuth`；`default` 回 `Problem`；`workId`、`userId` 參數是 `string`（不是 UUID 的 id 對應到 404）

- [x] **Step 1:** 測試（`httptest`，`newServer` 改用 `Deps`，`work.Service` 注入 handler 測試自己的 fake `VideoHost`）：
  - `POST /v1/me/works`：設計師 201，`uploadUrl` 是 fake 的，`work.status == "processing"`，沒有 `coverUrl`、`playbackUrl`；非設計師 403 `NOT_DESIGNER`；`INVALID_TAG` 的 `detail` 是那個標籤；`VIDEO_TOO_LARGE` 413；`sizeBytes` 不是整數 400。
  - `DELETE /v1/me/works/{id}`：204；不是 UUID 404 `WORK_NOT_FOUND`；已發布 409 `WORK_NOT_CANCELLABLE`。
  - 發布後（直接呼叫 `HandleVideoEvent` + `Moderate`）：`GET /v1/works/{id}` 有 `coverUrl`（`ThumbnailURL(videoID, coverTime)`）、`playbackUrl`、`durationMs`、`publishedAt`、`designer.displayName`、依順序的 `tags`；沒填的欄位不出現；`GET /v1/designers/{id}/works` 有它；`GET /v1/me/works` 的 `processing`、`failed`（有 `failureReason`）、`hidden`（有 `hiddenReason`、沒有 `coverUrl`）都出現。
  - `GET /v1/style-tags?category=hair&q=剪` 200；`category=nail` 400。
  - webhook：正確簽章 200 並推進作品；錯誤簽章 401 `INVALID_SIGNATURE`；不需要 `Authorization`；本文 2 MiB 413。
  - `TestEveryBearerOperationRejectsMissingToken` 自動涵蓋新 API（`sizeBytes` 等整數用 0、`tags` 用空陣列不會在認證前被擋）。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 先改 `api/openapi.yaml`（tags 區加 `work`），`make gen`，再實作 handler 和 `cmd/apisrv` 組裝：`videohost.New()`（Task 6）、`river.NewInserter`、`work.NewService`、`VideoWebhookSecret` 取 `CLOUDFLARE_STREAM_WEBHOOK_SECRET`（`VIDEO_HOST=cloudflare` 時必填）。
- [x] **Step 4:** `make check-gen && make breaking && cd server && go vet ./... && go test -count=1 ./...`；`pnpm --filter mobile typecheck` 通過。
- [x] **Step 5:** Commit：`Add the works API and the video webhook`

### Task 9: 本機影片服務

**Files:**
- Create: `server/internal/platform/localvideo/localvideo.go`、`localvideo_test.go`、`probe.go`、`probe_test.go`、`server/internal/platform/localvideo/testdata/`（測試時用 ffmpeg 產生，不 commit 影片檔）
- Modify: `server/cmd/internal/videohost/videohost.go`、`server/cmd/apisrv/main.go`、`.gitignore`（加 `server/.localvideo/`）、`server/go.mod`

**Interfaces:**
- Consumes: Task 3 `cloudflare.Event`、`SignWebhook`、`ErrVideoNotFound`；Task 8 `Config.DevVideo`
- Produces（`platform/localvideo`）：
  - `type Config struct { Dir, BaseURL, WebhookSecret string; HTTPClient *http.Client }`
  - `func New(cfg Config) (*Host, error)`：實作 `work.VideoHost` 的六個方法
  - `func (h *Host) Handler() http.Handler`：處理 `/dev/video/uploads/`（tusd）、`/dev/video/<id>.mp4`、`/dev/video/<id>/thumbnail.jpg?time=<秒>s`
  - `func (h *Host) Run(ctx context.Context)`：讀 tusd 的完成通知，`ffprobe` 後對 `BaseURL + "/webhooks/video"` 發出簽好的事件；ctx 結束時返回
  - 每支影片的狀態存在 `<Dir>/<id>.json`（`ready`、`failed`、`duration_ms`、`width`、`height`、`public`），`apisrv` 和 `worker` 共用

- [x] **Step 1:** 測試（需要 `ffmpeg`、`ffprobe` 的用 `exec.LookPath` 判斷，找不到就 `t.Skip`）：
  - 不需要 ffmpeg：`CreateUpload(ctx, 1234, MaxDuration)` 回傳 `BaseURL/dev/video/uploads/<id>`，對它 `HEAD`（`Tus-Resumable: 1.0.0`）回 `Upload-Length: 1234`、`Upload-Offset: 0`；`Status` 對還沒上傳完的影片 → 兩個都 false；不存在的 id → `ErrVideoNotFound`；`SetPublic` 寫進 json；`Delete` 刪檔，再刪一次 → `nil`；`PlaybackURL`、`ThumbnailURL(…, 1500ms)` 的格式。
  - 需要 ffmpeg：用 `ffmpeg -f lavfi -i testsrc=size=360x640:duration=2 …` 產生直式 mp4 到 `t.TempDir()`；用 tus 的 `PATCH` 上傳完 → `httptest` 收到的 webhook 通過 `cloudflare.ParseWebhook`，`Ready`、`Width 360`、`Height 640`、約 2 秒；`Status` 回同樣結果；縮圖網址回 `image/jpeg`，第二次從快取；`/dev/video/<id>.mp4` 回原檔。130 秒的影片 → 事件是 `Failed`；不是影片的檔案 → `Failed`。
  - `videohost`：`VIDEO_HOST=local` 回傳 `*localvideo.Host`（`cloudflare` 和錯誤的情況 Task 6 已測）。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作，依 spec「`platform/localvideo`」，tusd 的用法照 `github.com/tus/tusd/v2` 的文件（`filestore` + `handler.NewHandler`，`NotifyCompleteUploads: true`，`CreateUpload` 直接用 store 建立上傳）。`VIDEO_HOST=local` 時 `cmd/apisrv` 產生一個隨機 webhook secret 同時給 `localvideo` 和 `Config.VideoWebhookSecret`，`Config.DevVideo = host.Handler()`，並 `go host.Run(ctx)`；`cmd/worker` 只用 `VideoHost` 方法，不需要 secret。`LOCAL_VIDEO_DIR` 預設 `server/.localvideo/`（從 `server/` 執行時是 `.localvideo`），`LOCAL_VIDEO_BASE_URL` 預設 `http://localhost:8080`。
- [x] **Step 4:** `cd server && go vet ./... && go test -count=1 ./internal/platform/localvideo/... ./cmd/...` 通過（有裝 ffmpeg 的機器上確認需要 ffmpeg 的測試沒被 skip）。
- [x] **Step 5:** Commit：`Add a local video host for development`

### Task 10: 管理員下架與恢復

**Files:**
- Create: `server/internal/domain/moderation/model.go`、`service.go`、`store.go`、`service_test.go`、`server/internal/flow/enforcement/enforcement.go`、`enforcement_test.go`、`server/cmd/work-review/main.go`、`main_test.go`
- Modify: `server/internal/domain/work/service_video.go`（或新建 `service_hide.go`）、對應測試、`Makefile`、`CLAUDE.md`（「設計師申請審核」後面加「作品下架」一節，說明兩個 make 指令和原因的限制）

**Interfaces:**
- Produces（`domain/moderation`）：
  - `type Action struct`（`bun:"table:moderation_actions"`）：`ID uuid.UUID`、`TargetType string`、`TargetID uuid.UUID`、`Action string`、`Reason *string`、`CreatedAt time.Time`
  - `func NewService(d *db.DB) *Service`
  - `func (s *Service) Record(ctx context.Context, targetType string, targetID uuid.UUID, action string, reason *string) error`
  - `func (s *Service) Actions(ctx context.Context, targetType string, targetID uuid.UUID) ([]Action, error)`（新到舊，給測試和之後的後台）
- Produces（`domain/work`）：
  - `var ErrInvalidHiddenReason = apperr.New("INVALID_HIDDEN_REASON", 422, "下架原因需要 1 到 200 個字")`
  - `func (s *Service) Hide(ctx context.Context, workID uuid.UUID, reason string) error`：`published` → `hidden`、存 `hidden_reason`；其他狀態 `ErrWorkStatusConflict`；不存在 `ErrWorkNotFound`；只改資料庫
  - `func (s *Service) Unhide(ctx context.Context, workID uuid.UUID) error`：`hidden` → `published`、清掉原因
  - `func (s *Service) SyncVisibility(ctx context.Context, workID uuid.UUID) error`：依目前狀態呼叫 `SetPublic`（`published` → true，其他 → false）
- Produces（`flow/enforcement`）：
  - `func NewService(d *db.DB, workSvc *work.Service, moderationSvc *moderation.Service) *Service`
  - `func (s *Service) HideWork(ctx context.Context, workID uuid.UUID, reason string) error`、`func (s *Service) UnhideWork(ctx context.Context, workID uuid.UUID) error`
- Produces（`cmd/work-review`）：`run(ctx, args []string, svc enforcer, out io.Writer) error`；`make work-hide id=<id> reason="<原因>"`、`make work-unhide id=<id>`

- [x] **Step 1:** 測試：
  - moderation：`Record` 後 `Actions` 回傳它；不 import 任何領域（測試裡不需要）。
  - work：`Hide` 原因 trim 後 1–200 字（0、201 → `ErrInvalidHiddenReason`）；狀態流轉和錯誤；`SyncVisibility` 呼叫的 `public` 值。
  - enforcement：`HideWork` → 作品 `hidden`、`moderation_actions` 一筆 `hide` 帶原因、fake `SetPublic(false)`；`Record` 失敗時作品仍是 `published`（測試裡先 `ALTER TABLE moderation_actions RENAME TO moderation_actions_off` 再呼叫 `HideWork`）；`SetPublic` 失敗 → 回傳錯誤，但資料庫已是 `hidden`；再執行一次 `HideWork` → 回傳 `ErrWorkStatusConflict`，但會再呼叫一次 `SetPublic(false)`（讓重新執行能修好 Cloudflare 的狀態），不多記一筆；`UnhideWork` 對稱。
  - `cmd/work-review`：參數解析（`hide <id> <原因…>` 合併空白、`unhide <id>`、錯誤用法）、成功輸出 `<id> hidden`／`<id> published`。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作。`HideWork`：`RunInTx{ work.Hide; moderation.Record }` → 交易外 `work.SyncVisibility`；`work.Hide` 回 `ErrWorkStatusConflict` 時，作品目前是 `hidden` 就仍呼叫 `SyncVisibility` 再回傳錯誤。Makefile 照 `designer-reject` 的寫法。
- [x] **Step 4:** `cd server && go vet ./... && go test -count=1 ./internal/... ./cmd/...` 通過。
- [x] **Step 5:** Commit：`Let admins hide and unhide works`

### Task 11: 刪除帳號時隱藏和刪除作品

**Files:**
- Modify: `server/internal/domain/work/service.go`（或新建 `service_account.go`）、對應測試、`server/internal/flow/account/account.go`、`account_test.go`、`server/cmd/apisrv/main.go`、`server/cmd/worker/main.go`、`server/internal/handler/handler_test.go`、`server/internal/worker/account_test.go`

**Interfaces:**
- Produces（`domain/work`）：
  - `func (s *Service) HideUser(ctx context.Context, userID uuid.UUID) error`、`UnhideUser`：設定／清除該設計師所有作品的 `owner_hidden_at`
  - `func (s *Service) DeleteUserData(ctx context.Context, userID uuid.UUID) error`：刪除作品，並用 `InsertTx` 為每支影片排 `DeleteVideoArgs{VideoID}`（kind `work_delete_video`）；標籤不刪；必須在呼叫者的交易裡執行。`DeleteVideo(ctx, videoID) error` 給 `worker.WorkDeleteVideo` 呼叫 `Delete`
- Produces（`flow/account`）：`func NewService(authSvc *auth.Service, designerSvc *designer.Service, workSvc *work.Service, pause time.Duration) *Service`；`RequestDeletion` 傳給 `auth` 的 `hide` 依序呼叫 `designer.HideUser`、`work.HideUser`；`CancelDeletion` 對稱；`Purge` 的 `deleteData` 先 `work.DeleteUserData` 再 `designer.DeleteUserData`

- [x] **Step 1:** 測試：
  - work：`HideUser` 後 `ListPublished`、`Get`、`SearchTags` 的 `workCount` 都看不到；`UnhideUser` 恢復；`ListMine` 不受影響。`DeleteUserData`（在 `RunInTx` 裡）：作品刪除，兩支影片各排一個 `work_delete_video` 工作，fake `Delete` 沒被呼叫，標籤還在；外層交易 rollback → 作品都還在、沒有工作。`DeleteVideo`：fake `deleteErr` 原樣回傳。
  - account：申請刪除後作品 `owner_hidden_at` 非 NULL（和帳號狀態同一個交易）；取消後 NULL；到期刪除有作品的設計師 → 作品、設計師、帳號都刪除，交易裡沒有呼叫 `Delete`，排了一個 `work_delete_video` 工作。
  - 所有 `account.NewService` 的呼叫端（`cmd/apisrv`、`cmd/worker`、handler 測試、worker 測試）改用新簽名後 `go test ./...` 通過。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作。
- [x] **Step 4:** `make db-up && make check-gen && make test` 通過。
- [x] **Step 5:** Commit：`Hide and delete works with the designer's account`

### server 收尾（協調者）

- [x] reviewer 審查整個分支相對於 main 的 diff。
- [x] `make db-up && make migrate && make check-gen && make test` 全部通過。
- [x] 本機手動（`VIDEO_HOST=local`，需要 ffmpeg）：`make api`、`make worker`，用 curl 走一次「`POST /v1/me/works` → tus 上傳一支直式小影片 → 等 webhook → 對帳或審核工作把它變成 `published` → `GET /v1/works/{id}` 的 `playbackUrl` 能下載、`coverUrl` 是 jpeg」；`make work-hide` 後 `GET /v1/works/{id}` 404。
- [x] Cloudflare 手動（開發帳號，照 `docs/cloudflare-stream.md`）：`VIDEO_HOST=cloudflare` + Quick Tunnel + `make stream-webhook`，同樣走一次；再關掉 tunnel 上傳一支，確認對帳補成 `published`。結果和截圖附在 PR。
- [ ] 開 server PR → CI 通過 → 開始 App 部分（不必等合併）。

---

## App 部分（在 `feat/work-upload-app`，從 server 分支開 worktree）

### Task 12: 套件、作品播放頁

**Files:**
- Modify: `apps/mobile/package.json`、`pnpm-lock.yaml`（`npx expo install expo-image-picker expo-video expo-video-thumbnails`；`pnpm --filter mobile add tus-js-client`）、`apps/mobile/app.json`（`expo-image-picker` 的相簿權限說明文字、`expo-video` plugin，照 SDK 58 文件）、`apps/mobile/src/app/_layout.tsx`（保護路由加 `works/new`、`works/[id]`）、`docs/android.md`（Photo Picker、影片格式）
- Create: `apps/mobile/src/features/work/format.ts`、`format.test.ts`、`hooks/useWork.ts`、`components/WorkPlayer.tsx`、`WorkPlayer.test.tsx`、`apps/mobile/src/app/works/[id].tsx`

**Interfaces:**
- Consumes: orval 產生的 `useGetWork`、`Work`、`WorkFailureReason`
- Produces:
  - `failureReasonText(reason: WorkFailureReason): string`（白話文由實作者決定，例如 `not_vertical` → 「影片不是直式的」，四種都要有）
  - `formatWorkPrice(price: number, isStarting: boolean): string`（輸出和設計師頁的 `formatPrice` 相同：`'NT$ 3,200 起'`；`features/work` 不能 import `features/designer`，所以搬到 `lib/price.ts`，兩邊都改用它）
  - `useWork(id: string): { work?: Work; notFound: boolean; isLoading: boolean }`
  - `WorkPlayer` props：`{ work: Work; header: ReactNode; onOpenDesigner: () => void }`

- [x] **Step 1:** 測試：`format.test.ts`（四種原因都有文字）；`lib/price` 的既有例子（從 `features/designer/format.test.ts` 搬過來）；`WorkPlayer`：顯示設計師名字（按下呼叫 `onOpenDesigner`）、描述、`#標籤`、服務名稱和價格（沒有服務時不顯示）、點一下切換暫停和播放（mock `expo-video` 的 player，確認呼叫 `pause`、`play`）、設定自動播放和重播；路由頁 404 顯示「這支作品已經看不到了」。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作，照畫布的播放畫面（spec「作品播放頁」）。
- [x] **Step 4:** `pnpm --filter mobile typecheck && pnpm --filter mobile test && pnpm --filter mobile lint` 通過；`npx expo-doctor` 沒有新的問題。
- [x] **Step 5:** Commit：`Add the work player screen`

### Task 13: 設計師頁的作品分頁

**Files:**
- Create: `apps/mobile/src/features/work/hooks/useWorkList.ts`、`useWorkList.test.tsx`、`components/WorkGrid.tsx`、`WorkGrid.test.tsx`
- Modify: `apps/mobile/src/features/designer/components/DesignerProfile.tsx`、`DesignerProfile.test.tsx`（新增 prop `works: ReactNode`，作品分頁顯示它，移除寫死的「還沒有作品」）、`apps/mobile/src/app/designers/[id].tsx`

**Interfaces:**
- Consumes: orval 的 `useListMyWorksInfinite`／`useListDesignerWorksInfinite`（orval 沒產生 infinite 版時，用 `useInfiniteQuery` 包產生的 `listMyWorks`、`listDesignerWorks` 函式和 query key）
- Produces:
  - `useWorkList(designerId: string, isOwner: boolean)`：回傳 `{ works: Work[]; fetchNextPage; hasNextPage; isFetchingNextPage; isLoading }`；自己的頁面有一小時內建立的 `processing` 作品時每 5 秒重新整理（`refetchInterval`），沒有就不重新整理
  - `WorkGrid` props：`{ works: Work[]; isOwner: boolean; onOpen: (id: string) => void; onUpload: () => void }`
  - `DesignerProfile` props 加 `works: ReactNode` 和選用的 `onWorksEndReached: () => void`（作品分頁捲到離底部 200pt 以內時呼叫）。作品格放在設計師頁的 ScrollView 裡，巢狀 FlatList 會一次載完所有頁，所以由外層的 ScrollView 判斷捲到底，不放在 `WorkGrid`

- [x] **Step 1:** 測試：
  - `WorkGrid`：三欄、9:16 封面；`published` 按下呼叫 `onOpen`；「處理中」顯示轉圈、沒有封面；「處理失敗」顯示 `failureReasonText`；「已下架」顯示 `hiddenReason`；這三種按下不呼叫 `onOpen`；沒有作品時別人的頁面「還沒有作品」，自己的「這裡還沒有作品」和「上傳第一支作品」（呼叫 `onUpload`）；自己的頁面有作品時也有「上傳作品」按鈕。
  - `useWorkList`：自己的頁面打 `/v1/me/works`、別人的打 `/v1/designers/{id}/works`；有 10 分鐘前的 `processing` → 5 秒後再打一次（fake timers）；只有 2 小時前的 `processing` → 不再打；捲到底載入 `nextCursor` 那一頁。
  - `DesignerProfile`：作品分頁顯示傳進來的 `works`。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作。`app/designers/[id].tsx` 用 `useWorkList` + `WorkGrid` 組出 `works` 傳給 `DesignerProfile`，`onOpen` → `/works/<id>`，`onUpload` → `/works/new`，`onWorksEndReached` → `hasNextPage && !isFetchingNextPage && fetchNextPage()`。
- [x] **Step 4:** `pnpm --filter mobile typecheck && pnpm --filter mobile test && pnpm --filter mobile lint` 通過。
- [x] **Step 5:** Commit：`Show works on the designer page`

### Task 14: 上傳作品表單

**Files:**
- Create: `apps/mobile/src/features/work/components/UploadForm.tsx`、`UploadForm.test.tsx`、`CoverPicker.tsx`、`CoverPicker.test.tsx`、`TagPicker.tsx`、`TagPicker.test.tsx`、`ServicePickerSheet.tsx`、`ServicePickerSheet.test.tsx`、`pickVideo.ts`、`pickVideo.test.ts`、`hooks/useStyleTags.ts`、`errors.ts`、`errors.test.ts`

**Interfaces:**
- Consumes: orval 的 `useListStyleTags`；服務清單由頁面傳入（`features/work` 不 import `features/designer`）
- Produces:
  - `type PickedVideo = { uri: string; durationMs: number; width: number; height: number; sizeBytes: number }`
  - `pickVideo(): Promise<PickedVideo | 'cancelled' | 'invalid'>`：用 `expo-image-picker` 選一支影片（iOS 匯出 H.264 1080p 的選項照 SDK 58 文件）；長度超過 120 秒或寬 ≥ 高 → `'invalid'`
  - `type UploadDraft = { video: PickedVideo; coverTimeMs: number; description: string; tags: string[]; serviceId?: string }`
  - `UploadForm` props：`{ services: { id: string; name: string; price: number; priceIsStarting: boolean }[]; submitting: boolean; error?: string; onSubmit: (draft: UploadDraft) => void }`
  - `workErrorMessage(error: unknown): string`：每個錯誤碼的中文（`INVALID_DESCRIPTION`、`INVALID_TAGS`、`INVALID_TAG`（帶出 `detail`）、`INVALID_COVER_TIME`、`VIDEO_TOO_LARGE`、`SERVICE_NOT_FOUND`、`NOT_DESIGNER`）

- [x] **Step 1:** 測試（mock `expo-image-picker`、`expo-video-thumbnails`）：
  - `pickVideo`：取消 → `'cancelled'`；121 秒 → `'invalid'`；橫式 → `'invalid'`；合法 → 回傳欄位。
  - `UploadForm`：一開始只有「選擇影片」；`'invalid'` 顯示「影片要是 120 秒以內的直式影片」且不進入表單；選好後預覽顯示第 1 秒的畫面（影片不到 1 秒用 0）；「更換影片」重新選；描述超過 300 字不能再輸入；沒有服務時不顯示關聯服務那一列；有服務時開出 bottom sheet，可以選「不關聯」；按「發布作品」呼叫 `onSubmit` 帶完整的 draft；`submitting` 時所有欄位和按鈕停用；`error` 顯示在表單上；沒有「存草稿」。
  - `CoverPicker`：滑桿放開時用 `getThumbnailAsync(uri, { time })` 產生那一秒的畫面並回報 `coverTimeMs`。
  - `TagPicker`：還沒輸入時顯示最常用的標籤（`q` 空白）；輸入「剪」顯示相符的標籤和使用次數，最後一項「新增「剪」」；選了的出現在上面、可以移除；顯示「已選 N 個，最多 5 個」；選滿 5 個不能再加；輸入 `#` 開頭時去掉 `#`。
  - `errors.test.ts`：每個錯誤碼的文字；不是 `ApiError` → 連線錯誤的文字。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作，照畫布 D3（刪減版，spec「上傳作品」）；鍵盤用 `ui/useKeyboardAwareScroll`；bottom sheet 照 M11 的做法（畫面內從底部滑出的面板，不用原生 modal）。
- [x] **Step 4:** `pnpm --filter mobile typecheck && pnpm --filter mobile test && pnpm --filter mobile lint` 通過。
- [x] **Step 5:** Commit：`Add the work upload form`

### Task 15: 上傳流程、入口、整合測試與模擬器

**Files:**
- Create: `apps/mobile/src/features/work/upload.ts`、`upload.test.ts`、`hooks/useUploadWork.ts`、`useUploadWork.test.tsx`、`components/UploadProgress.tsx`、`apps/mobile/src/app/works/new.tsx`、`apps/mobile/src/__tests__/work-upload.test.tsx`
- Modify: `apps/mobile/src/app/index.tsx`（設計師區塊加「上傳作品」，和「我的設計師頁」並列）、`apps/mobile/src/features/designer/components/DesignerEntry.tsx`、`DesignerEntry.test.tsx`（新增 prop `onUpload: () => void`）

**Interfaces:**
- Consumes: Task 14 `UploadDraft`、`UploadForm`、`workErrorMessage`；orval 的 `useCreateMyWork`、`useCancelMyWork`、`useGetDesigner`（頁面取服務清單）
- Produces:
  - `startUpload(file: { uri: string; sizeBytes: number }, uploadUrl: string, handlers: { onProgress: (ratio: number) => void; onSuccess: () => void; onError: (e: Error) => void }): { abort: () => Promise<void>; resume: () => void }`：用 `tus-js-client` 的 `uploadUrl` 選項、`retryDelays: [0, 1000, 3000, 5000, 10000]`；`resume` 用同一個 `uploadUrl` 建立新的 `Upload` 再 `start`（tus 先 HEAD 取得 offset 續傳，自動重試次數重新計算）
  - `useUploadWork()`：`{ state: 'idle' | 'creating' | 'uploading' | 'failed' | 'done'; progress: number; error?: string; canRetry: boolean; submit: (draft: UploadDraft) => void; retry: () => void; cancel: () => Promise<void> }`；`cancel` 會 `abort` 並呼叫 `DELETE /v1/me/works/{id}`；`done` 時讓 `/v1/me/works` 的查詢失效。`canRetry`：作品已建立、上傳中斷，可以續傳（建立失敗時是 `false`，要重新發布）。上傳無法開始時先刪掉剛建立的作品再進入 `failed`
  - `UploadForm` 加選用的 prop `progress?: ReactNode`：上傳中取代底部的錯誤訊息和發布按鈕

- [x] **Step 1:** 測試（mock `tus-js-client`）：
  - `upload.ts`：建立 `Upload` 時帶 `uploadUrl`、`retryDelays`；進度回報 `bytesUploaded / bytesTotal`；`resume` 建立新的 `Upload`（同一個 `uploadUrl`、`retryDelays`）並 `start`。
  - `useUploadWork`：`submit` → `POST /v1/me/works`（本文 `sizeBytes`、`coverTimeMs`、`tags`、`description`、`serviceId`）→ 用回傳的 `uploadUrl` 上傳；建立失敗（422）→ `failed`、`error` 是 `workErrorMessage` 的文字、沒有開始上傳；上傳 `onError`（重試用完）→ `failed`、`error` 是「上傳沒有完成，請確認網路後再試一次」；`retry` 從斷掉的地方續傳（用同一個 `uploadUrl` 建立新的 `Upload` 再 `start`）；`cancel` → `abort` 並送出 `DELETE`。
  - 頁面 `works/new`：上傳中按返回 → 確認「離開會取消上傳」，按確定才 `cancel` 並離開；上傳中表單停用並顯示進度；`done` → 回到自己的設計師頁（`/designers/<自己的 id>`）。
  - 整合（真的路由）：首頁「上傳作品」→ 選影片 → 填描述和標籤 → 發布 → 進度 → 完成後回到設計師頁，作品分頁出現「處理中」的卡片。
  - `DesignerEntry`：設計師顯示「上傳作品」並呼叫 `onUpload`。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作。
- [x] **Step 4:** `pnpm --filter mobile typecheck && pnpm --filter mobile test && pnpm --filter mobile lint` 通過。
- [x] **Step 5:** 模擬器（iPhone 17 Pro；`VIDEO_HOST=local`，API、Metro 用不衝突的 port，不動 8080、8081；需要 development build，因為新增了有原生程式的套件）：上傳一支直式影片 → 處理中 → 已發布 → 出現在設計師頁 → 播放；上傳中關掉網路再打開會續傳；`make work-hide` 後顧客看不到、設計師看到原因。截圖：上傳表單、標籤建議、進度、作品分頁（各種狀態）、播放頁。結束後停掉自己啟動的程式。
- [x] **Step 6:** Commit：`Upload works from the app`

### Task 16: 用播放器的進度條選封面

使用者覺得滑桿不好看，改成畫布 M12：預覽就是影片本身，拖進度條選封面。

**Files:**
- Modify: `apps/mobile/src/features/work/components/CoverPicker.tsx`、`CoverPicker.test.tsx`、`UploadForm.tsx`（版面照 M12：「更換影片」移到標題右邊，預覽置中）、`UploadForm.test.tsx`、`apps/mobile/src/__tests__/work-upload.test.tsx`、`apps/mobile/package.json`、`pnpm-lock.yaml`（移除 `@react-native-community/slider`、`expo-video-thumbnails`）、`docs/android.md`（影片格式那一項不再提 `expo-video-thumbnails`）

**Interfaces:**
- Consumes: `expo-video` 的 `useVideoPlayer`、`VideoView`；`expo` 的 `useEvent`
- Produces: `CoverPicker` props 不變：`{ video: PickedVideo; disabled?: boolean; onChange: (coverTimeMs: number) => void }`；`defaultCoverTimeMs` 不變

- [x] **Step 1:** 測試（mock `expo-video` 的 player：`currentTime`、`duration`、`play`、`pause`、事件）：
  - 一開始 player 停在 `defaultCoverTimeMs` 那一格（`currentTime` 設成秒），靜音、不重播；顯示「封面 0:01」、左邊目前時間、右邊影片長度。
  - 在進度條上按下或拖到 50% → `currentTime` 設成影片長度的一半，`onChange` 收到對應的毫秒，時間文字跟著變；拖到軌道外會限制在 0 到影片長度之間。
  - 播放鍵（`accessibilityLabel` 「播放」）→ `play`；播放中變成「暫停」→ `pause`，`onChange` 收到暫停那一刻的 `currentTime`。
  - `disabled` 時進度條和播放鍵都沒有反應。
  - 進度條有 `accessibilityRole="adjustable"`、`accessibilityLabel="封面時間"` 和 `accessibilityValue`，`increment`／`decrement` 動作各移動 1 秒。
- [x] **Step 2:** 確認失敗。
- [x] **Step 3:** 實作。進度條用 RN 的 responder（`onStartShouldSetResponder`、`onResponderGrant`、`onResponderMove`，用 `onLayout` 量到的寬度換算），不新增套件；觸控區高 44pt，軌道 4pt、圓點 22pt。播放中用 `timeUpdate` 事件更新時間。預覽寬 180、9:16，置中。
- [x] **Step 4:** `pnpm --filter mobile typecheck && pnpm --filter mobile test && pnpm --filter mobile lint` 通過；`npx expo-doctor` 沒有新的問題；`grep -r "expo-video-thumbnails\|community/slider" apps/mobile/src apps/mobile/package.json` 沒有結果。
- [x] **Step 5:** Commit：`Pick the cover by scrubbing the video`

### App 收尾（協調者）

- [ ] reviewer 審查 App 分支相對於 server 分支的 diff。
- [ ] `make check-gen && make test && pnpm --filter mobile lint` 通過。
- [ ] 開 App PR（base 是 server 分支），server PR 合併後照 `CLAUDE.md` rebase 到 main。

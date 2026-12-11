# 設計師申請 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 依設計文件，讓使用者在 App 申請成為設計師、看到審核狀態，並由開發者用指令核准或駁回；核准後建立 `designers` 資料。

**Architecture:** 後端新增 `designer` 領域（`designer_applications`、`designers` 兩張表），申請和核准在交易裡以申請人的 advisory lock 依序執行；handler 新增兩個 operation，`User` 加上 `isDesigner`；`cmd/designer-review` 呼叫同一個 `designer.Service` 審核。App 新增 `features/designer`（表單、狀態、錯誤訊息、hooks）和兩個頁面，入口暫放在首頁。

**Tech Stack:** Go 1.27、bun、pgx、google/uuid（UUIDv7）、oapi-codegen strict server、Expo SDK 58、expo-router、TanStack Query（orval）、Jest（jest-expo）+ React Native Testing Library

**Spec:** `docs/superpowers/specs/2026-12-11-designer-application-design.md`

## Global Constraints

- 錯誤 `code` 與 HTTP status（逐字使用）：`INVALID_DISPLAY_NAME` 422、`INVALID_SHOP_NAME` 422、`INVALID_INSTAGRAM` 422、`INVALID_SKILLS` 422、`APPLICATION_PENDING` 409、`ALREADY_DESIGNER` 409；只給指令用的 `APPLICATION_NOT_FOUND` 404、`APPLICATION_NOT_PENDING` 409、`INVALID_REJECTION_REASON` 422。
- 欄位規則（先去掉前後空白，長度以 rune 計）：`displayName` 1–30；`shopName` 1–50；`instagram` 去掉開頭一個 `@`、轉小寫後符合 `^[a-z0-9._]{1,30}$`；`skills` 1–5 個、不重複、都在 enum 內；駁回原因 1–200。多個欄位都錯時依 displayName → shopName → instagram → skills 的順序回第一個。
- `DesignerSkill` enum 依序為 `hair`、`nail`、`lash`、`brow`、`makeup`（美髮、美甲、美睫、霧眉、彩妝）；存入時依這個順序排序。
- 狀態值：`pending`、`approved`、`rejected`。
- 一個帳號同時最多一筆 `pending`（部分唯一索引 `designer_applications_one_pending`）；已是設計師不能申請；`Apply` 和 `Approve` 在交易開頭取得 `pg_advisory_xact_lock(hashtextextended(<user id 字串>, 0))`。
- 規格只做新增，`make breaking` 必須通過。
- 請求驗證 middleware 只檢查規格上的必填、型別、enum、Content-Type、JSON 格式，失敗回 400 `BAD_REQUEST`（title「請求格式不正確」）；長度、格式、數量、不重複只在 domain 檢查，不寫進規格。
- 分層以根目錄 `CLAUDE.md` 為準：只有 `handler` import `api/gen`；`designer` 不查 `users` 表（只用外鍵）；App 依 `app/` → `features/` → `ui/`、`api/`、`lib/`，只有 `features/` 使用 `api/gen/`。
- App 顯示的錯誤依 `code` 對應中文，不顯示後端的 `title`。
- App 文案：說明「審核通過後就能上傳作品。我們會在 3 個工作天內回覆。」；底部說明「送出後，我們會透過你填的 Instagram 或店家確認身分。聯繫方式可以在審核通過後於個人頁設定。」
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。
- server 部分在 `.worktrees/designer-application`，App 部分在 `.worktrees/designer-application-app`；開始前 `make db-up`。

## Review Focus

- 使用者在送出鈕上連點兩下：兩個請求幾乎同時到達，只能有一筆 `pending`，另一個回 `APPLICATION_PENDING`（Task 1 的並行測試）。
- 中文稱呼或店名剛好 30／50 個字：以 rune 計，不能用 byte 長度誤判超過（Task 1 的邊界測試用中文字）。
- IG 欄位貼上 `  @Amy.Hair  `：前後空白、`@`、大寫都要被接受並正規化為 `amy.hair`；`@@amy`（兩個 `@`）要拒絕（Task 1）。
- 核准上一筆和再申請同時發生：不能出現已是設計師又有 `pending`（Task 2 的並行測試）。
- 被駁回後重新申請：表單要帶入上一次的內容，送出後首頁入口立刻變成「審核中」而不是停在「查看原因」（Task 7）。

---

## server 部分（Task 1–5）

### Task 1: designer 資料表與申請

**Files:**
- Create: `server/db/migrations/<時間戳>_create_designers.tx.up.sql`、`.tx.down.sql`（用 `make migrate-create name=create_designers` 建立）
- Create: `server/internal/designer/model.go`、`store.go`、`service.go`
- Test: `server/internal/designer/service_test.go`

**Interfaces:**
- Consumes: `db.DB.RunInTx`、`db.DB.Conn`、`apperr.New`、`dbtest.New`
- Produces:
  - `designer.NewService(d *db.DB) *designer.Service`
  - `type Skill string`；常數 `SkillHair = "hair"`、`SkillNail = "nail"`、`SkillLash = "lash"`、`SkillBrow = "brow"`、`SkillMakeup = "makeup"`；`var AllSkills = []Skill{SkillHair, SkillNail, SkillLash, SkillBrow, SkillMakeup}`
  - `type Status string`；`StatusPending`、`StatusApproved`、`StatusRejected`
  - `type ApplicationInput struct { DisplayName, ShopName, Instagram string; Skills []Skill }`
  - `type Application struct`（bun model，table `designer_applications`）：`ID uuid.UUID`、`UserID uuid.UUID`、`Status Status`、`DisplayName`、`ShopName`、`Instagram string`、`Skills []Skill`（`bun:",array"`）、`RejectionReason *string`、`CreatedAt time.Time`、`ReviewedAt *time.Time`、`UpdatedAt time.Time`
  - `type Designer struct`（bun model，table `designers`）：`UserID uuid.UUID`（pk）、`ApplicationID uuid.UUID`、`DisplayName string`、`Instagram *string`、`Skills []Skill`、`CreatedAt`、`UpdatedAt time.Time`
  - `(*Service).Apply(ctx, userID uuid.UUID, in ApplicationInput) (*Application, error)`
  - `(*Service).LatestApplication(ctx, userID uuid.UUID) (*Application, error)`（沒有時 `nil, nil`）
  - `(*Service).IsDesigner(ctx, userID uuid.UUID) (bool, error)`
  - 錯誤變數：`ErrInvalidDisplayName`、`ErrInvalidShopName`、`ErrInvalidInstagram`、`ErrInvalidSkills`、`ErrApplicationPending`、`ErrAlreadyDesigner`（Task 2 再加三個）

- [x] **Step 1: 寫 migration**

依設計文件 §3.1 的兩張表，欄位、型別、外鍵（`on delete cascade`）照表。另外：
- `check (status in ('pending','approved','rejected'))`
- `check ((status = 'rejected') = (rejection_reason is not null))`
- `check ((status = 'pending') = (reviewed_at is null))`
- `create unique index designer_applications_one_pending on designer_applications (user_id) where status = 'pending'`
- `create index designer_applications_user_created on designer_applications (user_id, created_at desc)`
- down：先 `drop table designers`，再 `drop table designer_applications`。

Run: `make migrate && cd server && go test ./db/migrations/`
Expected: PASS（`TestDownThenUpRoundTrip` 會驗證 down/up）

- [x] **Step 2: 寫失敗的測試**（`service_test.go`，`newTestService(t)` 用 `dbtest.New(t)`，並用 `auth.NewService(d, redistest.New(t)).Register` 或直接 `INSERT INTO users` 建立使用者；`designer` 的正式程式碼不能 import `auth`，測試可以用 SQL 建 user）

```go
func TestApplyCreatesPendingApplication(t *testing.T)
// in := ApplicationInput{DisplayName: " Amy ", ShopName: " Mori Hair 信義店 ", Instagram: "  @Amy.Hair  ", Skills: []Skill{SkillMakeup, SkillHair}}
// 斷言：Status == StatusPending；DisplayName == "Amy"；ShopName == "Mori Hair 信義店"；Instagram == "amy.hair"；
//       Skills == []Skill{SkillHair, SkillMakeup}（依 enum 排序）；ID.Version() == 7；RejectionReason == nil；ReviewedAt == nil
//       LatestApplication 回同一筆

func TestApplyValidatesInput(t *testing.T) // table-driven，want 為錯誤變數：
// displayName "" / "   " → ErrInvalidDisplayName；strings.Repeat("美", 30) 通過；strings.Repeat("美", 31) → ErrInvalidDisplayName
// shopName "" → ErrInvalidShopName；strings.Repeat("店", 50) 通過；51 → ErrInvalidShopName
// instagram "" / "@" / "@@amy" / "amy hair" / "艾米" / strings.Repeat("a", 31) → ErrInvalidInstagram；"@" + strings.Repeat("a", 30) 通過
// skills nil / []Skill{} / []Skill{SkillHair, SkillHair} / []Skill{"cut"} → ErrInvalidSkills
// 全部欄位都錯 → ErrInvalidDisplayName（順序）

func TestApplyRejectsSecondPendingApplication(t *testing.T)   // 第二次 → ErrApplicationPending
func TestApplyConcurrentSubmitsCreateOnePending(t *testing.T) // 10 個 goroutine 同時 Apply 同一個 user：恰好 1 個成功，其餘 ErrApplicationPending
func TestApplyRejectsExistingDesigner(t *testing.T)          // 直接 INSERT 一筆 approved 申請和 designers → ErrAlreadyDesigner
func TestLatestApplicationNilWhenNone(t *testing.T)          // nil, nil
func TestIsDesigner(t *testing.T)                            // 無 designers → false；有 → true
```

Run: `cd server && go test ./internal/designer/`
Expected: FAIL（package 尚未實作）

- [x] **Step 3: 實作 model.go、store.go、service.go**

- `Apply`：先驗證與正規化（純函式 `normalizeInput(in) (ApplicationInput, error)`），再 `RunInTx`：`SELECT pg_advisory_xact_lock(hashtextextended(?, 0))`（參數 `userID.String()`）→ 已是設計師回 `ErrAlreadyDesigner` → 新增；`pgconn.PgError` code `23505` 且 `ConstraintName == "designer_applications_one_pending"` 轉 `ErrApplicationPending`。不要先查 pending 再寫。
- 錯誤標題：`ErrInvalidDisplayName` 「姓名或稱呼需要 1 到 30 個字」、`ErrInvalidShopName` 「任職店家需要 1 到 50 個字」、`ErrInvalidInstagram` 「Instagram 帳號格式不正確」、`ErrInvalidSkills` 「請選擇 1 到 5 個擅長項目」、`ErrApplicationPending` 「已經有一筆申請在審核中」、`ErrAlreadyDesigner` 「你已經是設計師」。
- 時間用 `time.Now().UTC().Truncate(time.Microsecond)`，比照 `auth`。

- [x] **Step 4: 測試通過**

Run: `cd server && go vet ./... && go test ./internal/designer/ ./db/migrations/`
Expected: PASS

- [x] **Step 5: Commit**

```bash
git add server/db/migrations server/internal/designer
git commit -m "Add designer applications with validation and one pending per user"
```

### Task 2: 核准、駁回與待審清單

**Files:**
- Modify: `server/internal/designer/model.go`、`store.go`、`service.go`
- Test: `server/internal/designer/service_review_test.go`

**Interfaces:**
- Consumes: Task 1 的型別與 `Apply`
- Produces:
  - `(*Service).ListPending(ctx) ([]Application, error)`（`created_at` 由舊到新）
  - `(*Service).Approve(ctx, applicationID uuid.UUID) (*Application, error)`
  - `(*Service).Reject(ctx, applicationID uuid.UUID, reason string) (*Application, error)`
  - 錯誤變數：`ErrApplicationNotFound`（404，「找不到這筆申請」）、`ErrApplicationNotPending`（409，「這筆申請已經審核過」）、`ErrInvalidRejectionReason`（422，「駁回原因需要 1 到 200 個字」）

- [x] **Step 1: 寫失敗的測試**

```go
func TestApproveCreatesDesigner(t *testing.T)
// Apply → Approve：回傳 Status == StatusApproved、ReviewedAt != nil；IsDesigner == true；
// designers 那筆的 DisplayName、*Instagram、Skills 和申請一致，ApplicationID == 申請 ID

func TestRejectStoresReasonAndAllowsReapply(t *testing.T)
// Reject(id, "  IG 找不到作品  ") → Status rejected、*RejectionReason == "IG 找不到作品"、ReviewedAt != nil、IsDesigner false
// 再 Apply 成功；LatestApplication 回新的一筆；舊的一筆仍存在（以 SQL count == 2 驗證）

func TestReviewOnlyPending(t *testing.T)
// Approve 後再 Approve 或 Reject → ErrApplicationNotPending；Reject 後再 Approve → ErrApplicationNotPending
// 不存在的 uuid → ErrApplicationNotFound（Approve 和 Reject 都測）

func TestRejectValidatesReason(t *testing.T)
// "" / "   " / strings.Repeat("因", 201) → ErrInvalidRejectionReason；strings.Repeat("因", 200) 通過

func TestApproveRollsBackWhenDesignerInsertFails(t *testing.T)
// Apply 後用 SQL 先塞一筆同 user_id 的 designers（application_id 指向這筆申請）→ Approve 回錯誤
// 申請仍是 pending、reviewed_at 仍為 null

func TestApproveAndReapplyConcurrently(t *testing.T)
// 有一筆 pending；兩個 goroutine 同時 Approve(該筆) 與 Apply(同 user)，重複 20 次（每次新 user）
// 每次：Approve 成功；Apply 的錯誤是 ErrAlreadyDesigner 或 ErrApplicationPending；最後 IsDesigner true 且沒有 pending（SQL 驗證）

func TestListPendingOldestFirst(t *testing.T)
// 三個 user 各申請一次，其中一筆被駁回 → ListPending 回另外兩筆，依 CreatedAt 由舊到新
```

Run: `cd server && go test ./internal/designer/`
Expected: FAIL

- [x] **Step 2: 實作**

- `Approve`：`RunInTx` → 依 ID 取申請的 `user_id`（不存在 → `ErrApplicationNotFound`）→ advisory lock（同 Task 1 的 key）→ `UPDATE designer_applications SET status='approved', reviewed_at=?, updated_at=? WHERE id=? AND status='pending' RETURNING *`，沒有列 → `ErrApplicationNotPending` → INSERT `designers`（Instagram 取申請的值）。
- `Reject`：先驗證原因（去空白，1–200 rune）；不需要 lock；同樣以 `WHERE status='pending'` 更新並寫入 `rejection_reason`；不存在 → `ErrApplicationNotFound`、非 pending → `ErrApplicationNotPending`（更新 0 列時再查一次是否存在來區分）。

- [x] **Step 3: 測試通過**

Run: `cd server && go vet ./... && go test -race ./internal/designer/`
Expected: PASS

- [x] **Step 4: Commit**

```bash
git add server/internal/designer
git commit -m "Approve and reject designer applications"
```

### Task 3: API、handler 與 apisrv

**Files:**
- Modify: `api/openapi.yaml`
- Generated: `server/internal/api/gen/`、`apps/mobile/src/api/gen/`（`make gen`）
- Create: `server/internal/handler/designer.go`
- Modify: `server/internal/handler/handler.go`、`auth.go`、`router.go`
- Modify: `server/cmd/apisrv/main.go`
- Test: `server/internal/handler/designer_test.go`；修改 `handler_test.go` 的 `newServer`

**Interfaces:**
- Consumes: Task 1、2 的 `designer.Service`
- Produces:
  - `handler.NewRouter(cfg Config, authSvc *auth.Service, designerSvc *designer.Service) (http.Handler, error)`
  - OpenAPI：operationId `createDesignerApplication`（`POST /v1/designer-applications`）、`getMyDesignerApplication`（`GET /v1/me/designer-application`），tag `designer`，兩者 `security: [{bearerAuth: []}]`
  - schemas：`DesignerSkill`（enum，順序同 Global Constraints）、`DesignerApplicationStatus`（enum `pending`、`approved`、`rejected`）、`DesignerApplicationInput`、`DesignerApplication`、`MyDesignerApplication`（`application` 必填，`allOf: [$ref DesignerApplication]` + `nullable: true`）；`User` 新增必填 `isDesigner: boolean`
  - App 端會用到的產生名稱：`@/api/gen/endpoints/designer/designer` 的 `useCreateDesignerApplication`、`useGetMyDesignerApplication`、`getGetMyDesignerApplicationQueryKey`

- [x] **Step 1: 改規格並產生程式碼**

欄位與必填依設計文件 §2.2；`DesignerApplication` 的 `rejectionReason`、`reviewedAt` 非必填。`POST` 的錯誤用既有的 `default: $ref Problem`。

Run: `make gen && make breaking`
Expected: `make gen` 成功；`make breaking` 沒有 ERR

- [x] **Step 2: 寫失敗的 handler 測試**

`newServer` 改為同時建立 `designer.NewService(d)`（與 auth 共用同一個 `dbtest.New(t)`），並回傳 `*designer.Service` 讓測試直接核准。

```go
func TestDesignerApplicationRequiresLogin(t *testing.T)
// POST 和 GET 不帶 token → 401 UNAUTHENTICATED

func TestDesignerApplicationFlow(t *testing.T)
// 註冊 → 回應 user.isDesigner == false
// GET /v1/me/designer-application → 200 {"application": null}
// POST {"displayName":"Amy","shopName":"Mori Hair","instagram":"@Amy","skills":["makeup","hair"]}
//   → 201，status "pending"，instagram "amy"，skills ["hair","makeup"]，沒有 rejectionReason、reviewedAt
// 再 POST 同樣內容 → 409 APPLICATION_PENDING
// GET → 200，application.id 等於剛建立的 id
// designerSvc.Approve(id) → GET /v1/me 的 isDesigner == true；重新登入回應的 user.isDesigner == true
// 再 POST → 409 ALREADY_DESIGNER

func TestDesignerApplicationValidationErrors(t *testing.T)
// displayName "" → 422 INVALID_DISPLAY_NAME；instagram "a b" → 422 INVALID_INSTAGRAM；skills [] → 422 INVALID_SKILLS
// skills ["cut"] → 422 INVALID_SKILLS（目前沒有請求驗證 middleware，見設計文件 §2.3）
// 皆為 application/problem+json

func TestRejectedApplicationShowsReason(t *testing.T)
// POST → designerSvc.Reject(id, "IG 找不到作品") → GET 的 status "rejected"、rejectionReason "IG 找不到作品"、有 reviewedAt
```

Run: `cd server && go test ./internal/handler/`
Expected: FAIL（編譯錯誤：handler 尚未實作新 operation）

- [x] **Step 3: 實作**

- `designer.go`：`CreateDesignerApplication`、`GetMyDesignerApplication`；user id 用 `auth.UserIDFrom(ctx)`；`toDesignerApplication(*designer.Application) gen.DesignerApplication`。
- `auth.go`：`GetMe` 和 `Login` 呼叫 `h.designer.IsDesigner`；`Register` 一律 `false`。`toUser` 改為接收 `isDesigner bool`。
- `router.go`、`handler.go`：`Handler` 多一個 `designer *designer.Service`。
- `cmd/apisrv/main.go`：組裝 `designer.NewService(database)`。

- [x] **Step 4: 測試通過**

Run: `make check-gen && make test`
Expected: 兩者都通過（`check-gen` 需要先 commit 或在 commit 後執行；commit 前至少 `make test`）

- [x] **Step 5: Commit**

```bash
git add api/openapi.yaml server apps/mobile/src/api/gen
git commit -m "Expose designer applications and isDesigner in the API"
```

### Task 4: 審核指令與文件

**Files:**
- Create: `server/cmd/designer-review/main.go`
- Test: `server/cmd/designer-review/main_test.go`
- Modify: `Makefile`、`CLAUDE.md`

**Interfaces:**
- Consumes: `designer.Service` 的 `ListPending`、`Approve`、`Reject`
- Produces: `make designer-applications`、`make designer-approve id=<id>`、`make designer-reject id=<id> reason="<原因>"`

- [x] **Step 1: 寫失敗的測試**

`main.go` 把邏輯放在 `run(ctx context.Context, args []string, svc reviewer, out io.Writer) error`，其中 `reviewer` 是測試用的小 interface（`ListPending`、`Approve`、`Reject` 三個方法，簽名同 `designer.Service`）；`main` 讀 `DATABASE_URL`、組裝真的 service。

```go
func TestRunParsesCommands(t *testing.T)
// 用 fake reviewer：
// ["list"] → 呼叫 ListPending，每筆輸出一行，含 id、稱呼、店家、IG、擅長項目
// ["approve", "<uuid>"] → Approve 收到該 uuid
// ["reject", "<uuid>", "IG", "找不到"] → Reject 收到 reason "IG 找不到"（其餘參數以空白連接）
// [] / ["approve"] / ["approve", "not-a-uuid"] / ["reject", "<uuid>"] / ["unknown"] → 回傳錯誤，訊息含用法

func TestRunReportsAppErrorCode(t *testing.T)
// fake Approve 回 designer.ErrApplicationNotPending → run 回傳的錯誤訊息含 "APPLICATION_NOT_PENDING"
```

Run: `cd server && go test ./cmd/designer-review/`
Expected: FAIL

- [x] **Step 2: 實作 `main.go` 與 Makefile**

- 錯誤時 `main` 把錯誤印到 stderr、`os.Exit(1)`；成功時印出審核後的狀態一行。
- Makefile 新增三個 target（加進 `.PHONY`），比照 `migrate` 的寫法：`cd server && go run ./cmd/designer-review list` 等；`reason` 以 `"$(reason)"` 傳入。每個 target 上方加 `##` 說明，註明「管理後台完成前的暫時做法」。

- [x] **Step 3: 更新 `CLAUDE.md`**

在「## 資料庫」一節後新增「## 設計師申請審核」小節：說明三個指令、先 `make designer-applications` 取得 id，以及這是管理後台（開發順序 2.6）完成前的暫時做法。

- [x] **Step 4: 驗證**

Run: `cd server && go test ./cmd/designer-review/`，然後手動：`make migrate && make api`（另一個終端），以 curl 註冊、送出申請，`make designer-applications` 看得到、`make designer-approve id=<id>` 成功、再執行一次回 `APPLICATION_NOT_PENDING` 且結束碼非 0。
Expected: 測試 PASS；手動流程如上

- [x] **Step 5: Commit**

```bash
git add server/cmd/designer-review Makefile CLAUDE.md
git commit -m "Add designer-review command to approve or reject applications"
```

### Task 5: 請求驗證 middleware

設計文件 §2.4。這個任務在 Task 1–4 完成後追加（使用者決定，2026-12-11）。

**Files:**
- Create: `server/internal/handler/validate.go`
- Modify: `server/internal/handler/router.go`
- Modify: `server/go.mod`、`server/go.sum`（kin-openapi 的 `routers/gorillamux` 需要 `github.com/gorilla/mux`）
- Test: `server/internal/handler/validate_test.go`；修改 `designer_test.go`

**Interfaces:**
- Consumes: `gen.GetSpec()`、`problem.go` 的 `writeProblem`
- Produces: `requestValidator(spec *openapi3.T) (func(http.Handler) http.Handler, error)`（package 內部），`NewRouter` 以 `r.Use(middleware.RequestID, middleware.Recoverer, validator)` 掛上

- [x] **Step 1: 寫失敗的測試**

`validate_test.go`（`handler_test` package，用既有的 `newServer`、`call`、`wantProblem`、`registerUser`）：

```go
func TestRequestValidationRejectsSpecViolations(t *testing.T)
// 帶 token POST /v1/designer-applications，以下都回 400 BAD_REQUEST（application/problem+json）：
//   skills ["cut"]；缺 instagram；displayName 是數字 123；skills 是字串 "hair"
// POST /v1/auth/register 缺 password → 400 BAD_REQUEST
// POST /v1/auth/login body 是 `{"email":`（JSON 不完整）→ 400 BAD_REQUEST
// POST /v1/designer-applications 帶正確 JSON 但 Content-Type 是 text/plain → 400 BAD_REQUEST

func TestRequestValidationLeavesDomainRulesToService(t *testing.T)
// displayName "" → 422 INVALID_DISPLAY_NAME；skills [] → 422 INVALID_SKILLS；
// skills ["hair","hair","nail","lash","brow","makeup"] → 422 INVALID_SKILLS
// 多出規格沒有的欄位（例如 "note":"x"）且其餘正確 → 201

func TestRequestValidationKeepsAuthAndRouting(t *testing.T)
// 不帶 token、body 正確 → 401 UNAUTHENTICATED
// 不帶 token、skills ["cut"] → 400 BAD_REQUEST（設計文件 §2.4 的已知順序）
// GET /v1/does-not-exist → 404；DELETE /v1/me → 405（皆不是 400）
// GET /v1/me、GET /v1/me/designer-application 帶 token → 200（沒有 body 的請求照常通過）
```

`designer_test.go` 的 `TestDesignerApplicationValidationErrors` 移除 `skills ["cut"]` 那一筆（改由上面的測試涵蓋）。

Run: `cd server && go test ./internal/handler/`
Expected: FAIL（`skills ["cut"]` 仍回 422 等）

- [x] **Step 2: 實作**

- `requestValidator`：複製一份規格後把 `Servers` 設為 nil，用 `gorillamux.NewRouter` 建路由；`FindRoute` 失敗（找不到路徑或方法）就交給下一層。找到時呼叫 `openapi3filter.ValidateRequest`，`Options` 設 `AuthenticationFunc: openapi3filter.NoopAuthenticationFunc`，不驗證回應。失敗時 `slog.InfoContext` 記下錯誤，`writeProblem(w, 400, "BAD_REQUEST", "請求格式不正確")`，不呼叫下一層。
- `ValidateRequest` 讀完 body 後會放回 `r.Body`，下一層照常解碼；Flow 測試的 201 就是證明。
- 規格只載入一次：`NewRouter` 已經呼叫的 `gen.GetSpec()` 結果傳給 `requestValidator` 和 `protectedOperations`。

- [x] **Step 3: 測試通過**

Run: `cd server && go mod tidy && go test ./internal/handler/ && cd .. && make test`
Expected: PASS

- [x] **Step 4: Commit**

```bash
git add server
git commit -m "Validate requests against the OpenAPI spec"
```

---

## App 部分（Task 6–7）

> server PR 合併後，在 `.worktrees/designer-application-app`（分支 `feat/designer-application-app`）執行。開始前先看畫布 M5（`project/ProApply.dc.html`）。

### Task 6: designer feature

**Files:**
- Create: `apps/mobile/src/features/designer/skills.ts`
- Create: `apps/mobile/src/features/designer/validation.ts`
- Create: `apps/mobile/src/features/designer/errors.ts`
- Create: `apps/mobile/src/features/designer/hooks/useDesignerApplication.ts`
- Create: `apps/mobile/src/features/designer/components/ApplicationForm.tsx`
- Create: `apps/mobile/src/features/designer/components/ApplicationStatus.tsx`
- Create: `apps/mobile/src/features/designer/components/DesignerEntry.tsx`
- Test: 每個檔案旁的 `*.test.ts(x)`

**Interfaces:**
- Consumes: Task 3 產生的 hooks 與型別（`DesignerApplication`、`DesignerApplicationInput`、`DesignerSkill`）、`useGetMe` 的 `isDesigner`
- Produces:
  - `skillOptions: { value: DesignerSkill; label: string }[]`（順序與標籤：hair 美髮、nail 美甲、lash 美睫、brow 霧眉、makeup 彩妝）
  - `validateApplication(input: DesignerApplicationInput): Partial<Record<'displayName' | 'shopName' | 'instagram' | 'skills', string>>`
  - `designerErrorMessage(error: unknown): string`
  - `useMyDesignerApplication(): { application: DesignerApplication | null | undefined; isLoading: boolean; refetch: () => void }`
  - `useSubmitDesignerApplication()`：包裝 `useCreateDesignerApplication`，成功後 invalidate `getGetMyDesignerApplicationQueryKey()` 和 `getGetMeQueryKey()`
  - `<ApplicationForm initial?: DesignerApplicationInput; pending: boolean; error?: string; onSubmit: (input: DesignerApplicationInput) => void />`
  - `<ApplicationStatus application: DesignerApplication; onReapply: () => void />`
  - `<DesignerEntry isDesigner: boolean; application: DesignerApplication | null | undefined; onApply: () => void; onOpenStatus: () => void />`

- [ ] **Step 1: 寫失敗的測試**

```ts
// validation.test.ts
validateApplication({ displayName: '美'.repeat(30), shopName: '店'.repeat(50), instagram: '  @Amy.Hair ', skills: ['hair'] }) // → {}
validateApplication({ displayName: ' ', shopName: '', instagram: '@@amy', skills: [] })
// → { displayName: '請填寫 1 到 30 個字的姓名或稱呼', shopName: '請填寫 1 到 50 個字的店名', instagram: 'Instagram 帳號只能有英文、數字、底線和句點，最多 30 個字', skills: '請至少選一個擅長項目' }
// '美'.repeat(31) → displayName 有錯；'a'.repeat(31) → instagram 有錯；skills 5 個全選 → 無錯

// errors.test.ts：每個 code 的訊息
// INVALID_DISPLAY_NAME、INVALID_SHOP_NAME、INVALID_INSTAGRAM、INVALID_SKILLS → 與 validation 相同的文字
// APPLICATION_PENDING → '你已經有一筆申請在審核中'；ALREADY_DESIGNER → '你已經是設計師了'
// 其他 ApiError → '發生錯誤，請稍後再試'；非 ApiError → '無法連線，請檢查網路'

// ApplicationForm.test.tsx
// 顯示標題「申請成為設計師」和 Global Constraints 的兩段文案
// 點「美髮」「彩妝」後 accessibilityState.selected 為 true，再點一次取消
// 欄位空白按「送出申請」→ 顯示欄位錯誤、不呼叫 onSubmit
// 合法輸入 → onSubmit 收到 { displayName, shopName, instagram（原樣，正規化交給後端）, skills（依 skillOptions 順序）}
// initial 有值時欄位與標籤預先帶入
// error prop → 顯示在送出鈕上方

// ApplicationStatus.test.tsx
// pending → 「審核中」、送出時間（YYYY/MM/DD）、稱呼／店家／@instagram／擅長項目標籤；沒有「重新申請」
// rejected → 「申請未通過」、駁回原因、「重新申請」按鈕呼叫 onReapply
// approved → 「你已經是設計師」

// DesignerEntry.test.tsx：依設計文件 §4.1 的四種狀態顯示文字；isDesigner 時不可點（沒有 button role）
```

Run: `pnpm --filter mobile test -- features/designer`
Expected: FAIL

- [ ] **Step 2: 實作**

- 表單版面依畫布 M5；鍵盤行為比照 `features/auth/components/AuthForm.tsx`（點空白收起、`KeyboardAvoidingView`、Enter 跳下一欄、鍵盤出現時捲到底）。不要把 AuthForm 抽成共用元件，這輪只複製需要的行為。
- 擅長項目標籤用 `Pressable`，`accessibilityRole="button"`、`accessibilityState={{ selected }}`；選取時 `accent` 底白字，未選 `surface` 底 `border` 外框。
- 狀態頁卡片用 `surface` 底、`divider` 外框；字型用 `ui/theme.ts` 的 `fonts`。

- [ ] **Step 3: 測試通過**

Run: `pnpm --filter mobile typecheck && pnpm --filter mobile test --ci`
Expected: PASS

- [ ] **Step 4: Commit**

```bash
git add apps/mobile/src/features/designer
git commit -m "Add the designer application form, status and entry components"
```

### Task 7: 頁面、入口與模擬器驗證

**Files:**
- Create: `apps/mobile/src/app/designer/apply.tsx`、`apps/mobile/src/app/designer/application.tsx`
- Modify: `apps/mobile/src/app/index.tsx`、`apps/mobile/src/app/_layout.tsx`
- Test: `apps/mobile/src/__tests__/designer.test.tsx`

**Interfaces:**
- Consumes: Task 6 的元件與 hooks、`useCurrentUser`
- Produces: 路由 `/designer/apply`、`/designer/application`

- [ ] **Step 1: 寫失敗的測試**（mock `@/api/gen/endpoints/designer/designer` 與 `expo-router`，比照 `src/__tests__/register.test.tsx`）

```tsx
// apply 頁：最近一筆是 rejected 時，表單帶入那筆的內容；沒有申請時欄位空白
// apply 頁：送出成功 → router.replace('/designer/application')
// apply 頁：已有 pending（直接打開網址）→ router.replace('/designer/application')
// application 頁：依狀態顯示 ApplicationStatus；「重新申請」→ router.push('/designer/apply')
// 首頁：顯示 DesignerEntry；沒有申請時點擊 → router.push('/designer/apply')；pending/rejected → router.push('/designer/application')
```

Run: `pnpm --filter mobile test -- __tests__/designer`
Expected: FAIL

- [ ] **Step 2: 實作**

- `_layout.tsx`：在 `Stack.Protected guard={status === 'signedIn'}` 裡加 `<Stack.Screen name="designer" />`（或兩個子路由），讓兩頁只有登入後能進。
- application 頁在 focus 時 `refetch`（`useFocusEffect`），讓指令核准或駁回後回到頁面能看到新狀態。
- 首頁在 email 與登出按鈕之間放 `DesignerEntry`。

- [ ] **Step 3: 測試通過**

Run: `make test`
Expected: PASS

- [ ] **Step 4: 模擬器驗證**

`make db-up && make migrate && make api`，App 跑在 iPhone 模擬器：申請 → 首頁顯示「設計師申請審核中」→ `make designer-reject id=<id> reason="IG 找不到作品"` → 狀態頁看到原因 → 重新申請（內容帶入）→ 首頁顯示審核中 → `make designer-approve id=<id>` → 首頁顯示「你已經是設計師」。截圖附在 PR。

- [ ] **Step 5: Commit**

```bash
git add apps/mobile/src/app apps/mobile/src/__tests__/designer.test.tsx
git commit -m "Add designer application pages and the home entry"
```

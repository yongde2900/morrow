# 設計師頁、聯繫方式與服務項目 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 設計師可以編輯聯繫方式和服務項目，任何登入的人可以看設計師頁（M3）。

**Architecture:** designer 領域加上聯繫方式欄位、`designer_services` 表、`hidden_at` 和文字正規化；新增 6 個 API。App 的 `features/designer` 加上 M3、M9、M10、M11。先做 server 部分（Task 1–3）開 server PR，合併後從新的 main 開 `feat/designer-page-app` 做 App 部分（Task 4–6）。

**Tech Stack:** Go（chi、oapi-codegen strict、bun）、Postgres；Expo Router、TanStack Query（orval）、Reanimated、Gesture Handler、expo-web-browser、Jest

**Spec:** `docs/superpowers/specs/2026-12-12-designer-page-design.md`

## Global Constraints

- 驗證規則逐字照設計文件「驗證」：LINE ID `^@?[a-z0-9._-]{4,20}$`（先 trim、轉小寫）；電話移除空白和 `-` 後 `^\+?[0-9]{8,15}$`；預約連結 `https://`、有主機、≤ 500 字元；服務名稱 1–40 字；時間 5–600 或不填；價格 0–1,000,000；每人最多 30 個服務。
- 文字正規化：移除 U+200B–U+200D、U+2060、U+FEFF，trim，含其他 Unicode Cc 為格式錯誤，長度以 rune 計。用在服務名稱、聯繫方式四個欄位、申請的姓名和店家名稱。實作在 `server/internal/textutil`（`Normalize(s string) (string, bool)`），不在 designer 領域。
- 錯誤碼與狀態：`INVALID_LINE_ID`、`INVALID_INSTAGRAM`、`INVALID_PHONE`、`INVALID_BOOKING_URL`、`INVALID_SERVICE_NAME`、`INVALID_SERVICE_DURATION`、`INVALID_SERVICE_PRICE`、`INVALID_SERVICE_ORDER`（422）；`TOO_MANY_SERVICES`（409）；`NOT_DESIGNER`（403）；`SERVICE_NOT_FOUND`、`DESIGNER_NOT_FOUND`（404）。
- 規格只新增，向下相容；所有新 API 都要登入。
- 分層以 `CLAUDE.md` 為準；`designer_services.designer_id` FK `ON DELETE CASCADE`，索引 `(designer_id, position)`。
- 一個 PR 只改一端：Task 1–3 是 server PR，Task 4–6 是 App PR。
- App 文案逐字照設計文件；M11 不用原生 modal。
- commit 訊息只寫變更內容，不加署名行。
- 完成前：`make db-up`、`make check-gen`、`make test`。

## Review Focus

- 兩個請求同時新增服務：總數不能超過 30，`position` 不重複（Task 3 並行測試）。
- 排序送來的 id 少一個、多一個、重複、或含別人的服務 → `INVALID_SERVICE_ORDER`，順序不變（Task 3）。
- 只含零寬字元的服務名稱 → `INVALID_SERVICE_NAME`（Task 1、3）。
- 刪除中的設計師 → `GET /v1/designers/{id}` 404；取消刪除後恢復（Task 2）。
- App 排序 API 失敗時清單回到原本的順序（Task 6）。

---

## Server 部分

### Task 1: 資料表、文字正規化、隱藏

**Files:**
- Create: `server/db/migrations/<時間>_designer_profile.tx.up.sql`、`.tx.down.sql`（用 `make migrate-create name=designer_profile`）、`server/internal/domain/designer/text.go`、`text_test.go`
- Modify: `server/internal/domain/designer/model.go`、`service.go`、`store.go`、`service_test.go`、`server/internal/flow/account/account.go`、`account_test.go`

**Interfaces:**
- Produces:
  - `Designer` 加上 `LineID *string`、`Phone *string`、`BookingURL *string`、`HiddenAt *time.Time`
  - `type ServiceItem struct`（`bun:"table:designer_services"`）：`ID uuid.UUID`、`DesignerID uuid.UUID`、`Name string`、`DurationMinutes *int`、`Price int`、`PriceIsStarting bool`、`Position int`、`CreatedAt`、`UpdatedAt time.Time`
  - `func normalizeText(s string) (string, bool)`：回傳正規化後的字串；含控制字元時 `ok == false`
  - `func (s *Service) HideUser(ctx context.Context, userID uuid.UUID) error`、`UnhideUser`：設定／清除 `hidden_at`；不是設計師時不做事、不回錯誤

- [ ] **Step 1:** 測試：
  - `text_test.go`（table-driven）：`"​剪髮‍"` → `"剪髮", true`；`"  剪髮 "` → `"剪髮", true`；`"﻿⁠"` → `"", true`；`"剪\n髮"` → `false`；`"剪‌髮"` → `"剪髮", true`。
  - `service_test.go`：申請姓名 `"​"` → `ErrInvalidDisplayName`；店家 `"店​名"` 存成 `"店名"`。
  - `service_test.go`：核准後 `HideUser` → 該列 `hidden_at` 非 NULL；`UnhideUser` → NULL；對不是設計師的 user 呼叫兩者都回 `nil`。
  - `account_test.go`：申請刪除後設計師 `hidden_at` 非 NULL（和帳號狀態同一交易）；取消刪除後為 NULL。
  - migration 往返：`make migrate` 之後 down 再 up 沒有錯（照現有 migration 測試的做法；沒有就跑 `dbtest.New(t)` 確認表存在）。
- [ ] **Step 2:** 確認失敗。
- [ ] **Step 3:** 實作。migration 依設計文件「資料」；`normalizeInput` 的姓名、店家改用 `normalizeText`；`flow/account` 的 `hide`、`unhide` 換成 designer 的 `HideUser`、`UnhideUser`。
- [ ] **Step 4:** `make db-up && make migrate && cd server && go vet ./... && go test -count=1 ./...` 通過。
- [ ] **Step 5:** Commit：`Add designer contact columns, services table and hiding`

### Task 2: 設計師頁與聯繫方式 API

**Files:**
- Modify: `api/openapi.yaml`、`server/internal/domain/designer/model.go`、`service.go`、`store.go`、`service_test.go`、`server/internal/handler/designer.go`、`designer_test.go`；`make gen` 的產出（兩邊 `api/gen/`）
- Create: `server/internal/domain/designer/service_profile.go`（太長時）

**Interfaces:**
- Consumes: Task 1 的欄位、`normalizeText`、`ServiceItem`
- Produces:
  - `type Profile struct { Designer Designer; Services []ServiceItem }`
  - `func (s *Service) Profile(ctx context.Context, userID uuid.UUID) (*Profile, error)`：不是設計師或 `hidden_at` 非 NULL → `ErrDesignerNotFound`；`Services` 依 `position`
  - `type ContactInput struct { LineID, Instagram, Phone, BookingURL string }`
  - `func (s *Service) UpdateContact(ctx context.Context, userID uuid.UUID, in ContactInput) (*Designer, error)`：不是設計師 → `ErrNotDesigner`；空字串存 NULL
  - API：`GET /v1/designers/{userId}`（`getDesigner`）→ `DesignerProfile`；`PUT /v1/me/designer/contact`（`updateMyDesignerContact`）→ `DesignerContact`
  - schema：`DesignerProfile { userId, displayName, skills, instagram?, lineId?, phone?, bookingUrl?, services: DesignerService[] }`、`DesignerContact { lineId?, instagram?, phone?, bookingUrl? }`、`DesignerService { id, name, durationMinutes?, price, priceIsStarting }`

- [ ] **Step 1:** 測試：
  - service：`UpdateContact` 各欄位的合法／不合法值（LINE `amber.mori`、`@abc1234` 合法，`abc`、`a b c d` 不合法；電話 `0912-345 678` 存 `0912345678`、`+886912345678` 合法、`1234567` 不合法；預約 `http://x.com`、`https://` 不合法，`https://example.com/book` 合法，501 字元不合法；IG `@Amber.Mori` 存 `amber.mori`）；送空字串清成 NULL；非設計師 → `ErrNotDesigner`。
  - service：`Profile` 回傳資料和依 position 排序的服務；`HideUser` 後 → `ErrDesignerNotFound`；不存在的 id → `ErrDesignerNotFound`。
  - handler（httptest）：`GET /v1/designers/{id}` 200 的 JSON 沒填欄位不出現；404 problem；沒登入 401。`PUT /v1/me/designer/contact` 200、422 `INVALID_PHONE`、403 `NOT_DESIGNER`。
- [ ] **Step 2:** 確認失敗。
- [ ] **Step 3:** 先改 `api/openapi.yaml`，`make gen`，再實作 service、store、handler。
- [ ] **Step 4:** `make check-gen && make breaking && cd server && go vet ./... && go test -count=1 ./...`；`pnpm --filter mobile typecheck` 通過。
- [ ] **Step 5:** Commit：`Add the designer page and contact details API`

### Task 3: 服務項目 API

**Files:**
- Modify: `api/openapi.yaml`、`server/internal/domain/designer/model.go`、`store.go`、`server/internal/handler/designer.go`、`designer_test.go`；`make gen` 的產出
- Create: `server/internal/domain/designer/service_items.go`、`service_items_test.go`

**Interfaces:**
- Consumes: Task 1 `ServiceItem`、`normalizeText`；Task 2 `ErrNotDesigner`、`DesignerService` schema
- Produces:
  - `type ServiceItemInput struct { Name string; DurationMinutes *int; Price int; PriceIsStarting bool }`
  - `AddServiceItem(ctx, userID uuid.UUID, in ServiceItemInput) (*ServiceItem, error)`：加在最後（`max(position)+1`）；先鎖使用者（沿用 `store.lockUser`）再數量檢查
  - `UpdateServiceItem(ctx, userID, itemID uuid.UUID, in ServiceItemInput) (*ServiceItem, error)`
  - `DeleteServiceItem(ctx, userID, itemID uuid.UUID) error`
  - `ReorderServiceItems(ctx, userID uuid.UUID, ids []uuid.UUID) ([]ServiceItem, error)`：交易內重寫 position 為 0..n-1
  - API：`POST /v1/me/designer/services`（`createMyDesignerService`，201）、`PUT /v1/me/designer/services/{serviceId}`（`updateMyDesignerService`）、`DELETE /v1/me/designer/services/{serviceId}`（`deleteMyDesignerService`，204）、`PUT /v1/me/designer/services/order`（`reorderMyDesignerServices`，本文 `ServiceOrder { serviceIds }`，回 `DesignerServiceList { services }`）；本文 schema `DesignerServiceInput`

- [ ] **Step 1:** 測試：
  - service：新增三個 → position 0、1、2；名稱 `"​"` → `ErrInvalidServiceName`；名稱 41 字、時間 4、601、價格 -1、1000001 各自的錯誤；時間 nil 合法；第 31 個 → `ErrTooManyServices`；兩個 goroutine 在已有 29 個時同時新增 → 恰好一個成功、另一個 `ErrTooManyServices`。
  - service：修改／刪除別人的服務或不存在 → `ErrServiceNotFound`；非設計師 → `ErrNotDesigner`。
  - service：排序反轉三個 → `Profile` 依新順序；少一個、多一個、重複、含別人的 id → `ErrInvalidServiceOrder` 且順序不變。
  - service：`DeleteUserData` 後服務也被刪除（CASCADE）。
  - handler：四個端點的成功狀態碼與 JSON；422、409、404 各一；沒登入 401。
- [ ] **Step 2:** 確認失敗。
- [ ] **Step 3:** 先改規格、`make gen`，再實作。
- [ ] **Step 4:** `make check-gen && make breaking && cd server && go vet ./... && go test -count=1 ./...`；`pnpm --filter mobile typecheck` 通過。
- [ ] **Step 5:** Commit：`Add the designer services API`

---

## App 部分（server PR 合併後，在 `feat/designer-page-app`）

### Task 4: M3 設計師頁與入口

**Files:**
- Create: `apps/mobile/src/features/designer/format.ts`、`format.test.ts`、`hooks/useDesignerProfile.ts`、`components/DesignerProfile.tsx`、`DesignerProfile.test.tsx`、`components/ContactBar.tsx`、`ContactBar.test.tsx`、`apps/mobile/src/app/designers/[id].tsx`
- Modify: `apps/mobile/src/features/designer/components/DesignerEntry.tsx`、`DesignerEntry.test.tsx`、`apps/mobile/src/app/index.tsx`、`app/_layout.tsx`（保護路由加 `designers/[id]`）、`CLAUDE.md`（M1–M8 → M1–M11）

**Interfaces:**
- Consumes: orval 產生的 `useGetDesigner`、`DesignerProfile`、`DesignerService`
- Produces:
  - `formatPrice(price: number, isStarting: boolean): string` → `formatPrice(3200, true) === 'NT$ 3,200 起'`、`formatPrice(800, false) === 'NT$ 800'`
  - `formatServiceMeta(s: DesignerService): string` → `'約 150 分鐘 · NT$ 3,200 起'`；沒有時間 → `'NT$ 1,500 起'`
  - `lineUrl(id: string): string` → `'@abc1234'` → `'https://line.me/R/ti/p/@abc1234'`；`'amber.mori'` → `'https://line.me/ti/p/~amber.mori'`
  - `DesignerProfile` props：`{ profile: DesignerProfile; isOwner: boolean; onEditContact: () => void; onManageServices: () => void }`
  - `DesignerEntry` 新增 prop `onOpenProfile: () => void`

- [ ] **Step 1:** 測試：`format.test.ts`（上面的例子，含 `formatPrice(1000000, false) === 'NT$ 1,000,000'`）；`ContactBar`：只渲染有填的按鈕、順序 LINE、IG、電話、連結，按下呼叫 `Linking.openURL`（LINE、IG、tel）或 `WebBrowser.openBrowserAsync`（連結）並帶正確網址；全部沒填時顧客不渲染、自己顯示「還沒有聯繫方式」和「編輯」。`DesignerProfile`：名字第一個字的頭像、擅長項目用「 · 」分隔（美髮 · 美甲）、預設作品分頁顯示「還沒有作品」、切到服務價目顯示卡片、沒有服務顯示「還沒有服務項目」、`isOwner` 時有「管理服務項目」和聯繫列的「編輯」，顧客沒有。`DesignerEntry`：設計師顯示「我的設計師頁」按鈕並呼叫 `onOpenProfile`。路由頁 404 顯示「找不到這位設計師」。
- [ ] **Step 2:** 確認失敗。
- [ ] **Step 3:** 實作，照畫布 M3（設計文件「M3 設計師頁」列的差異）。
- [ ] **Step 4:** `pnpm --filter mobile typecheck && pnpm --filter mobile test` 通過。
- [ ] **Step 5:** Commit：`Add the designer page`

### Task 5: M9 編輯聯繫方式

**Files:**
- Create: `apps/mobile/src/features/designer/components/ContactForm.tsx`、`ContactForm.test.tsx`、`hooks/useUpdateContact.ts`、`apps/mobile/src/app/designer/contact.tsx`
- Modify: `apps/mobile/src/features/designer/validation.ts`、`validation.test.ts`、`errors.ts`、`errors.test.ts`、`app/_layout.tsx`

**Interfaces:**
- Consumes: `useUpdateMyDesignerContact`（orval）、Task 4 的 `useDesignerProfile`
- Produces: `ContactForm` props `{ initial: DesignerContact; onSaved: () => void }`

- [ ] **Step 1:** 測試：帶入目前值；App 端檢查（LINE `abc` → 「LINE ID 格式不正確」、電話 `1234567` → 「電話格式不正確」、`http://x.com` → 「請輸入 https:// 開頭的網址」）不送出；後端 422 `INVALID_PHONE` 顯示在電話欄下；成功呼叫 `onSaved` 並讓設計師頁查詢失效；`ServiceUnavailableError` 顯示「連線中斷，請再試一次」。
- [ ] **Step 2:** 確認失敗。
- [ ] **Step 3:** 實作，照畫布 M9，鍵盤用 `ui/useKeyboardAwareScroll`。
- [ ] **Step 4:** `pnpm --filter mobile typecheck && pnpm --filter mobile test` 通過。
- [ ] **Step 5:** Commit：`Add editing designer contact details`

### Task 6: M10 服務項目、M11 編輯服務，整合測試與模擬器

**Files:**
- Create: `apps/mobile/src/features/designer/components/ServiceList.tsx`、`ServiceList.test.tsx`、`ServiceSheet.tsx`、`ServiceSheet.test.tsx`、`hooks/useServiceItems.ts`、`apps/mobile/src/app/designer/services.tsx`、`apps/mobile/src/__tests__/designer-page.test.tsx`
- Modify: `apps/mobile/src/features/designer/errors.ts`、`errors.test.ts`、`app/_layout.tsx`

**Interfaces:**
- Consumes: orval 的 create／update／delete／reorder hooks、Task 4 `formatServiceMeta`
- Produces: `ServiceList` props `{ services: DesignerService[] }`；`ServiceSheet` props `{ service?: DesignerService; onClose: () => void }`

- [ ] **Step 1:** 測試：
  - `ServiceSheet`：新增送出正確本文（時間空白 → 不帶 `durationMinutes`）；編輯帶入值；編輯時有「刪除這個服務」，按下先出現「要刪除這個服務嗎？」確認；新增時沒有刪除；四個錯誤碼的文案。
  - `ServiceList`：卡片顯示 `formatServiceMeta`；30 個時「新增服務」停用並顯示「最多 30 個服務項目」；無障礙動作「下移」送出新順序；排序 API 失敗 → 回到原順序並顯示錯誤。
  - 整合（真的路由）：首頁「我的設計師頁」→ M3 → 「編輯」→ M9 存 LINE → 回 M3 聯繫列出現 LINE；「管理服務項目」→ M10 新增服務 → 回 M3 服務價目出現它。
- [ ] **Step 2:** 確認失敗。
- [ ] **Step 3:** 實作，照畫布 M10、M11；拖曳用 Reanimated + Gesture Handler（需要套件時必須支援 Reanimated 4）；M11 是畫面內從底部滑出的面板。
- [ ] **Step 4:** `pnpm --filter mobile typecheck && pnpm --filter mobile test` 通過。
- [ ] **Step 5:** 模擬器（iPhone 17 Pro；API、Metro 用不衝突的 port，不動 8080、8081）：截圖 M3（自己，有聯繫方式和服務）、服務價目分頁、M9、M10、M11、拖曳排序後、按 LINE 或連結開啟的畫面。結束後停掉自己啟動的程式。
- [ ] **Step 6:** Commit：`Add managing designer services`

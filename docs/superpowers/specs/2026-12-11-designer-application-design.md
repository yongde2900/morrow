# 設計師申請設計

> 日期：2026-12-11
> 狀態：設計中

開發順序 2.1「認證與帳號」的一輪：已登入的使用者在 App 內申請成為設計師，核准後帳號取得設計師身分。之後的設計師頁（2.2）、作品上傳（2.3）、追蹤設計師（2.4）都以這個身分為前提。

## 0. 目標與範圍

**目標**

- 使用者可以在 App 填寫申請（畫布 M5），看到審核狀態；被駁回時看到原因並重新申請。
- 管理後台（2.6）出來之前，由開發者用指令核准或駁回，核准後建立 `designers` 資料，讓後面幾輪可以用真的設計師帳號開發。

**不做**

- 管理員角色、管理員 API、管理後台畫面（2.6）。
- 設計師個人頁、聯繫方式、服務價目的編輯（2.2）。
- 「我的」頁（06）。入口先放在暫時的首頁。
- 審核結果的推播或 email 通知。
- 店家關聯：任職店家只存申請人自己填的文字；`shop`、`shop_membership` 由管理員之後維護。

**不能發生**

- 同一個帳號同時有兩筆審核中的申請，或已核准後還能再申請。
- 申請核准了，卻沒有對應的 `designers` 資料（或反過來）。
- 已審核過的申請被再次審核，改變結果。

## 1. 決策

| 項目 | 決定 |
|---|---|
| 核准方式 | 這輪不做管理員 API。核准、駁回由 `cmd/designer-review` 呼叫 `designer.Service`，以 `make` 指令包裝。2.6 的後台改呼叫同一個 service |
| 狀態 | `pending`（審核中）、`approved`（已核准）、`rejected`（已駁回） |
| 同時申請 | 一個帳號同時最多一筆 `pending`；已是設計師的帳號不能申請 |
| 駁回 | 必須填原因，App 會顯示給申請人 |
| 重新申請 | 被駁回後可以重新申請，不限次數、不設冷卻時間；每次申請都是新的一筆，保留歷史 |
| 審核中修改 | 不能修改或撤回 |
| 核准後 | 建立 `designers` 資料（稱呼、Instagram、擅長項目）。App 只顯示「你已經是設計師」，之後的功能留到後續幾輪 |
| 回覆時間文案 | 「我們會在 3 個工作天內回覆」 |

### 做法比較

| 做法 | 取捨 | 結果 |
|---|---|---|
| 指令呼叫 `designer.Service` | 規則只在 service 一處；後台出來時直接重用 | 採用 |
| Makefile 直接寫 SQL 改狀態 | 最快，但繞過 service 的規則（重複核准、核准卻沒建 `designers`） | 不採用 |
| 現在就做管理員角色和核准 API | 完整，但等於提前做 2.6 的一部分 | 不採用（使用者決定） |
| 只做申請，不做核准，`designers` 等 2.6 | 範圍最小，但 2.6 之前沒有真的設計師帳號可以開發 | 不採用 |

### 拆分

依 `CLAUDE.md`「一個 PR 只改一端」，這一輪拆成兩個 PR：

- **server PR（`feat/designer-application`）**：本文件、計畫，§2 API、§3 後端、§5.1 後端測試、§6 文件更新，以及兩邊由 `make gen` 產生的程式碼。
- **App PR（`feat/designer-application-app`）**：server PR 合併後開始。§4 App、§5.2 App 測試。

## 2. API

先改 `api/openapi.yaml`，再 `make gen`。所有變更都是新增，沒有破壞性變更。

### 2.1 Endpoint

| Endpoint | 需要登入 | 成功 | 錯誤 `code` |
|---|---|---|---|
| `POST /v1/designer-applications`，body `DesignerApplicationInput` | 是 | 201 `DesignerApplication` | `BAD_REQUEST`（400，不符合規格，見 §2.4）、`UNAUTHENTICATED`（401）、`INVALID_DISPLAY_NAME`、`INVALID_SHOP_NAME`、`INVALID_INSTAGRAM`、`INVALID_SKILLS`（皆 422）、`APPLICATION_PENDING`（409）、`ALREADY_DESIGNER`（409） |
| `GET /v1/me/designer-application` | 是 | 200 `MyDesignerApplication` | `UNAUTHENTICATED`（401） |
| `GET /v1/me`（既有） | 是 | 200 `User`，新增 `isDesigner` | 不變 |
| `POST /v1/auth/register`、`POST /v1/auth/login`（既有） | 否 | `AuthResult.user` 是 `User`，一樣帶 `isDesigner` | 不變 |

### 2.2 Schema

- `DesignerSkill`：enum `hair`（美髮）、`nail`（美甲）、`lash`（美睫）、`brow`（霧眉）、`makeup`（彩妝）。中文標籤由 App 對應，API 只傳代碼。畫布 M5 把剪髮、染髮、燙髮分成三個標籤，這裡合併成「美髮」（使用者決定，2026-12-11）。
- `DesignerApplicationInput`：`{ displayName: string, shopName: string, instagram: string, skills: DesignerSkill[] }`，四個都必填。
- `DesignerApplication`：`{ id: string, status: "pending" | "approved" | "rejected", displayName, shopName, instagram, skills, rejectionReason?: string, createdAt: date-time, reviewedAt?: date-time }`。`rejectionReason` 只在 `rejected` 時有值；`reviewedAt` 在 `approved`、`rejected` 時有值。`instagram` 是正規化後的帳號（不含 `@`）。
- `MyDesignerApplication`：`{ application: DesignerApplication | null }`，`application` 必填、可為 `null`（從沒申請過）。這是我的決定：用 200 + `null` 而不是 404，App 的查詢不必把「沒申請過」當錯誤處理。
- `User`：新增必填欄位 `isDesigner: boolean`。`User` 也是 `AuthResult.user`，所以註冊、登入的回應也要填：註冊一律 `false`（新帳號不可能是設計師），登入呼叫 `designer.Service.IsDesigner`。這是我的決定，讓 App 拿到的 `User` 不論來源都可信。

### 2.3 欄位規則

每個欄位先去掉前後空白，長度以 rune 計。

| 欄位 | 規則 | 不符合時 |
|---|---|---|
| `displayName` | 1–30 字 | `INVALID_DISPLAY_NAME` |
| `shopName` | 1–50 字 | `INVALID_SHOP_NAME` |
| `instagram` | 去掉開頭一個 `@`、轉小寫後，符合 `^[a-z0-9._]{1,30}$` | `INVALID_INSTAGRAM` |
| `skills` | 1–5 個，都是 `DesignerSkill`，不能重複 | `INVALID_SKILLS` |

不在 enum 內的 skill 由請求驗證 middleware 擋下，回 400 `BAD_REQUEST`（§2.4），不會進到 service；service 仍保留 enum 檢查，因為審核指令和之後的呼叫端不經過 middleware。存入時 `skills` 依 enum 的順序排序。

多個欄位都錯時，依上表順序回傳第一個錯誤。App 在送出前也做相同的檢查，所以這種情況只在 App 舊版本或直接呼叫 API 時出現。

### 2.4 請求驗證 middleware

`docs/tech-stack.md` 第 5 節的 kin-openapi 驗證 middleware 在這輪加入（使用者決定，2026-12-11），套用在所有 endpoint。

- **只負責規格上的基本檢查**：必填欄位、型別、enum、Content-Type、JSON 格式。長度、格式、數量、不重複等規則不寫進規格，只在 domain 檢查，回 422 和各自的 `code`（使用者決定：額外的邏輯在 domain 處理）。
- **失敗時**：400 `BAD_REQUEST`、title「請求格式不正確」，和目前 JSON 解碼失敗的回應相同；哪個欄位錯只寫進 log。
- **位置**：chi 層的 middleware，在產生的 strict handler 之前，用 `openapi3filter.ValidateRequest`。
- **認證**：middleware 不檢查 security（`openapi3filter.NoopAuthenticationFunc`），401 仍由既有的 auth middleware 回。所以沒帶 token 又送錯 body 時先回 400。這是我的決定：規格是公開的，先回 400 不洩漏資訊。
- **規格上沒有的路徑或方法**：middleware 放行，維持 chi 原本的 404／405。
- 載入規格時清掉 `servers`，路由比對不受 host 影響。回應不驗證。

## 3. 後端

### 3.1 `designer` 領域（`server/internal/designer/`）

依 `CLAUDE.md` 的分層：`service.go`、`store.go`、`model.go`。依賴方向 `auth ← designer`：`designer` 可以使用 `auth`，這一輪不需要。

**資料表**（同一個 migration：`<時間戳>_create_designers.tx.up.sql` / `.tx.down.sql`）

`designer_applications`

| 欄位 | 型別 | 說明 |
|---|---|---|
| `id` | `uuid` primary key | UUIDv7 |
| `user_id` | `uuid not null references users(id) on delete cascade` | |
| `status` | `text not null`，`check (status in ('pending','approved','rejected'))` | |
| `display_name` | `text not null` | |
| `shop_name` | `text not null` | |
| `instagram` | `text not null` | 正規化後 |
| `skills` | `text[] not null` | |
| `rejection_reason` | `text null` | |
| `created_at` | `timestamptz not null default now()` | |
| `reviewed_at` | `timestamptz null` | |
| `updated_at` | `timestamptz not null default now()` | |

- `check`：`status = 'rejected'` 時 `rejection_reason` 不為 null；`status = 'pending'` 時 `reviewed_at` 為 null，否則不為 null。
- 部分唯一索引 `designer_applications_one_pending` on `(user_id) where status = 'pending'`：資料庫層保證同一帳號最多一筆審核中。
- 索引 `(user_id, created_at desc)`：取最近一次申請。

`designers`

| 欄位 | 型別 | 說明 |
|---|---|---|
| `user_id` | `uuid` primary key `references users(id) on delete cascade` | 一個帳號最多一個設計師身分 |
| `application_id` | `uuid not null references designer_applications(id)` | 核准的那筆申請 |
| `display_name` | `text not null` | 從申請複製 |
| `instagram` | `text null` | 從申請複製（正規化後）。可為 null：`docs/tech-stack.md` 的聯繫方式皆為選填，2.2 讓設計師自己修改或清除 |
| `skills` | `text[] not null` | 從申請複製 |
| `created_at` | `timestamptz not null default now()` | |
| `updated_at` | `timestamptz not null default now()` | |

任職店家不複製到 `designers`：店家關係由管理員維護（`shop_membership`）。Instagram 複製過去，作為設計師聯繫方式的初始值（使用者決定，2026-12-11）。

**`Service` 公開方法**

| 方法 | 行為 |
|---|---|
| `Apply(ctx, userID, input) (*Application, error)` | 驗證欄位（§2.3）→ 在一個交易裡：取得這個 user 的鎖（見下方「並行」）→ 已是設計師回 `ALREADY_DESIGNER` → 新增 `pending`。撞到部分唯一索引時回 `APPLICATION_PENDING` |
| `LatestApplication(ctx, userID) (*Application, error)` | 最近一筆，沒有時回 `nil, nil` |
| `IsDesigner(ctx, userID) (bool, error)` | `designers` 有沒有這個 user |
| `ListPending(ctx) ([]Application, error)` | 所有 `pending`，依 `created_at` 由舊到新；給指令用 |
| `Approve(ctx, applicationID) (*Application, error)` | 在一個交易裡：取得申請人的鎖 → `UPDATE ... SET status='approved', reviewed_at=now() WHERE id=? AND status='pending' RETURNING *`，沒有更新到就回 `APPLICATION_NOT_PENDING`（或不存在時 `APPLICATION_NOT_FOUND`）；再新增 `designers` |
| `Reject(ctx, applicationID, reason) (*Application, error)` | 原因去掉前後空白後 1–200 字，否則 `INVALID_REJECTION_REASON`；同樣用 `WHERE status='pending'` 更新 |

`APPLICATION_NOT_FOUND`、`APPLICATION_NOT_PENDING`、`INVALID_REJECTION_REASON` 只會出現在指令，不在 OpenAPI 上。

**並行**

部分唯一索引只能擋「同時兩筆 pending」，擋不住這個情況：使用者再次申請的同時，管理員核准了上一筆。舊的那筆一離開 `pending`，新的就能寫入，結果變成「已是設計師卻還有一筆審核中」，之後核准它還會撞上 `designers` 的主鍵。

做法（我的決定）：`Apply` 和 `Approve` 在交易開頭都取得以申請人 user id 為 key 的交易層級 advisory lock（`pg_advisory_xact_lock`，key 由 user id 算出），讓同一個人的申請和核准依序執行。不用 `SELECT … FOR UPDATE` 鎖 `users`，因為那等於 `designer` 直接操作 `auth` 的資料表，違反跨領域規則。`Reject` 不會產生這個問題，不需要鎖。

### 3.2 handler

- `server/internal/handler/designer.go` 實作兩個新 operation，把 `designer` 的型別轉成 API 型別。
- `GetMe` 另外呼叫 `designer.Service.IsDesigner` 填入 `isDesigner`。`handler` 同時使用 `auth` 和 `designer` 符合分層（handler 在所有領域之上）。
- `handler.NewRouter` 多接收 `*designer.Service`；`cmd/apisrv` 組裝。
- `NewRouter` 掛上 §2.4 的請求驗證 middleware。

### 3.3 審核指令（`server/cmd/designer-review/`）

- 讀 `DATABASE_URL`，建立 `designer.Service` 後執行子指令：
  - `list`：列出審核中的申請（id、建立時間、稱呼、店家、IG、擅長項目），一筆一行。
  - `approve <application-id>`
  - `reject <application-id> <reason>`
- 錯誤時印出 `code` 和說明，結束碼非 0。
- Makefile：
  - `make designer-applications` → `list`
  - `make designer-approve id=<id>`
  - `make designer-reject id=<id> reason="<原因>"`

## 4. App（`apps/mobile/src/`）

> 在 App PR（`feat/designer-application-app`）實作。

依 `CLAUDE.md` 的 App 分層，新增 `features/designer/`（只有 `features/` 使用 `api/gen/`）。

### 4.1 入口

暫時的首頁（`app/index.tsx`）在使用者 email 和登出按鈕之間加一個項目，依 `GET /v1/me/designer-application` 和 `isDesigner` 顯示：

| 狀態 | 文字 | 點擊 |
|---|---|---|
| 沒有申請 | 申請成為設計師 | 申請表 |
| `pending` | 設計師申請審核中 | 申請狀態頁 |
| `rejected` | 申請未通過，查看原因 | 申請狀態頁 |
| `isDesigner` | 你已經是設計師 | 不可點 |

做「我的」頁（06）時把這個項目搬過去。

### 4.2 畫面

- **申請表**（`app/designer/apply.tsx`，依畫布 M5）：
  - 標題「申請成為設計師」，說明「審核通過後就能上傳作品。我們會在 3 個工作天內回覆。」
  - 欄位：姓名或稱呼、任職店家（placeholder「店名與分店」）、Instagram 帳號（placeholder「@」）、擅長項目（5 個可複選的標籤：美髮、美甲、美睫、霧眉、彩妝）。
  - 底部說明「送出後，我們會透過你填的 Instagram 或店家確認身分。聯繫方式可以在審核通過後於個人頁設定。」和「送出申請」按鈕。
  - 送出前依 §2.3 檢查，欄位下方顯示錯誤；後端錯誤依 `code` 對應中文訊息。
  - 從駁回狀態進來時，帶入上一次申請的內容。
  - 送出成功後換成申請狀態頁（不能返回申請表）。
  - 鍵盤行為比照登入頁：點空白處收起、鍵盤不蓋住送出按鈕、Enter 跳到下一個欄位。
- **申請狀態頁**（`app/designer/application.tsx`）：
  - `pending`：「審核中」、送出時間、這次填的內容。
  - `rejected`：「申請未通過」、駁回原因、「重新申請」按鈕（到申請表並帶入內容）。
  - `approved`：「你已經是設計師」。
- 送出申請、或狀態頁開啟時，重新取得申請和 `/v1/me`，讓首頁的項目同步。

畫布沒有申請狀態頁，版面沿用 M5 的標題、說明文字、卡片樣式（`surface` 底、`divider` 外框）。

## 5. 測試

### 5.1 後端

- `designer` service / store（`dbtest`）：
  - 申請成功；欄位規則的每個邊界（空白、剛好上限、超過上限、`@` 開頭、大寫 IG、非法字元、0 個和重複的 skill）。
  - 已有 `pending` 再申請 → `APPLICATION_PENDING`；兩個並行申請只有一個成功。
  - 有一筆 `pending` 時，同時「再申請」和「核准那一筆」：核准一定成功，再申請一定失敗（核准先執行 → `ALREADY_DESIGNER`；申請先執行 → `APPLICATION_PENDING`），最後是設計師、沒有 `pending` 申請。
  - 已是設計師 → `ALREADY_DESIGNER`。
  - 駁回後可以再申請，舊的一筆保留；`LatestApplication` 回新的那筆。
  - 核准會建立 `designers`（稱呼、Instagram、擅長項目和申請一致）、`IsDesigner` 變 true；核准或駁回非 `pending` 的申請 → `APPLICATION_NOT_PENDING`；不存在 → `APPLICATION_NOT_FOUND`；駁回原因空白或超過 200 字 → `INVALID_REJECTION_REASON`。
  - 核准時建立 `designers` 失敗會讓整個交易回滾，申請仍是 `pending`。
- handler（httptest）：
  - 未登入 → 401。
  - 申請 → `GET /v1/me/designer-application` 回 `pending`；沒申請過回 `{application: null}`。
  - 核准（直接呼叫 service）後 `/v1/me` 和登入回應的 `isDesigner` 為 true；註冊回應為 false。
  - 錯誤回應是 `application/problem+json`，`code` 正確。
  - 請求驗證（§2.4）：不在 enum 的 skill、缺必填欄位、型別錯誤 → 400 `BAD_REQUEST`；domain 的規則（空字串、0 個 skill）仍回 422；沒帶 token 但 body 正確 → 401；規格上沒有的路徑 → 404；既有的 register、login 也套用。
- 審核指令：`approve`、`reject` 的參數解析和錯誤結束碼。

### 5.2 App

> 在 App PR 實作。

- 申請表：欄位檢查和錯誤訊息、skill 標籤切換、駁回後帶入上次內容、送出成功後換到狀態頁。
- 狀態頁：三種狀態的顯示；「重新申請」導到申請表。
- 首頁入口：四種狀態的文字。
- 錯誤 `code` 對應的中文訊息。
- 模擬器手動驗證一次：申請 → 首頁顯示審核中 → `make designer-reject` → 看到原因 → 重新申請 → `make designer-approve` → 首頁顯示「你已經是設計師」。

## 6. 文件更新

> 在 server PR 完成。

- `CLAUDE.md`：在常用指令附近補上 `make designer-applications`、`make designer-approve`、`make designer-reject`，註明是管理後台出來之前的暫時做法。

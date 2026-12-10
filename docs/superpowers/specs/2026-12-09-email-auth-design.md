# Email 帳號登入設計

> 日期：2026-12-09
> 狀態：server 部分已實作（2026-12-10）；App 部分移到後續 PR（2026-12-11 修訂，見下方「拆分」）
> 修訂：登入計數改為先計數再比對（原子 IncrWithTTL）；受保護 operation 由內嵌規格判斷；secure-store 失敗不得卡住狀態；任何登出都清除查詢快取。細節見 plan 的修訂註記。

開發順序 2.1「認證與帳號」的第一輪：使用者帳號、email + 密碼的註冊／登入／登出、Redis session、API 認證 middleware，以及 App 的登入畫面。

## 0. 決策

| 項目 | 決定 |
|---|---|
| 登入方式 | 這一輪用 **email + 密碼**。手機 OTP 不做；Apple、LINE 之後再加。這取代 `docs/tech-stack.md` 第 4 節原本「Apple、LINE、手機 OTP」的第一步 |
| 註冊 | 獨立的註冊 API，成功後直接登入 |
| email 驗證、忘記密碼 | 不做。兩者都需要寄信，留到接寄信服務（Resend 或 SES）那一輪 |
| session | 不透明 token，存在 Redis，30 天沒使用就失效，每次使用重新計算 |
| 範圍 | 後端 + App 登入畫面。依「一個 PR 只改一端」拆成兩個 PR：server PR（`feat/email-auth`，PR #3）和 App PR（`feat/email-auth-app`） |

### 拆分（2026-12-11 修訂）

依 `CLAUDE.md`「一個 PR 只改一端」，這一輪拆成兩個 PR：

- **server PR（`feat/email-auth`）**：§1 API、§2 後端、§4.1 後端測試，§5 文件更新，以及兩邊由 `make gen` 產生的程式碼。
- **App PR（`feat/email-auth-app`）**：§3 App、§4.2 App 測試。server PR 合併後，從 main 開分支，帶入 `git diff main feat/email-auth-app-wip` 中 server 端以外的變更（包括 `apps/mobile/`（`src/api/gen/` 除外），以及 `Makefile`、`.github/workflows/ci.yml` 的 `pnpm --filter mobile test --ci`、`pnpm-workspace.yaml` 的 `@parcel/watcher: false`、`pnpm-lock.yaml`、`docs/tech-stack.md` 的色票表和 `ui/theme.ts` 註記。`feat/email-auth-app-wip` 只在本機，App PR 完成前不能刪除），並修正 server PR 審查時發現的 App 問題：
  - 登入、註冊畫面依畫布 M1、M2 重做；註冊後先進首頁，畫布上「註冊後接 00 歡迎與風格偏好」留到 2.2 風格偏好那一輪
  - 點空白處收起鍵盤；鍵盤彈出時不能蓋住按鈕（`KeyboardAvoidingView`）
  - Email 欄按「下一個」跳到密碼欄
  - `(auth)/_layout.tsx` 的 `unstable_settings.initialRouteName` 改成 `anchor`
  - `app.json` 補上 `ios.bundleIdentifier`
  - 字型（Noto Sans TC 打包約 21 MB，或內文用系統字型只打包 DM Serif Display）在 App PR 開始前決定

---

## 1. API

先改 `api/openapi.yaml`，再 `make gen`。

### 1.1 Endpoint

| Endpoint | 需要登入 | 成功 | 錯誤 `code` |
|---|---|---|---|
| `POST /v1/auth/register`，body `{email, password}` | 否 | 201 `AuthResult` | `INVALID_EMAIL`（422）、`WEAK_PASSWORD`（422）、`EMAIL_TAKEN`（409） |
| `POST /v1/auth/login`，body `{email, password}` | 否 | 200 `AuthResult` | `INVALID_CREDENTIALS`（401）、`TOO_MANY_ATTEMPTS`（429） |
| `POST /v1/auth/logout` | 是 | 204 | `UNAUTHENTICATED`（401） |
| `GET /v1/me` | 是 | 200 `User` | `UNAUTHENTICATED`（401） |

### 1.2 Schema

- `User`：`{ id: string, email: string, createdAt: string(date-time) }`，三個都必填。
- `AuthResult`：`{ token: string, user: User }`，兩個都必填。
- 錯誤一律是既有的 `Problem`（`application/problem+json`）。

### 1.3 認證

- 規格加上 `components.securitySchemes.bearerAuth`（`type: http`、`scheme: bearer`）。
- `logout` 和 `me` 標示 `security: [{bearerAuth: []}]`；`register`、`login`、`/v1/app/config` 不標示。

### 1.4 錯誤訊息原則

- 登入失敗時，不分 email 不存在或密碼錯誤，一律回 `INVALID_CREDENTIALS`。
- 註冊時 email 已被使用回 `EMAIL_TAKEN`（為了使用體驗而接受這個資訊揭露）。

---

## 2. 後端

### 2.1 `auth` 領域（`server/internal/auth/`）

依 `CLAUDE.md` 的分層：`service.go`、`store.go`、`model.go`，視需要拆出 `service_session.go` 等。

**資料表 `users`**（migration：`<時間戳>_create_users.tx.up.sql` / `.tx.down.sql`）

| 欄位 | 型別 | 說明 |
|---|---|---|
| `id` | `uuid` primary key | 應用程式產生 UUIDv7 |
| `email` | `text not null` | 存入前去掉前後空白、轉小寫；`unique` |
| `password_hash` | `text not null` | argon2id 的 PHC 字串 |
| `email_verified_at` | `timestamptz null` | 這輪不使用 |
| `created_at` | `timestamptz not null default now()` | |
| `updated_at` | `timestamptz not null default now()` | |

**規則**

- email：去掉前後空白、轉小寫後，需要符合 `net/mail.ParseAddress` 且只包含位址本身（不含顯示名稱）；長度最多 254。否則 `INVALID_EMAIL`。
- 密碼：長度 8–128 個字元（以 rune 計）。否則 `WEAK_PASSWORD`。
- 雜湊：argon2id，參數 `time=1`、`memory=64 MiB`、`threads=4`、`keyLen=32`、`saltLen=16`，以 PHC 格式儲存（`$argon2id$v=19$m=65536,t=1,p=4$<salt>$<hash>`），比對時用常數時間比較。
- 註冊遇到唯一索引衝突回 `EMAIL_TAKEN`（不要先查再寫，避免競態）。
- 登入找不到 email 時，仍然對一個固定的假雜湊做一次比對，讓回應時間和密碼錯誤時相近。

**防暴力破解**

- Redis key `login_fail:<email>`。每次登入嘗試都**先計數再比對**：用 `IncrWithTTL`（同一個 MULTI 裡 `INCR` + `EXPIRE NX`，15 分鐘視窗從第一次嘗試開始）。
- 計數超過 5 → 直接回 `TOO_MANY_ATTEMPTS`，不比對密碼。先計數才能擋住並行請求；不要改回「先檢查、失敗才加 1」。
- 登入成功時刪除這個 key。

### 2.2 Session

- token：32 bytes `crypto/rand`，base64url（無 padding）編碼。
- Redis key：`session:<token 的 SHA-256 十六進位>`，value 是 user id，TTL 30 天。Redis 只存雜湊，不存 token 本身。
- 驗證：`GETEX` 取值並把 TTL 重設為 30 天；key 不存在 → 未登入。
- 登出：刪除這個 key。

### 2.3 認證 middleware

- 位置：`server/internal/handler/`（只有 handler 認得 `api/gen`）。
- 只處理規格上有 `bearerAuth` 的 operation（啟動時從內嵌的 OpenAPI 規格（`gen.GetSpec()`）找出標示 `bearerAuth` 的 operation；oapi-codegen v2.9 預設不在 context 放 security scopes）。
- 取出 `Authorization: Bearer <token>`，交給 `auth.Service` 驗證；成功就把 user id 放進 context，失敗回 401 `UNAUTHENTICATED`。
- handler 從 context 取 user id 的方式由 `auth` 提供（例如 `auth.UserIDFrom(ctx)`），middleware 用 `auth.WithSession(ctx, userID, token)` 放入（登出需要 token）。

### 2.4 錯誤（`server/internal/apperr/`）

- `apperr.Error{Code, Status, Title}` 與建構函式 `apperr.New(code, status, title)`。
- handler 把 `apperr.Error` 轉成 `Problem`；其他錯誤回 500、`code` 為 `INTERNAL`，完整錯誤只寫進 log。
- 請求 body 無法解析（JSON 格式錯誤）時回 400、`code` 為 `BAD_REQUEST`。

### 2.5 Redis 基礎建設

- `compose.yaml` 新增 `redis` 服務（Redis 官方映像檔，固定版本），port `${MORROW_REDIS_PORT:-6379}:6379`，healthcheck 用 `redis-cli ping`。`make db-up` 一併啟動並等待 `redis`。
- `REDIS_URL`（預設 `redis://localhost:6379/0`），測試用 `TEST_REDIS_URL`，Makefile 和 `.env.example` 比照 `DATABASE_URL` 的做法。
- `platform/redis`：
  - `Open(ctx, url string) (*Client, error)`：建立 go-redis 連線，回傳前 ping 一次。正式環境的 key 前綴是空字串。
  - `Client` 包裝 go-redis，只公開這輪需要的操作（`Set`、`GetEx`、`Del`、`Incr`、`Expire`、`TTL`），每個操作都自動在 key 前面加上前綴；`Close()` 關閉連線。之後需要新操作時再加。
- `platform/redis/redistest`：`New(t) *redis.Client`，回傳一個前綴為 `test:<隨機字串>:` 的 `Client`，測試結束時用 `SCAN` 找出這個前綴的所有 key 並刪除；連不上時 `t.Fatal` 提示 `make db-up`。
- `auth` 直接使用 `*redis.Client`（`platform/redis` 的型別），不需要另外定義介面。

### 2.6 apisrv

- 啟動時讀 `DATABASE_URL`、`REDIS_URL`，連不上就結束並印出錯誤。
- 組裝：`platform/db` → `auth.Service` → handler（含 middleware）。

---

## 3. App（`apps/mobile/src/`）

> 在 App PR（`feat/email-auth-app`）實作，見上方「拆分」。

依 `CLAUDE.md` 的 App 分層。

- `features/auth/`：
  - `components/`：註冊表單、登入表單（email、密碼、送出、錯誤訊息）。
  - `hooks/`：包裝 orval 產生的 register / login / logout / me hooks。
  - `store.ts`：Zustand，保存目前的 token 與登入狀態，並負責與 secure-store 同步。
  - 錯誤訊息依 `code` 對應中文，不顯示後端的 `title`。
- token 存在 `expo-secure-store`（`tech-stack.md`：不要存 AsyncStorage 或 MMKV）。
- `api/fetcher.ts` 自動帶 `Authorization: Bearer <token>`；收到 401 時清除 token，回到登入頁。
- 路由：
  - 未登入只能進 `app/(auth)/login`、`app/(auth)/register`。
  - 登入後進首頁，首頁暫時顯示「已登入：<email>」和登出按鈕。
  - 用 Expo Router 的保護路由機制切換。
- App 啟動時從 secure-store 讀 token；有 token 就呼叫 `/v1/me` 確認仍有效。

---

## 4. 測試

### 4.1 後端

- `auth` 的 service / store：真的 Postgres（`dbtest`）和 Redis（`redistest`）。
  - 註冊成功；email 正規化（大小寫、空白）；重複 email → `EMAIL_TAKEN`；格式錯誤 email → `INVALID_EMAIL`；過短／過長密碼 → `WEAK_PASSWORD`。
  - 登入成功；密碼錯 → `INVALID_CREDENTIALS`；email 不存在 → `INVALID_CREDENTIALS`；失敗 5 次後即使密碼正確也 → `TOO_MANY_ATTEMPTS`；成功登入會清除失敗計數。
  - session：驗證會延長 TTL；登出後 token 失效；不存在的 token 驗證失敗；Redis 中存的是雜湊而不是 token。
  - 密碼雜湊：同一密碼兩次雜湊結果不同；錯誤密碼比對失敗。
- handler（httptest + 真的 Postgres / Redis）：
  - 完整流程：註冊 → `/v1/me` → 登出 → `/v1/me` 回 401。
  - 登入 → `/v1/me`；沒帶 token、格式錯誤的 header、無效 token → 401 `UNAUTHENTICATED`。
  - 錯誤回應是 `application/problem+json`，`code` 正確。
  - `/v1/app/config` 不需要 token。

### 4.2 App

> 在 App PR（`feat/email-auth-app`）實作，見上方「拆分」。

- 建立 Jest（`jest-expo`）+ React Native Testing Library，`make test` 一併執行。
- 測試：token 存取（secure-store 以 mock 取代）、fetcher 會帶 `Authorization`、收到 401 會清除 token、錯誤 `code` 對應的中文訊息。
- 畫面流程在模擬器上手動驗證一次：註冊 → 首頁 → 登出 → 登入 → 重開 App 仍是登入狀態。

---

## 5. 文件更新

> 在 server PR（`feat/email-auth`，PR #3）完成。

- `docs/tech-stack.md` 第 4 節：登入方式改為「email + 密碼（MVP 第一步），之後加 Apple、LINE」，並說明手機 OTP 目前不做。
- `CLAUDE.md`：資料庫一節補上 Redis（`make db-up` 同時啟動 Redis、`REDIS_URL` / `TEST_REDIS_URL`、測試用 `redistest.New(t)`）。

## 6. 範圍外

- email 驗證、忘記密碼、修改密碼
- 手機 OTP、Sign in with Apple、LINE Login
- 顧客／設計師身分、設計師申請
- 刪除帳號
- 「登出所有裝置」
- 上線前必須補上（目前只在本機使用）：register / login 的流量限制（register 回 `EMAIL_TAKEN` 等於可以查詢 email 是否存在）、request body 大小上限、`http.Server` 的逾時與 graceful shutdown、argon2 的同時執行數上限（每次 64 MiB）。

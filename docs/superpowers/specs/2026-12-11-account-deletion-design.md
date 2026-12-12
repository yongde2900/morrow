# 刪除帳號設計

> 日期：2026-12-11
> 狀態：server 部分已實作（2026-12-12）；App 部分在後續 PR（`feat/account-deletion-app`）

開發順序 2.1「認證與帳號」的一輪：使用者在 App 內申請刪除自己的帳號，帳號保留 14 天，期間重新登入可以取消，期滿後由背景工作永久刪除所有資料。兩個平台的上架規定都要求 App 內能刪除帳號（`docs/tech-stack.md` 第 9 節）。

## 0. 目標與範圍

**目標**

- 使用者在 App 輸入密碼確認後申請刪除帳號（畫布 M6），所有裝置立刻登出。
- 帳號保留 14 天。這段期間登入時先看到「帳號刪除中」（畫布 M7），可以選擇取消刪除並登入，或維持刪除。
- 14 天到期後，背景工作依各領域的刪除方法永久刪除這個帳號的所有資料；之後同一個 email 可以重新註冊。
- 定下外鍵 `ON DELETE` 的使用規則（§3.1），之後每張表都照這條規則。

**不做**

- Google Play 要求的網頁版刪除方式：等有網頁（`apps/web`）時再做，上架準備（3）前要完成。
- 刪除前匯出資料。
- 寄信通知（還沒有寄信服務）。
- 「我的」頁和設定頁：入口先放在暫時的首頁（使用者決定，2026-12-11）。
- 對其他使用者隱藏刪除中帳號的內容：做法定在 §3.6，但目前沒有任何畫面會顯示別人的資料，所以這輪不建隱藏欄位。

**不能發生**

- 申請刪除之後，這個帳號在任何裝置上還有可用的 session（例外：§3.3 接受的並行情況）。
- 已取消刪除的帳號被背景工作刪掉。
- 刪到一半：有些領域的資料刪了，帳號卻還在（或反過來）。
- 還沒到期的帳號被刪除。

## 1. 決策

| 項目 | 決定 |
|---|---|
| 刪除方式 | 先標記為刪除中，保留 14 天後永久刪除（使用者決定，2026-12-11；原本提的是 30 天，改為 14 天） |
| 確認 | 申請時再輸入一次密碼 |
| 保留期間登入 | 密碼正確時先回「帳號刪除中」、刪除日期和一次性的取消憑證，App 顯示 M7；選「取消刪除並登入」才用憑證換到 session（使用者決定） |
| 保留期間註冊 | 同一個 email 不能註冊，帳號還在 |
| 外鍵 `ON DELETE` | 只在同一個領域內用 `CASCADE`；跨領域不寫（預設擋下刪除），由 `account` 依序呼叫各領域刪除（使用者決定，§3.1） |
| 讓所有 session 失效 | 每個使用者的 session 存在同一個 Redis Hash，token 帶 user id；申請刪除時刪掉整個 Hash（使用者決定，§3.3） |
| 到期刪除 | 導入 River，每天跑一次排程工作（使用者決定，§3.5） |
| 入口 | 暫時的首頁，登出按鈕旁邊（使用者決定） |
| M6 的資料清單 | 列出平台留存的所有資料，包含之後才有的作品集、留言、按讚等（使用者決定）。清單是固定文案，不依功能是否上線增減 |

### 做法比較

**資料怎麼處理**

| 做法 | 取捨 | 結果 |
|---|---|---|
| 保留 14 天後刪除 | 誤刪可以救回；要多做排程刪除、取消刪除 | 採用 |
| 立刻永久刪除 | 最單純；誤刪救不回來 | 不採用 |

**外鍵規則**

| 做法 | 取捨 | 結果 |
|---|---|---|
| 同領域才 `CASCADE`，跨領域擋下，`account` 依序刪 | 每個領域能一起清掉資料庫以外的東西（影片、Redis）；漏了哪個領域會被外鍵擋下；每個領域要寫刪除方法 | 採用 |
| 指向 `users` 的外鍵一律 `CASCADE` | 最省事；資料庫以外的東西漏了不會有錯誤；資料多時一次刪很多表 | 不採用 |
| 個別判斷 | 規則模糊，每次加表都要重新討論 | 不採用 |

**讓所有 session 失效**

| 做法 | 取捨 | 結果 |
|---|---|---|
| 每個使用者一個 Hash，field 是 session，token 帶 user id | session 只存在使用者的 Hash 裡，不會有「session 在、清單不在」；每個 field 自己過期，撤銷全部只要一個 `DEL`；需要 Redis 8.0 以上，token 格式改變，現有 token 失效 | 採用（使用者提出） |
| 每個 session 一個 key，另存每個使用者的 session set | token 格式不變；set 和 session 的期限對不上（session 每次使用都延長），寫入可能只成功一半，要額外保證兩者一致 | 不採用 |
| 每次驗證 token 都查 Postgres | Redis 不用改；每個請求多一次查詢，session 沒被刪只是被擋 | 不採用 |

**到期刪除**

| 做法 | 取捨 | 結果 |
|---|---|---|
| River 每天的排程工作 | tech-stack 已選定，2.3 一定會用到；這輪變大 | 採用 |
| 先做成指令，之後搬到 River | 這輪較小；到 2.3 要搬一次，上線前要記得設定外部排程 | 不採用 |

### 拆分

依 `CLAUDE.md`「一個 PR 只改一端」，這一輪拆成兩個 PR：

- **server PR（`feat/account-deletion`）**：本文件、計畫，§2 API、§3 後端、§5.1 後端測試、§6 文件更新，以及兩邊由 `make gen` 產生的程式碼。
- **App PR（`feat/account-deletion-app`）**：server PR 合併後開始。§4 App、§5.2 App 測試。

## 2. API

先改 `api/openapi.yaml`，再 `make gen`。所有變更都是新增，沒有破壞性變更。

### 2.1 Endpoint

| Endpoint | 需要登入 | 成功 | 錯誤 `code` |
|---|---|---|---|
| `POST /v1/me/deletion`，body `DeletionRequest` | 是 | 200 `AccountDeletion` | `BAD_REQUEST`（400）、`UNAUTHENTICATED`（401）、`INVALID_PASSWORD`（422）、`TOO_MANY_ATTEMPTS`（429） |
| `POST /v1/auth/deletion/cancel`，body `DeletionCancel` | 否 | 200 `AuthResult`（和登入成功相同，含 token） | `BAD_REQUEST`（400）、`INVALID_CANCEL_TOKEN`（401） |
| `POST /v1/auth/login`（既有） | 否 | 不變 | 新增 `ACCOUNT_PENDING_DELETION`（403） |

- **申請刪除**：成功後這個帳號的所有 session（包含發出請求的這一個）都已失效，App 自己清掉 token。
- **密碼錯誤用 422 `INVALID_PASSWORD`，不用 401**：session 是有效的，錯的是使用者輸入的密碼；401 留給「沒有登入或 session 失效」（`UNAUTHENTICATED`，App 的 fetcher 收到它會登出）（我的決定）。
- **取消刪除**：用登入 403 附上的取消憑證（§3.3「取消憑證」），清掉刪除標記並建立 session，回應和登入成功一樣。憑證有效但帳號已經不是刪除中（例如另一台裝置先取消了），一樣建立 session（我的決定）。憑證不存在、過期、已用過，或帳號已被永久刪除，回 401 `INVALID_CANCEL_TOKEN`；App 這時還沒有 session，401 不會觸發登出，只回到登入頁請使用者重新登入（使用者決定：用取消憑證取代再送一次 email 和密碼）。
- **登入**：密碼正確但帳號刪除中時回 403 `ACCOUNT_PENDING_DELETION`，不建立 session。密碼錯誤時照舊回 `INVALID_CREDENTIALS`，不透露帳號是否刪除中。
- **嘗試次數**：申請刪除和登入共用同一個「依 email 計數、15 分鐘 5 次」的上限（`login_fail:<email>`）。成功時歸零，和登入相同。登入時密碼正確但帳號刪除中，也算成功、歸零。取消刪除不比對密碼，不計數；憑證是 256 bits 隨機值，猜不到。

### 2.2 Schema

- `DeletionRequest`：`{ password: string }`，必填。
- `AccountDeletion`：`{ scheduledAt: date-time }`，必填，帳號會在這個時間之後被永久刪除。
- `DeletionCancel`：`{ cancelToken: string }`，必填。
- `Problem`：新增兩個選填欄位，只在 `code` 是 `ACCOUNT_PENDING_DELETION` 時有值：`deletionScheduledAt: date-time`（M7 的刪除日期）、`deletionCancelToken: string`（取消憑證）。RFC 9457 允許在 problem 加上擴充欄位（我的決定：不用另一種登入回應，`AuthResult` 不變）。

`scheduledAt` 是申請時間加 14 天（精確時間）。背景工作每天執行一次，實際刪除會在 `scheduledAt` 之後的 24 小時內發生。App 顯示的日期是 `scheduledAt` 在裝置時區的日期。

## 3. 後端

### 3.1 外鍵 `ON DELETE` 規則

寫進 `CLAUDE.md`「資料庫」段落，之後每張表都照著做：

- **同一個領域內**，子資料離開父資料就沒有意義時，用 `ON DELETE CASCADE`。
- **跨領域的外鍵**不寫 `ON DELETE`（預設 `NO ACTION`，擋下刪除）。刪除時由跨領域流程 package（例如 `account`）依領域依賴方向，從最上層往下呼叫各領域 `Service` 的刪除方法，最後刪被依賴的那一方。
- 子資料要在父資料刪掉之後保留時，用 `ON DELETE SET NULL`。
- `moderation` 只存其他領域的 ID、不設外鍵（既有規則），不受影響。

**這輪的 migration**：`designer_applications.user_id` 和 `designers.user_id` 目前是 `ON DELETE CASCADE`（`designer` 指向 `auth`，跨領域），改成不寫 `ON DELETE`。`designers.application_id` 是同一個領域內的外鍵，維持現狀，由 `designer` 的刪除方法先刪 `designers` 再刪申請。

### 3.2 `users` 新增欄位

同一個 migration（`<時間戳>_add_user_deletion.tx.up.sql` / `.tx.down.sql`，連同 §3.1 的外鍵變更）：

| 欄位 | 型別 | 說明 |
|---|---|---|
| `deletion_requested_at` | `timestamptz null` | 申請刪除的時間 |
| `deletion_scheduled_at` | `timestamptz null` | 申請時間加 14 天 |

- `check`：兩個欄位同時為 null 或同時有值。
- 部分索引 on `(deletion_scheduled_at) where deletion_scheduled_at is not null`：背景工作找到期的帳號。
- 兩個欄位都是 null 表示正常帳號；有值表示刪除中。

### 3.3 `auth` 領域（`server/internal/domain/auth/`）

**Session 存法**

- **token 格式**：`<user id>.<secret>`。`secret` 是 32 bytes 隨機值，base64url 編碼。App 仍把 token 當成不透明字串，不用改。
- **Redis**：每個使用者一個 Hash，key 是 `user_sessions:<user id>`，field 是 `sha256(secret)` 的 hex，value 是建立時間（RFC 3339）。只存雜湊，Redis 的資料外洩也拿不到可用的 token（和現在相同）。
- **期限**：每個 field 各自有 `sessionTTL`（30 天）的期限。建立時用 `HSETEX … EX <sessionTTL>` 一個指令寫入 field 並設定期限；Hash 本身不設期限，field 全部過期後 Redis 會自動刪掉整個 key。
- **驗證**（`Authenticate`）：拆出 user id 和 secret，任一段格式不對就回 `ErrUnauthenticated`，不查 Redis；再用 `HGETEX … EX <sessionTTL>` 讀取這個 field，同時延長它的期限。讀不到就回 `ErrUnauthenticated`。
- **登出**：`HDEL` 這個 field。
- **撤銷全部 session**（`revokeAllSessions`）：`DEL user_sessions:<user id>`。
- `platform/redis.Client` 新增需要的 Hash 操作（例如 `HSetEx`、`HGetEx`、`HDel`），一樣自動加上 key 前綴；不再需要的字串操作保留，其他功能還在用。
- **安全**：token 帶 user id 不降低強度，能不能用只取決於 256 bits 的 `secret`；知道別人的 user id 也只能對那個 Hash 猜一個 256 bits 的值。多洩漏的是 user id 和 UUIDv7 裡的註冊時間，拿到 token 的人本來就能冒用帳號，所以可以接受。token 一樣不能寫進 log。
- **Redis 版本**：`HSETEX`、`HGETEX` 需要 Redis 8.0 以上。本機 compose 是 8.12；部署時選擇的 Redis 服務要符合，寫進 `docs/tech-stack.md`。
- **既有的 token**：格式不同，上線後全部失效，所有人重新登入一次。目前只有開發資料，不處理。舊的 `session:<hash>` key 會在 30 天內自己過期。

**取消憑證**

- 登入時密碼正確但帳號刪除中，產生 32 bytes 隨機值（base64url）作為取消憑證，Redis 存 `deletion_cancel:<sha256 hex>` → user id，期限 10 分鐘。
- 只存雜湊（使用者決定，2026-12-11）：憑證能換到 session，有效期間和 session token 一樣敏感；Redis 的備份、複本或監控記錄外流時，看到 key 也拿不到可用的憑證。和 session 的存法一致。
- 只能用來呼叫取消刪除，不是 session，不能呼叫其他 API。
- 取消時用 `GETDEL` 一次取出並刪除，所以只能用一次，兩個並行的請求只有一個拿得到。
- 同一個帳號在 10 分鐘內多次登入會有多張有效的憑證，任何一張都能取消，可以接受。
- `platform/redis.Client` 新增 `GetDel`。

**`Service` 新增或修改的方法**

| 方法 | 行為 |
|---|---|
申請刪除、取消刪除、到期刪除都要同時改 `auth` 和其他領域的資料。交易、鎖和步驟順序全部由 `auth` 的方法控制；其他領域要做的事由呼叫的人（`account`，§3.5）以函式傳入，`auth` 在固定的時間點、在同一個交易裡呼叫它（使用者決定，2026-12-11：順序由 API 的形狀保證，不靠註解）。`auth` 只收到函式，不 import 其他領域，依賴方向不變。

| 方法 | 步驟（依序） |
|---|---|
| `RequestDeletion(ctx, password, hide func(ctx context.Context, userID uuid.UUID) error) (time.Time, error)` | 取得目前登入的使用者 → 計數（上限同登入）→ 比對密碼，錯誤回 `ErrInvalidPassword`，正確時歸零 → 開交易：鎖住使用者、設定兩個刪除欄位（已經是刪除中時維持原本的時間）→ 呼叫 `hide` → 提交 → 撤銷全部 session → 回傳 `deletion_scheduled_at` |
| `CancelDeletion(ctx, cancelToken, unhide func(ctx context.Context, userID uuid.UUID) error) (*AuthResult, error)` | 用 `GETDEL` 取出並作廢憑證，不存在回 `ErrInvalidCancelToken` → 開交易：鎖住使用者（不存在回 `ErrInvalidCancelToken`）、清掉兩個刪除欄位（不是刪除中時略過）→ 呼叫 `unhide` → 提交 → 建立 session |
| `UsersDueForDeletion(ctx, now, after, limit) ([]uuid.UUID, error)` | `deletion_scheduled_at <= now` 且 `id > after` 的使用者，依 `id` 排序，最多 `limit` 筆（游標分頁；第一批傳 `uuid.Nil`） |
| `PurgeIfDue(ctx, userID, now, deleteData func(ctx context.Context) error) (bool, error)` | 開交易：鎖住使用者 → 不存在、不是刪除中或還沒到期就結束，回傳 `false` → 呼叫 `deleteData` → 刪除 `users` 這一列 → 提交 → 撤銷全部 session → 回傳 `true` |
| `Login`（既有） | 密碼正確後，帳號刪除中時回帶 `Extensions` 的 `ErrAccountPendingDeletion`（code `ACCOUNT_PENDING_DELETION`），不建立 session |

- 傳入的函式回傳錯誤時，整個交易回滾，`auth` 把錯誤原樣回傳。
- 交易用 `platform/db.RunInTx`；傳入的函式拿到的 `ctx` 帶著同一個交易，其他領域的 store 從 context 取得連線（`CLAUDE.md`「交易」）。
- 三個方法都是先鎖 `users` 那一列，才呼叫傳入的函式。所有改到同一個使用者的流程鎖的順序一致，不會互相等待（deadlock）。
- 每個方法的註解寫清楚：傳入的函式在哪個時間點、在哪個交易裡被呼叫。
- 內部步驟（驗證密碼、作廢憑證、撤銷 session、建立 session）是 `auth` 的未公開方法，不對外提供。

`ErrAccountPendingDeletion` 是 `apperr`（`ACCOUNT_PENDING_DELETION`、403、「帳號刪除中」）。`Login` 回傳它的副本，用 `apperr.Error` 的 `Extensions` 帶刪除時間和取消憑證（key 是 `deletionScheduledAt`、`deletionCancelToken`）；`errors.Is` 依 code 比對，副本仍等於 `ErrAccountPendingDeletion`。handler 既有的錯誤處理把 `Extensions` 併進 problem，不需要為它另寫分支。`ErrInvalidCancelToken` 是 `apperr`（`INVALID_CANCEL_TOKEN`、401、「請重新登入」）。`ErrInvalidPassword` 是 `apperr`（`INVALID_PASSWORD`、422、「密碼不正確」）。

**並行：登入和申請刪除同時發生（接受的風險）**

一個登入請求可能在申請刪除提交之前讀到「正常帳號」，卻在撤銷 session 之後才建立 session，讓刪除中的帳號在那台裝置留下一個可用的 session。這要另一台裝置在申請刪除的同一瞬間登入，機率很低；發生時那台裝置在 14 天內仍可使用，但刪除不受影響（到期時 `PurgeIfDue` 會刪掉整個 Hash），對其他人的隱藏也不受影響（§3.6 看資料庫的狀態）。所以不另外處理（使用者決定，2026-12-11）。

只保留一個不花成本的順序：`RequestDeletion` 先提交刪除欄位，再撤銷 session。反過來會讓撤銷和提交之間登入的請求也拿到 session。

2.5 的停權會遇到同樣的情況，而且後果較嚴重（被停權的人保有 session），到時候重新評估。

取消刪除和到期刪除的並行由兩者都先鎖 `users` 那一列處理：取消先提交，`Purge` 讀到不是刪除中就跳過；`Purge` 先提交，取消讀不到使用者，回 `INVALID_CANCEL_TOKEN`，不會建立 session。

### 3.4 `designer` 領域（`server/internal/domain/designer/`）

| 方法 | 行為 |
|---|---|
| `DeleteUserData(ctx, userID) error` | 必須在交易裡呼叫。先刪 `designers`，再刪這個使用者的所有 `designer_applications`。沒有資料時不是錯誤 |

### 3.5 `account` 流程與 River

**`account` package（`server/internal/flow/account/`）**

| 方法 | 行為 |
|---|---|
| `RequestDeletion(ctx, password) (time.Time, error)` | 呼叫 `auth.RequestDeletion`，傳入的 `hide` 依序呼叫各領域的 `HideUser`（§3.6，這輪沒有，傳入的函式直接回 `nil`） |
| `CancelDeletion(ctx, cancelToken) (*auth.AuthResult, error)` | 呼叫 `auth.CancelDeletion`，傳入的 `unhide` 依序呼叫各領域的 `UnhideUser`（這輪沒有） |
| `Purge(ctx, now) (int, error)` | 用 `auth.UsersDueForDeletion` 分批取得到期的使用者（每批 100 筆，以上一批最後一個 id 當游標；每個使用者在同一次執行只試一次，取到的筆數小於 100 就停止，所以持續失敗的使用者不會擋住其他人）。每個使用者呼叫一次 `auth.PurgeIfDue`，傳入的 `deleteData` 呼叫 `designer.DeleteUserData`；回傳 `false`（剛被取消）就跳過。回傳刪除的數量。單一使用者失敗時記 log、繼續下一個，最後回傳合併的錯誤。每個帳號之間停 100ms，避免背景刪除占滿資料庫（不論成功失敗；每批的最後一個之後不停；`ctx` 結束時立刻停止） |

`account` 只決定呼叫哪些領域和順序，不碰交易和鎖。刪除順序依領域依賴方向從上往下：之後加入 `social`、`work`、`shop` 時，加在 `designer` 之前的對應位置。資料庫以外的東西（例如 2.3 的 Cloudflare 影片），由各領域的刪除方法在交易提交之後處理，並設計成重跑也安全。

**River**

- `platform/river`：建立 River client（`riverpgxv5`，使用 `platform/db` 的 pgx 連線池）。
- River 的資料表用 River 官方工具產生 SQL（`go run github.com/riverqueue/river/cmd/river@<版本> migrate-get`），存成一對 bun migration（`<時間戳>_river.tx.up.sql` / `.tx.down.sql`）。只有一套 migration，`make migrate` 和測試資料庫（`dbtest` 用 `migrations.Up` 建範本）都會包含 River 的表（我的決定）。之後升級 River 需要新的 schema 時，同樣用 `migrate-get` 產生新的一對 migration。
- 工作的參數型別 `PurgeArgs`（River 的 `JobArgs`）放在 `flow/account`；執行工作的 `AccountPurge`（`Worker` 實作）放在 `server/internal/worker/`，呼叫 `account.Purge(ctx, time.Now())`（`CLAUDE.md`「import 規則」的 River 分工）。
- `cmd/worker`：組裝依賴、註冊 worker，以 periodic job 每 24 小時執行一次 `AccountPurge`，啟動時也執行一次。`AccountPurge` 單次時限 30 分鐘，最多執行 3 次。多個 worker 同時執行時，由 River 的 leader 排程，不會重複。
- `make worker`：本機啟動 worker（和 `make api` 一樣讀 `.env`）。
- compose 不加 worker 服務：本機和 API 一樣用 `make` 啟動。

### 3.6 刪除中的帳號對其他人隱藏

Apple 和 Google 都沒有規定刪除中的帳號要隱藏（2026-12-11 查過兩邊的說明）；這是產品上的選擇：按下刪除後，別人就不該再看到這個人的內容（使用者決定）。

**做法：每個領域在自己的表上存隱藏狀態**（使用者決定，2026-12-11）

- 顯示使用者內容的領域，在自己的表上加隱藏欄位（例如 `designers.hidden_at`、之後的 `works.owner_hidden_at`），並提供 `HideUser(ctx, userID)`、`UnhideUser(ctx, userID)`。它們由 `account` 放進傳給 `auth` 的函式，在 `auth` 開的交易裡執行。
- 查詢只看自己的欄位，不 JOIN `users`（分層規則不允許），也不先向 `auth` 取清單。熱門查詢（例如影片流）可以建 `WHERE … IS NULL` 的部分索引。
- `auth.RequestDeletion` 和 `auth.CancelDeletion` 在同一個交易裡呼叫傳入的 `hide`、`unhide`，和 `auth` 的狀態一起提交，不會有「帳號已取消刪除，內容卻還隱藏」的情況。
- 2.5 的停權、管理員隱藏使用者，可以共用同一個欄位。
- 這輪沒有任何畫面顯示其他使用者的內容，所以不建隱藏欄位。2.2 做設計師頁時，`designers` 加上第一個。
- 這條規則寫進 `CLAUDE.md` 的後端分層。

**比較過的做法**

| 做法 | 取捨 | 結果 |
|---|---|---|
| 各領域存自己的隱藏狀態 | 查詢最快、可以進索引，符合分層；同一個狀態存在好幾處，靠 `account` 在同一個交易裡更新 | 採用 |
| 查詢時帶入刪除中的 user id 清單 | 不用改其他表；每次查詢先取清單，條件用不到索引 | 不採用 |
| 查完再過濾 | 最簡單；每頁筆數不固定，影片流不適合 | 不採用 |
| JOIN `users` | 違反「不直接查詢其他領域的資料表」 | 不採用 |

跨領域的報表（例如 2.6 管理後台的統計）怎麼查，到 2.6 再定規則（使用者決定）。

### 3.7 handler

- `server/internal/handler/auth.go`：`RequestAccountDeletion`、`CancelAccountDeletion` 呼叫 `account.Service`；`Login` 的 `ErrAccountPendingDeletion` 由 `problem.go` 的錯誤處理轉成 403 problem，`Extensions` 裡的 `deletionScheduledAt`、`deletionCancelToken` 併進本文（基本欄位不會被覆蓋）。
- `handler.NewRouter` 多接收 `*account.Service`；`cmd/apisrv` 組裝。
- `CancelAccountDeletion` 回應的 `user.isDesigner` 一樣呼叫 `designer.Service.IsDesigner`。

## 4. App（`apps/mobile/src/`）

> 在 App PR（`feat/account-deletion-app`）實作。

放在 `features/auth/`（帳號的登入和刪除都屬於 auth）。

### 4.1 入口

暫時的首頁（`app/index.tsx`）在登出按鈕旁邊加一個「刪除帳號」按鈕，點了到 M6。做「我的」頁和設定頁時搬過去。

### 4.2 畫面

- **刪除帳號**（`app/account/delete.tsx`，依畫布 M6）：
  - 標題「刪除帳號」，說明「送出後會立刻登出所有裝置。帳號會保留 14 天，這段期間重新登入就能取消刪除。」
  - 卡片標題「14 天後會永久刪除，無法復原」，清單：帳號和登入資料、個人資料和風格偏好、設計師資料和身分審核紀錄、作品集：上傳的影片和照片、你發表的留言、按讚、收藏和追蹤的紀錄。卡片底部「刪除完成前，這個 email 不能用來註冊新帳號。」
  - 「輸入密碼確認」欄位；`INVALID_PASSWORD` 時顯示「密碼不正確」，`TOO_MANY_ATTEMPTS` 沿用登入的訊息。
  - 紅色（`#B4234F`）「刪除帳號」按鈕、「取消」返回。
  - 成功後清掉本機 token，回到登入頁。
- **帳號刪除中**（`app/(auth)/pending-deletion.tsx`，依畫布 M7；這時還沒有 session，所以和登入頁放在同一組只給未登入者的路由）：
  - 登入收到 `ACCOUNT_PENDING_DELETION` 時進入。
  - 標題「你的帳號將在 <日期> 刪除」，說明「你在 <申請日期> 申請刪除帳號。取消刪除後，帳號會恢復正常，可以繼續使用。」卡片「選擇維持刪除，帳號會在 <日期> 永久刪除，無法復原。」
  - 登入的 403 回應只有刪除時間，沒有申請時間。申請日期用刪除時間減 14 天計算（我的決定：不為了一行文字多加欄位）。
  - 「取消刪除並登入」呼叫 `POST /v1/auth/deletion/cancel`，帶登入 403 附上的取消憑證，成功後和登入成功一樣存 token、進入首頁。`INVALID_CANCEL_TOKEN` 時用對話框顯示「請重新登入」，按「好」後回到登入頁。
  - 「維持刪除」回到登入頁。
  - 取消憑證和刪除時間只存在記憶體（不持久化的 Zustand store），不放進路由參數。App 不保留密碼。

## 5. 測試

### 5.1 後端

- `auth`（`dbtest`、`redistest`）：
  - `RequestDeletion`：密碼正確 → 欄位有值、時間是申請時間加 14 天、`hide` 被呼叫一次、兩個裝置的 session 都失效；密碼錯誤 → `INVALID_PASSWORD`，`hide` 沒被呼叫、欄位不變、session 還在；第 6 次嘗試 → `TOO_MANY_ATTEMPTS`；已是刪除中 → 時間不變；`hide` 回傳錯誤 → 欄位不變、session 還在。
  - 登入：刪除中帳號、密碼正確 → `ACCOUNT_PENDING_DELETION` 帶刪除時間、沒有建立 session；密碼錯誤 → `INVALID_CREDENTIALS`。
  - `CancelDeletion`：欄位清空、`unhide` 被呼叫、得到可用的 session；同一張憑證用第二次 → `INVALID_CANCEL_TOKEN`；超過 10 分鐘 → `INVALID_CANCEL_TOKEN`；兩個請求同時用同一張憑證，只有一個成功；憑證有效但帳號已不是刪除中 → 建立 session；帳號已刪除 → `INVALID_CANCEL_TOKEN`、沒有建立 session；`unhide` 回傳錯誤 → 欄位不變、沒有建立 session。
  - Session：token 格式是 `<user id>.<secret>`；格式不對、user id 和 secret 對不上（拿 A 的 secret 配 B 的 id）都回 `UNAUTHENTICATED`；驗證會延長這個 field 的期限，不影響同一個使用者的其他 session；登出只刪掉自己這個 field；field 過期後驗證失敗；撤銷全部後同一個使用者的每個 token 都失效，其他使用者不受影響。
  - `PurgeIfDue`：到期 → `deleteData` 被呼叫、`users` 刪除、session 失效、回傳 true；未到期、已取消、不存在 → `deleteData` 沒被呼叫、回傳 false；`deleteData` 回傳錯誤 → 使用者還在、session 還在。
- `designer`：`DeleteUserData` 刪掉設計師和所有申請；沒有資料時成功。
- 外鍵：還有 `designers` 或申請時直接刪 `users` 會失敗。
- `account`：
  - 到期的帳號被刪除：`users`、`designers`、申請都不在，session 失效；之後同一個 email 可以註冊。
  - 未到期、已取消的帳號不受影響。
  - 取消刪除和 `Purge` 並行：結束後帳號不是「已取消卻被刪掉」。
  - 某一步失敗時整個交易回滾，帳號和資料都還在，其他使用者照常刪除。
- worker：`AccountPurge` 呼叫 `Purge`（用 River 的測試工具執行一次）。
- handler（httptest）：
  - 申請刪除：未登入 → 401；body 缺 `password` → 400；密碼錯誤 → 422 `INVALID_PASSWORD`；成功 → 200 `scheduledAt`，同一個 token 之後打 `/v1/me` → 401。
  - 登入刪除中的帳號 → 403 `ACCOUNT_PENDING_DELETION`，problem 帶 `deletionScheduledAt`、`deletionCancelToken`。
  - 取消刪除 → 200 `AuthResult`，token 可以使用；錯誤的憑證 → 401 `INVALID_CANCEL_TOKEN`。

### 5.2 App

> 在 App PR 實作。

- M6：密碼欄位、錯誤訊息、成功後清掉 token 回到登入頁。
- 登入收到 `ACCOUNT_PENDING_DELETION` → M7，日期正確。
- M7：「取消刪除並登入」成功進入首頁；`INVALID_CANCEL_TOKEN` 回登入頁；「維持刪除」回登入頁；取消憑證沒有持久化。
- 模擬器手動驗證一次：申請刪除 → 回到登入頁 → 登入看到 M7 → 維持刪除 → 再登入 → 取消刪除並登入 → 首頁。

## 6. 文件更新

> 在 server PR 完成。

- `CLAUDE.md`「資料庫」：加入 §3.1 的外鍵規則。
- `CLAUDE.md`：補上 `make worker`。
- `CLAUDE.md` 後端分層：加入 §3.6 的隱藏規則（顯示使用者內容的領域存自己的隱藏狀態，由 `account` 在同一個交易裡設定）。
- `docs/tech-stack.md` 第 4 節：刪除帳號保留 14 天、期間可取消；刪除中的帳號對其他人隱藏（§3.6）；token 格式和 session 的 Hash 存法（§3.3）；Redis 需要 8.0 以上。

## 後續待辦

- **在交易裡排 River 工作**：目前 `platform/river` 的 client 用 pgx driver，還不能在 `RunInTx`（bun 交易）裡排工作。第一次需要時，先加用 `riverdatabasesql` 的 insert-only client（取 `bun.Tx` 底下的 `*sql.Tx`）。
- **`AccountPurge` 的單次時限**：目前是 30 分鐘。2.3 的刪除方法加入刪影片後重新評估；調到 1 小時以上時，要一起調高 River client 的 `RescueStuckJobsAfter`（預設 1 小時），否則還在執行的工作會被當成卡住而重複執行。
- **持續刪除失敗的帳號**：目前只有 log，沒有告警。
- **管理員核准和 `Purge` 同時處理同一人**：可能 deadlock 或外鍵失敗，結果是該帳號延後一天刪除（deadlock 時被中止的也可能是核准那一邊，管理員重試即可）。

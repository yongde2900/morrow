# Morrow

美業短影音平台的 monorepo。技術選型、API 規範、MVP 範圍：`docs/tech-stack.md`。

## 開發流程

每一輪只處理一個子功能，依序使用 superpowers skills：using-git-worktrees → brainstorming → writing-plans → subagent-driven-development（由 Herdr agent 執行）→ verification-before-completion → finishing-a-development-branch。先開 worktree，spec 和 plan 都 commit 在這輪的分支上，跟著 PR 合併；main 只透過 PR 改變。

開始一輪、派任務給 Herdr agent、或準備合併之前，讀 `docs/dev-workflow.md`（每一步的產出、Herdr agent 的分工和審查方式、定期審查）。收尾時推上 GitHub 開 PR，CI 通過後等使用者 approve，才合併並刪除 worktree。

`docs/superpowers/` 底下的 spec 和 plan 只是各輪的歷程紀錄，不放現行規則，也不從其他文件指向它們當作規則。規則寫在本文件；太長的細節放在 `docs/` 底下，再從這裡指過去。

開始一輪之前，查最新的 `audit/*` tag 之後 main 合併了幾個 commit（指令見 `docs/dev-workflow.md` 的「定期審查」），6 個以上或還沒有任何 `audit/*` tag 時，先提醒使用者做定期審查，由使用者決定先審查還是先做這一輪。

### 一個 PR 只改一端

一個 PR 只能改 server 端或 App 端其中一邊。

| 端 | 包含 |
|---|---|
| server | `server/`、`infra/`、`compose.yaml`、`api/openapi.yaml`，以及 `make gen` 產生的兩邊程式碼：`server/internal/api/gen/`、`apps/mobile/src/api/gen/` |
| App | `apps/mobile/` 中 `src/api/gen/` 以外的部分 |

- `apps/mobile/src/api/gen/` 由規格產生，不是 App 的手寫變更，所以跟著改規格的 server PR 一起 commit。CI 的 `check-gen` 要求兩邊的產生程式碼都和規格一致，只 commit 其中一邊會失敗。
- 文件（spec、plan、`CLAUDE.md`、`docs/tech-stack.md`）跟著所屬的那一端。
- 根目錄設定（`Makefile`、`.github/workflows/`、`.env.example`、`package.json`、`pnpm-lock.yaml`）跟著它服務的那一端；同一個檔案兩端都要改時，各自在自己的 PR 裡改自己那部分。
- 產生器的設定和版本（`apps/mobile/orval.config.ts`、orval 依賴與 `gen` script、server 的 `go generate` 設定）跟著 `make gen` 的產出，算 server 端。
- 不屬於任何一端的變更（流程文件、`CLAUDE.md` 的流程與通用段落、`.gitignore`、`.nvmrc`、`pnpm-workspace.yaml` 等兩端共用的設定）可以單獨開一個 PR，也可以跟著任何一端的 PR，但不能讓一個 PR 同時含有兩端的變更。只改這類檔案的 PR，分支用 `docs/<主題>` 或 `chore/<主題>`。
- server PR 必須讓 App 繼續通過 typecheck，所以規格只做向下相容的變更。在 response 的 enum 加值（例如新的錯誤碼）不算不相容，`make breaking` 只列成警告（`api/oasdiff-levels.txt`）；但加值後 App 若有窮舉這個 enum 的地方，typecheck 會失敗：先開 App PR 讓窮舉有預設處理、不依賴新值，再開加值的 server PR；做不到時由使用者決定例外。需要改名或刪除時分三步：server PR 新增新的 → App PR 改用新的 → 下一個 server PR 刪除舊的。

一個子功能同時需要兩端時，仍然算一輪，依序做兩個 PR：

1. 共用一份設計文件；計畫分成「server」和「App」兩部分。兩端共用的設計文件和計畫 commit 在第一個 PR（server PR）；App PR 可以更新計畫中 App 部分的內容（例如勾選步驟、修訂 App 的任務）。
2. 先執行 server 部分：實作 → 驗證 → 開 PR → CI 通過 → 等使用者 approve → 合併。
3. server PR 開出、CI 通過之後，就可以開始 App 部分，不必等 server PR 合併：從 server 分支開 worktree，分支命名 `feat/<主題>-app`（這樣才有 `make gen` 產生的程式碼），再走一次實作 → 驗證 → 開 PR。App 分支只 commit App 端的變更。
4. server PR 還沒合併時，App PR 的 base 設成 server 分支，PR 的 diff 才只有 App 的變更。server PR 的 review 改到 API 時，App 分支 rebase 到更新後的 server 分支跟上。
5. server PR 合併之後，App 分支 rebase 到 main（`git rebase --onto origin/main <server 分支的最後一個 commit>`），推上去（force-push 前先問使用者），PR 的 base 改成 main；CI 通過 → 等使用者 approve → 合併。App PR 不能比 server PR 先合併。

只需要一端的子功能，照原本的流程做一個 PR。

## 後端分層（`server/internal/`）

本節和下一節是分層規則的唯一來源，修改分層時只改這裡。新增領域或處理跨領域功能時，先讀 `docs/domain-boundaries.md`（怎麼切領域、跨領域的六種做法）。

- **領域 package**：放在 `server/internal/domain/<領域>/`：`auth`、`designer`、`shop`、`work`、`social`、`moderation`。每個領域有 `service.go`（業務邏輯，對外公開 `Service`）、`store.go`（bun 查詢，只給同 package 使用）、`cache.go`（Redis 操作，只給同 package 使用；用到 Redis 的領域才有；service 只透過 cache 存取 Redis，不直接持有 Redis client）、`model.go`（領域型別）；檔案太大時依主題拆開，例如 `service_comment.go`。
- **Redis 只放可以遺失的資料**：遺失了也能接受，而且要往安全的方向失敗（例如登出、要求重試），不能造成資料錯誤或權限錯誤。必須保留的資料放 Postgres。因此 Redis 的存取層叫 `cache`，部署不開持久化。
- **handler**：實作 oapi-codegen 產生的 `StrictServerInterface`，每個領域一個檔案。`handler` 是唯一 import `api/gen` 的 package，負責 API 型別和領域型別的轉換；領域 package 不 import `api/gen` 或 `handler`。
- **跨領域呼叫**：service 使用自己的 store；需要其他領域的資料時，呼叫對方公開的 `Service`，不使用對方的 store，也不直接查詢對方的資料表。
- **領域依賴方向**（箭頭指向被依賴的一方）：
  ```
  auth ← designer ← shop
              ↑
            work ← social
              ↓      ↓
            moderation
  ```
  `moderation` 是底層領域（檢舉、封鎖、禁用詞、審核紀錄），不 import 任何其他領域，只存對方的 ID。新增依賴會違反這個方向時，把那段邏輯放進跨領域流程 package。
- **import 規則**：

  下表列出每一層能 import 的 package（路徑省略前綴 `github.com/yongde2900/morrow/server/internal/`）：

  | package | 可以 import | 不可以 import |
  |---|---|---|
  | `domain/<領域>` | 依賴方向圖上它能到達的領域、`platform/*`、`apperr` | `flow/*`、`handler`、`api/gen`、`worker`、圖上到不了的領域 |
  | `flow/<流程>` | 任何 `domain/*`、`platform/*`、`apperr` | `handler`、`api/gen`、`worker`、其他 `flow/*` |
  | `handler` | `domain/*`、`flow/*`、`platform/*`、`api/gen`、`apperr` | `worker` |
  | `worker` | `domain/*`、`flow/*`、`platform/*`、`apperr` | `handler`、`api/gen` |
  | `platform/*` | 其他 `platform/*` | `domain/*`、`flow/*`、`handler`、`api/gen`、`worker` |
  | `apperr`、`textutil` | 標準庫和外部套件 | 任何 `internal/` 下的 package |
  | `cmd/*` | 任何 package | — |

  `apperr`、`textutil` 任何 package 都可以 import（上表各列省略不寫 `textutil`）。

  各領域可以 import 的領域（依依賴方向圖，直接或間接到達的都算）：

  | 領域 | 可以 import 的領域 |
  |---|---|
  | `auth` | 無 |
  | `designer` | `auth` |
  | `shop` | `designer`、`auth` |
  | `work` | `designer`、`auth`、`moderation` |
  | `social` | `work`、`designer`、`auth`、`moderation` |
  | `moderation` | 無 |

  `flow` 之間不互相 import（流程之間需要共用時，把共用的部分放回領域）。

  `make test` 會跑 `server/internal/importrules` 的測試，依上面兩張表檢查每個 package（含測試檔）的 import，違反或新增了表上沒有的 package 都會失敗。改表時一起改那個測試。

  `worker` 和 `handler` 一樣是外部事件的入口（River 的工作），只負責收到工作後呼叫 `Service`，不放商業邏輯。只跟一個領域有關的工作直接呼叫該領域；跨領域的工作呼叫 `flow`。River 的分工：

  - 工作的參數型別（`JobArgs`）放在發起工作的領域或流程 package，讓它能在自己的交易裡排工作，不必 import `worker`。
  - 執行工作的程式（`Worker` 實作）放在 `worker`，import 參數型別，呼叫對應的 `Service`。
- **跨領域流程 package**：放在 `server/internal/flow/<流程>/`，依主題命名，位在領域之上。`account`（帳號生命週期，例如刪除帳號）、`enforcement`（管理員的審核決定：影片審核、隱藏留言、停權）。它們可以 import 任何領域；領域 package 不 import 它們。新的跨領域流程依主題在 `flow/` 底下另建 package；`flow/` 和 `domain/`、`platform/` 一樣只是分組的目錄，不在裡面直接放程式碼，也不建立 `usecase` 這類收納所有流程的 package。
- **刪除中帳號的隱藏**：顯示使用者內容的領域，在自己的表上存隱藏狀態（例如 `designers.hidden_at`），並提供 `HideUser(ctx, tx, userID)`、`UnhideUser(ctx, tx, userID)`。`account` 把它們放進傳給 `auth` 的函式，用 `auth` 開的交易（`tx`）設定，和帳號狀態一起提交。查詢只看自己的欄位，不 JOIN `users`，也不先向 `auth` 取清單。
- **`platform/`**（`db`、`redis`、`cloudflare`、`localvideo`、`river`、`logctx`；測試用的 `logtest`、`db/dbtest`、`redis/redistest`）：任何 package 都可以使用；`platform` 不 import 任何領域或流程 package。
- **和領域無關的工具**：其他領域也可能用到的工具，一開始就放在 `internal/` 下依內容命名的共用 package（例如 `textutil`：移除零寬字元、檢查控制字元的 `Normalize`），不放在領域 package 裡；不建立 `util`、`common` 這類說不出內容的 package。
- **依賴注入**：依賴用建構式注入，在 `cmd/` 組裝。Postgres、Redis 等能在本機以 docker 執行的依賴，直接使用具體型別；呼叫第三方服務時，由使用的領域或流程 package 定義只含所需方法的小 interface，方法只用標準型別或 `platform` 的型別，實作放在 `platform/<服務>/`，測試時注入 fake。
- **交易**：明確傳遞，不放進 context。`platform/db` 提供 `RunInTx(ctx, fn func(ctx context.Context, tx bun.Tx) error) error`；store 在 service 建構時注入連線池（`&store{db: d.Bun()}`），`withTx(tx)` 回傳綁在交易上的 `txStore`：store 的查詢都能透過它跑在交易裡，鎖資料列的查詢只定義在 `txStore` 上，沒有交易就呼叫不到。service 在交易外用 `s.store`，在 `RunInTx` 裡用 `st := s.store.withTx(tx)`，並把 `tx` 傳給要一起提交的函式。要和呼叫者一起提交的公開方法（`HideUser`、`DeleteUserData`、`auth.LockDeletionState`、`designer.LockActiveDesigner`、`moderation.Record`、`work.Hide` 等）收 `tx bun.Tx`、自己不開交易，跨領域共用同一個交易就靠把 `tx` 傳過去；`platform/river` 的 `Inserter.InsertTx(ctx, tx, …)` 在同一個交易裡排工作，隨交易 commit 或 rollback。`RunInTx` 不支援巢狀，已經有 `tx` 時往下傳，不再開交易；`fn` 裡不要用 `s.store` 或 `s.db.Bun()` 查詢，那會跑在交易外，碰到交易自己鎖住的列會死鎖。
- **交易裡不呼叫外部服務**（Cloudflare 等第三方 API）：外部呼叫會讓交易和它持有的鎖跟著等，而且交易 rollback 時外部的變更收不回來。需要外部服務的結果才能寫入時，先在交易外呼叫，再開交易寫入，交易失敗時視需要在交易外補償（例如刪掉會持續計費的資源）；寫入之後才需要通知外部時，在交易裡用 `InsertTx` 排 River 工作，commit 之後由 worker 呼叫並重試。同一個資源的外部呼叫需要依序執行時（例如讀狀態再寫到外部服務），用 `platform/db` 的 `WithLock(ctx, key, fn)` 拿 advisory lock，不要開交易鎖資料列；`fn` 裡的查詢用它傳入的 `conn`，不要用 `s.store`，否則連線池用完時會卡死。
- **錯誤**：領域回傳 `apperr.Error{Code, Status, Title}`；`handler` 轉成 RFC 9457 `application/problem+json`。`Code` 要列在 `api/openapi.yaml` 的 `ProblemCode` enum：`apperr.New` 會登記錯誤碼，`handler` 的測試比對登記的錯誤碼和 enum，兩邊要一致（錯誤碼都用 `apperr.New` 定義成 package 變數，handler 自己的也一樣）。其他錯誤一律回 500、`code` 為 `INTERNAL`，完整錯誤只寫進 log。
- **log**：正式執行的 log 是 JSON（`logctx.New`）。請求內的 log 一律用 `slog.*Context` 傳入請求的 context，`request_id` 由 `platform/logctx` 自動加上；每個請求由 `handler` 的 access log 寫一行（method、path、status、bytes、耗時），不記 query、header、body；panic 由 `handler` 的 `recoverPanic` 記錄。耗時一律記毫秒，欄位名 duration_ms。
- **測試**：service 和 store 用真的 Postgres（docker compose，含 PostGIS、pgvector）；cache 的測試用 `redistest`；handler 用 `httptest`。
- 領域和流程 package 在開發該功能時才建立。

## App 分層（`apps/mobile/src/`）

- **介面設計**：App 畫面以 [Morrow App 介面設計](https://claude.ai/artifact/TGh3UM5pq6hdryEefizz8E) 畫布為準。畫布上標示為未來功能的預約、評價、私訊，MVP 先不做；MVP 才有的畫面在「MVP 補充畫面」那一排（M1–M11）。做 App 畫面前先看畫布上對應的畫面。
- **`app/`**：Expo Router 頁面，只負責組合 feature。登入後才能看的頁面放 `app/(app)/`，登出狀態的頁面放 `app/(auth)/`；根 layout 只守這兩個群組，新頁面放對資料夾就受保護（`src/__tests__/route-groups.test.tsx` 檢查每個路由檔都在其中一個群組裡）。
- **`features/<領域>/`**：`auth`、`feed`、`designer`、`work`、`social`、`moderation`、`service`（服務是否可用，例如 API 無法使用時的 M8）。內部依需要建立 `components/`、`hooks/`（包裝 orval 產生的 hooks）、`store.ts`（Zustand 本機狀態）。
- **`ui/`**：共用 UI 元件和設計 token。
- **`api/`**：`gen/`（orval 產生）、`fetcher.ts`（`ApiError.code` 的型別是產生的 `ProblemCode`，比對錯誤碼打錯時 typecheck 會失敗）和 `errors.ts`（`errorMessage`：依錯誤碼回傳訊息的共用函式；各 feature 只放自己的訊息表）。
- **`lib/`**：和功能無關的工具。
- **依賴方向**：`app/` → `features/` → `ui/`、`api/`、`lib/`。feature 之間不互相 import，需要組合時在 `app/` 的頁面組合，或由 feature 接受頁面傳入的元件。`ui/` 不 import 任何 feature，也不呼叫 API。`api/` 以外，只有 `features/` 使用 `api/gen/`。這些規則由 `apps/mobile/eslint.config.js` 的 `no-restricted-imports` 檢查（只看 `@/` 開頭的 import），改規則時一起改。
- **資料層**：orval 產生的 TanStack Query hooks 就是資料層，App 不另外建立 service 或 repository 層。
- feature 和其中的資料夾在開發該功能時才建立。
- **Android**：iOS 先上架。Android 需要另外處理、這次先不做的地方，記在 `docs/android.md`；開始做 Android 版時照它逐項處理。

## Commit

commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。

## 資料庫

- 本機資料庫：`make db-up` 啟動 Postgres 18（含 PostGIS、pgvector）和 Redis，`make db-down` 停止。
- Redis：程式用 `REDIS_URL`，測試用 `TEST_REDIS_URL`（預設都是 `redis://localhost:6379/0`），換 port 改 `MORROW_REDIS_PORT`。需要 Redis 的測試用 `redistest.New(t)`，每個測試有自己的 key 前綴，測完自動清掉。
- 連線設定：`make` 會讀根目錄的 `.env`；本機要換 Postgres 的 port 改 `MORROW_DB_PORT`（Redis 見上一項）。`make migrate` 用 `DATABASE_URL`，測試用 `TEST_DATABASE_URL`，兩者預設都跟著這個 port。不透過 make、直接執行 `go test` 時，`TEST_DATABASE_URL` 預設是 `localhost:5432`。
- migration 放在 `server/db/migrations/`，用 `make migrate-create name=<名稱>` 建立，`make migrate` 套用。
- migration 一律是成對的 `.tx.up.sql` / `.tx.down.sql`，在交易裡執行；只有不能在交易裡執行的語句（例如 `CREATE INDEX CONCURRENTLY`）才用 `.up.sql` / `.down.sql`。
- 需要資料庫的測試用 `dbtest.New(t)` 取得專屬的資料庫，不要直接連開發用的 `morrow` 資料庫。
- migration 被中斷後如果出現 `migrations table is already locked`：確認沒有其他 migration 正在執行，再執行 `docker compose exec -T db psql -U morrow -d morrow -c "DELETE FROM bun_migration_locks"`。
- 外鍵欄位都要有索引（主鍵或以這些欄位開頭的索引都算，部分索引不算），刪除父資料時 Postgres 才不用整張掃子表。
- 外鍵的 `ON DELETE`：
  - 同一個領域內，子資料離開父資料就沒有意義時，用 `ON DELETE CASCADE`。
  - 跨領域的外鍵不用 `CASCADE`，預設 `NO ACTION`（擋下刪除）。刪除時由跨領域流程 package（例如 `account`）依領域依賴方向，從最上層往下呼叫各領域 `Service` 的刪除方法，最後刪被依賴的那一方。
  - 子資料要在父資料刪掉之後保留時，用 `ON DELETE SET NULL`（同領域、跨領域都一樣）。
  - `moderation` 只存其他領域的 ID、不設外鍵，不受影響。
- 上面兩條外鍵規則由 `server/db/migrations` 的 `TestForeignKeyRules` 掃描所有外鍵檢查。新增資料表時把它和所屬領域加進測試裡的 `tableDomains`；`ON DELETE` 不是 `NO ACTION` 的外鍵加進 `deleteActions`。
- 背景工作：`make worker` 啟動執行 River 工作的程式（先 `make db-up`、`make migrate`）。啟動時和之後每 24 小時刪除一次到期的帳號。每 5 分鐘對帳處理中的作品。`make api`、`make worker`、`make work-hide`/`make work-unhide` 需要在 `.env` 設定 `VIDEO_HOST`（`local` 或 `cloudflare`，見 `.env.example` 和 `docs/cloudflare-stream.md`；`local` 需要 ffmpeg）。

## 設計師申請審核

管理後台（開發順序 #29）完成前的暫時做法，用指令審核。指令連的是 `DATABASE_URL`。

1. `make designer-applications`：列出審核中的申請，每行開頭是申請的 id。
2. `make designer-approve id=<id>`：核准，申請人成為設計師。
3. `make designer-reject id=<id> reason="<原因>"`：駁回，原因需要 1 到 200 個字。原因裡不要用 `"`、`` ` ``、`$`，make 會把原因交給 shell 展開。

## 作品下架

管理後台（開發順序 #29）完成前的暫時做法，用指令下架。指令連的是 `DATABASE_URL`，並依 `VIDEO_HOST` 組裝影片服務（`cloudflare` 需要 Cloudflare 的設定；`local` 不需要 webhook secret），下架後讓影片停止公開播放。

1. `make work-hide id=<id> reason="<原因>"`：下架已發布的作品，原因需要 1 到 200 個字。原因裡不要用 `"`、`` ` ``、`$`，make 會把原因交給 shell 展開。
2. `make work-unhide id=<id>`：恢復被下架的作品。

指令在資料庫改好時就成功，並在同一個交易裡排對齊影片公開狀態的工作，由 `make worker` 執行並在失敗時重試；worker 沒在跑時，影片要等它啟動後才會停止公開播放。重新執行同一個指令會回報 `WORK_STATUS_CONFLICT`，不會多記一筆審核紀錄。

## API 變更

先改 `api/openapi.yaml`，再執行 `make gen`，產生的程式碼一起 commit。`server/internal/api/gen/` 和 `apps/mobile/src/api/gen/` 由工具產生，要改就改規格後重新產生。

## 完成前

宣告完成之前，先 `make db-up`，再實際執行 `make check-gen` 和 `make test` 並確認通過。改到 App 時，也要執行 `pnpm --filter mobile lint`。Node 版本以 `.nvmrc` 為準。

每個 App PR 都要附模擬器截圖：在 iOS 模擬器上跑這個分支、接本機 server，截下新增或改變的每個畫面和狀態，放進 PR 描述。怎麼開 App、操作模擬器、放截圖，見 `docs/app-screenshots.md`。

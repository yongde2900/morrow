# Morrow

美業短影音平台的 monorepo。技術選型、API 規範、MVP 範圍：`docs/tech-stack.md`。

## 開發流程

每一輪只處理一個子功能，依序使用 superpowers skills：using-git-worktrees → brainstorming → writing-plans → subagent-driven-development（由 Herdr agent 執行）→ verification-before-completion → finishing-a-development-branch。先開 worktree，spec 和 plan 都 commit 在這輪的分支上，跟著 PR 合併；main 只透過 PR 改變。

開始一輪、派任務給 Herdr agent、或準備合併之前，讀 `docs/superpowers/specs/2026-12-09-dev-workflow-and-backend-layering-design.md` 的 A 節。收尾時推上 GitHub 開 PR，CI 通過後等使用者 approve，才合併並刪除 worktree。

## 後端分層（`server/internal/`）

本節和下一節是分層規則的唯一來源，修改分層時只改這裡。

- **領域 package**：`auth`、`designer`、`shop`、`work`、`social`、`moderation`。每個領域有 `service.go`（業務邏輯，對外公開 `Service`）、`store.go`（bun 查詢，只給同 package 使用）、`model.go`（領域型別）；檔案太大時依主題拆開，例如 `service_comment.go`。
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
- **跨領域流程 package**：依主題命名，位在領域之上。`account`（帳號生命週期，例如刪除帳號）、`enforcement`（管理員的審核決定：影片審核、隱藏留言、停權）。它們可以 import 任何領域；領域 package 不 import 它們。新的跨領域流程依主題另建 package，不建立 `usecase/`、`flow/` 這類通用的集合 package。
- **`platform/`**（`db`、`redis`、`cloudflare`、`river`）：任何 package 都可以使用；`platform` 不 import 任何領域或流程 package。
- **交易**：`platform/db` 提供 `RunInTx(ctx, fn func(ctx context.Context) error) error`，把交易放進 context；store 一律從 context 取得連線，所以同一個交易可以跨多個 store 和 River 工作。
- **錯誤**：領域回傳 `apperr.Error{Code, Status, Title}`；`handler` 轉成 RFC 9457 `application/problem+json`。其他錯誤一律回 500、`code` 為 `INTERNAL`，完整錯誤只寫進 log。
- **測試**：service 和 store 用真的 Postgres（docker compose，含 PostGIS、pgvector）；handler 用 `httptest`。
- 領域和流程 package 在開發該功能時才建立。

## App 分層（`apps/mobile/src/`）

- **介面設計**：App 畫面以 [Morrow App 介面設計](https://claude.ai/artifact/TGh3UM5pq6hdryEefizz8E) 畫布為準。畫布上標示為未來功能的預約、評價、私訊，MVP 先不做；MVP 才有的畫面在「MVP 補充畫面」那一排（M1–M5）。做 App 畫面前先看畫布上對應的畫面。
- **`app/`**：Expo Router 頁面，只負責組合 feature。
- **`features/<領域>/`**：`auth`、`feed`、`designer`、`work`、`social`、`moderation`。內部依需要建立 `components/`、`hooks/`（包裝 orval 產生的 hooks）、`store.ts`（Zustand 本機狀態）。
- **`ui/`**：共用 UI 元件和設計 token。
- **`api/`**：`gen/`（orval 產生）和 `fetcher.ts`。
- **`lib/`**：和功能無關的工具。
- **依賴方向**：`app/` → `features/` → `ui/`、`api/`、`lib/`。feature 之間不互相 import，需要組合時在 `app/` 的頁面組合，或由 feature 接受頁面傳入的元件。`ui/` 不 import 任何 feature，也不呼叫 API。只有 `features/` 使用 `api/gen/`。
- **資料層**：orval 產生的 TanStack Query hooks 就是資料層，App 不另外建立 service 或 repository 層。
- feature 和其中的資料夾在開發該功能時才建立。

## Commit

commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。

## 資料庫

- 本機資料庫：`make db-up` 啟動（Postgres 18 + PostGIS + pgvector），`make db-down` 停止。
- 連線設定：`make` 會讀根目錄的 `.env`；本機要換 port 只改 `MORROW_DB_PORT`。`make migrate` 用 `DATABASE_URL`，測試用 `TEST_DATABASE_URL`，兩者預設都跟著這個 port。不透過 make、直接執行 `go test` 時，`TEST_DATABASE_URL` 預設是 `localhost:5432`。
- migration 放在 `server/db/migrations/`，用 `make migrate-create name=<名稱>` 建立，`make migrate` 套用。
- migration 一律是成對的 `.tx.up.sql` / `.tx.down.sql`，在交易裡執行；只有不能在交易裡執行的語句（例如 `CREATE INDEX CONCURRENTLY`）才用 `.up.sql` / `.down.sql`。
- 需要資料庫的測試用 `dbtest.New(t)` 取得專屬的資料庫，不要直接連開發用的 `morrow` 資料庫。
- migration 被中斷後如果出現 `migrations table is already locked`：確認沒有其他 migration 正在執行，再執行 `docker compose exec -T db psql -U morrow -d morrow -c "DELETE FROM bun_migration_locks"`。

## API 變更

先改 `api/openapi.yaml`，再執行 `make gen`，產生的程式碼一起 commit。`server/internal/api/gen/` 和 `apps/mobile/src/api/gen/` 由工具產生，要改就改規格後重新產生。

## 完成前

宣告完成之前，先 `make db-up`，再實際執行 `make check-gen` 和 `make test` 並確認通過。Node 版本以 `.nvmrc` 為準。

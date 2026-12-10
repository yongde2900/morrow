# 一個 PR 只改一端

> 日期：2026-12-10
> 狀態：已核准
> 修改對象：根目錄 `CLAUDE.md` 的「開發流程」。規則完整寫在 `CLAUDE.md`，作為唯一來源；`docs/superpowers/specs/2026-12-09-dev-workflow-and-backend-layering-design.md` 的 A 節只加修訂註記，說明規則在 `CLAUDE.md`。

## 目的

一個 PR 只能改 server 端或 App 端其中一邊，不能同時有兩邊的變更。

## 規則

### 哪些檔案屬於哪一端

| 端 | 包含 |
|---|---|
| server | `server/`、`infra/`、`compose.yaml`、`api/openapi.yaml`，以及 `make gen` 產生的兩邊程式碼：`server/internal/api/gen/`、`apps/mobile/src/api/gen/` |
| App | `apps/mobile/` 中 `src/api/gen/` 以外的部分 |

- `apps/mobile/src/api/gen/` 由規格產生，不是 App 的手寫變更，所以跟著改規格的 server PR 一起 commit。CI 的 `check-gen` 要求兩邊的產生程式碼都和規格一致，只 commit 其中一邊會失敗。
- 文件（spec、plan、`CLAUDE.md`、`docs/tech-stack.md`）跟著所屬的那一端。
- 根目錄設定（`Makefile`、`.github/workflows/`、`.env.example`、`package.json`、`pnpm-lock.yaml`）跟著它服務的那一端；同一個檔案兩端都要改時，各自在自己的 PR 裡改自己那部分。
- 產生器的設定和版本（`apps/mobile/orval.config.ts`、orval 依賴與 `gen` script、server 的 `go generate` 設定）跟著 `make gen` 的產出，算 server 端。
- 不屬於任何一端的變更（流程文件、`CLAUDE.md` 的流程與通用段落、`.gitignore`、`.nvmrc`、`pnpm-workspace.yaml` 等兩端共用的設定）可以單獨開一個 PR，也可以跟著任何一端的 PR，但不能讓一個 PR 同時含有兩端的變更。只改這類檔案的 PR，分支用 `docs/<主題>` 或 `chore/<主題>`。
- server PR 必須讓 App 繼續通過 typecheck，所以規格只做向下相容的變更。需要改名或刪除時分三步：server PR 新增新的 → App PR 改用新的 → 下一個 server PR 刪除舊的。

### 一個子功能同時需要兩端

仍然算一輪，依序做兩個 PR：

1. 共用一份設計文件；計畫分成「server」和「App」兩部分。兩端共用的設計文件和計畫 commit 在第一個 PR（server PR）；App PR 可以更新計畫中 App 部分的內容（例如勾選步驟、修訂 App 的任務）。
2. 先執行 server 部分：實作 → 驗證 → 開 PR → CI 通過 → 等使用者 approve → 合併。
3. server PR 合併之後，才開始 App 部分：從更新後的 main 開 worktree，分支命名 `feat/<主題>-app`，再走一次實作 → 驗證 → 開 PR → CI 通過 → 等使用者 approve → 合併。

只需要一端的子功能，照原本的流程做一個 PR。

## 考慮過的做法

| 做法 | 取捨 | 結論 |
|---|---|---|
| A. 一輪產出兩個 PR，server 合併後才開始 App | 需求只討論一次，兩端共用一份設計，介面不會對不上；App 要等 server 合併 | **採用** |
| B. 拆成兩輪，各自有設計文件和計畫 | 每輪單純；同一個功能要討論兩次，兩份設計可能互相矛盾 | 不採用 |
| 兩端同時開發、各開一個 PR | 最快；App 會建立在還沒合併、可能還會改的 API 上 | 不採用：使用者要求 server 合併後才開始 App |

## 套用到進行中的 PR #3（email 登入）

PR #3 同時有 server 和 App 的變更，依新規則拆開：

1. 先把目前完整的分支另存為本機分支 `feat/email-auth-app-wip`，保留 App 端的程式碼。
2. PR #3 加一個 commit，把 App 端的檔案，以及為 App 服務的根目錄設定（例如 `pnpm-lock.yaml`、`Makefile` 中 App 的部分、`.github/workflows/` 中 App 的部分）還原成 main 的版本，並在設計文件註明 App 部分改到後續 PR。PR #3 只剩 server 端，照流程驗證、等 approve、合併。
3. PR #3 合併後，從 main 開 `feat/email-auth-app`，帶入備份分支 `feat/email-auth-app-wip` 的 App 程式碼，並修正審查時發現的 App 問題（依畫布 M1、M2 重做畫面、鍵盤處理、`anchor`、`ios.bundleIdentifier`、字型）。

這一節的工作在本 PR 合併之後，於 PR #3 的分支上進行，不在本 PR 的範圍內。

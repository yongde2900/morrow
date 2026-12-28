# 開發流程與分層設計

> 日期：2026-12-09
> 狀態：已核准。B、C 節的分層規則已移到根目錄 `CLAUDE.md`，之後以 `CLAUDE.md` 為準；本文件的 B、C 節只保留當時的設計紀錄。

這份文件定義三件事：

1. 用 superpowers skills 串起來的開發流程，實作階段由 Herdr 的 agent 執行。
2. Go 後端 `server/internal/` 的 package 分層規則。
3. App `apps/mobile/src/` 的分層規則。

---

## A. 開發流程

### A.1 一輪的範圍

一輪完整流程只處理**一個子功能**，例如「Apple 登入 + session」、「LINE 登入」、「刪除帳號」，而不是整個「認證與帳號」。

### A.2 步驟

| 步驟 | Skill | 產出 |
|---|---|---|
| 1. 開分支 | `superpowers:using-git-worktrees` | worktree 放在 `.worktrees/<主題>`（列在 `.gitignore`），分支命名 `feat/<主題>` |
| 2. 釐清需求 | `superpowers:brainstorming` | `docs/superpowers/specs/YYYY-MM-DD-<主題>-design.md`。會動到 API 時，spec 必須寫出 `api/openapi.yaml` 的變更 |
| 3. 拆計畫 | `superpowers:writing-plans` | `docs/superpowers/plans/YYYY-MM-DD-<主題>.md` |
| 4. 實作 | `superpowers:subagent-driven-development`，改用 Herdr 執行（見 A.3） | 每個任務一個以上的 commit |
| 5. 驗證 | `superpowers:verification-before-completion` | `make check-gen`、`make test` 實際執行過而且通過 |
| 6. 收尾 | `superpowers:finishing-a-development-branch` | 推上 GitHub 開 PR，CI 通過後**停下來等使用者 approve**；approve 之後才合併、刪除 worktree |

每一步的產出（spec、plan）都要 commit，而且全部 commit 在這輪的分支上，跟著 PR 合併；不直接 commit 到 main。（2026-12-09 修訂：原本 spec 和 plan 在 main 上 commit。）

（2026-12-10 修訂：一個 PR 只能改 server 端或 App 端其中一邊，規則寫在根目錄 `CLAUDE.md` 的「開發流程」。）

### A.3 實作階段：用 Herdr agent 執行 subagent-driven-development

**角色**

| 角色 | 執行位置 | 模型 | 職責 |
|---|---|---|---|
| 協調者 | 目前的 session | — | 依計畫派任務、轉送審查意見、跑驗證、決定下一步。不寫實作程式碼 |
| `implementer` | Herdr pane | claude sonnet | 依任務內容用 TDD 實作並 commit |
| `reviewer` | Herdr pane | claude opus | 審查每個任務，以及最後整個分支的 diff |

**開始實作時**

1. 在協調者旁邊開兩個 pane，工作目錄都設為這輪的 worktree。
2. 分別啟動 `implementer`（claude sonnet）和 `reviewer`（claude opus）。整輪都重複使用這兩個 pane。

**每個任務的循環**

1. 對 `implementer` 送 `/clear`，再送任務內容：計畫裡該任務的原文，以及「先寫失敗的測試，再實作，完成後 commit」的要求。
2. 等 `implementer` 完成。
3. 對 `reviewer` 送 `/clear`，請它審查這個任務的變更，依序檢查：
   1. 是否符合 spec 和計畫
   2. 程式碼品質，以及是否遵守 `CLAUDE.md` 的分層規則
   3. 測試抓不抓得到錯：挑一個這次新增的關鍵條件改壞（例如 `>=` 改成 `>`、拿掉一個檢查），跑相關測試確認會失敗，再用 `git checkout -- <檔案>` 還原；審查結束前 `git status` 必須是乾淨的。改壞之後測試仍然通過，列為 Important。

   意見分成 Important（要修才算通過）和 Minor，並標明是這次的變更造成的，還是原本就有的。原本就有的問題不擋這個任務，協調者記下來，留給 A.6 的定期審查。（2026-12-28 修訂：加入第 3 項和意見分類。）
4. 審查有問題時，把意見送回 `implementer` 修正，回到第 3 步，直到 `reviewer` 通過。
5. 協調者自己執行該任務相關的測試，確認通過後才進入下一個任務。

**所有任務完成後**

- `reviewer` 審查整個分支相對於 main 的 diff。
- 協調者進入步驟 5（驗證）。

**agent 被擋住時**

- Herdr 回報 agent 狀態為 `blocked`（權限確認或提問）時，協調者讀取畫面內容，轉給使用者決定，不代替使用者回答。

### A.4 規則放在哪裡

根目錄新增 `CLAUDE.md`，寫入：

- 這份流程的摘要（指向本文件）
- B 節（後端）和 C 節（App）的分層和依賴規則
- 常用指令：`make gen`、`make check-gen`、`make test`

Herdr 裡的 agent 啟動時也會讀到這份 `CLAUDE.md`。

### A.5 前置條件

- 開始第一輪之前要先建立 GitHub repo，並推上 main，步驟 6 才能開 PR、跑 CI。

### A.6 定期審查

（2026-12-28 新增。）每一輪的審查只看那一輪的 diff，看不到跨 PR 累積的問題：前後寫法不一致、規則改了但舊程式碼沒跟上、過時的註解、重複的 helper、某個模組慢慢變得太大。定期審查整個 main 來補這一塊。

**時機**：開始新的一輪之前，協調者查上一次審查之後 main 合併了幾個 commit：

```sh
git fetch origin --tags
last=$(git tag -l 'audit/*' --sort=-creatordate | head -1)
git rev-list --count --first-parent "${last:-$(git rev-list --max-parents=0 origin/main)}"..origin/main
```

6 個以上（或還沒有任何 `audit/*` tag）時，先提醒使用者該做定期審查，由使用者決定先審查還是先做這一輪。

**內容**：

1. `code-review` skill：範圍是最新的 `audit/*` tag 到 `origin/main`（第一次從 main 的第一個 commit 開始）。Standards 那一側對照 `CLAUDE.md`。
2. `/improve-codebase-architecture`：看模組的深淺、耦合和邊界。這個 skill 只能由使用者自己輸入指令啟動；協調者提醒使用者執行，不代替使用者啟動。使用者否決某個建議而且理由之後還用得到時，照 skill 的提示記成 ADR，下次就不會再被提出。

**結果**：每個問題分成兩類。小問題集中在一個 `chore/<主題>` PR 修；大問題排進 `docs/tech-stack.md` 的開發順序。

**打 tag**：審查完成後，在審查時的 `origin/main` 打 `audit/YYYY-MM-DD` 並推上去，下次審查從這裡開始。

---

## B. 後端 package 分層

### B.1 結構

```
server/internal/
├── api/gen/          # oapi-codegen 產生，不要手改
├── handler/          # 實作 StrictServerInterface，每個領域一個檔案
├── apperr/           # 共用的錯誤型別
├── auth/             # 使用者、登入、session
├── designer/         # 設計師檔案、申請、服務價目、聯繫方式
├── shop/             # 店家、任職關係
├── work/             # 作品、上傳、影片流
├── social/           # 按讚、收藏、追蹤、留言
├── moderation/       # 檢舉、封鎖、影片審核、禁用詞
├── account/          # 跨領域流程：帳號生命週期（刪除帳號，之後可能有匯出資料）
├── enforcement/      # 跨領域流程：管理員的審核決定（影片審核、隱藏留言、停權）
└── platform/         # 基礎建設
    ├── db/           # bun 連線、交易
    ├── redis/
    ├── cloudflare/
    └── river/
```

領域 package 只在真的開始開發該功能時才建立，不預先建空資料夾。

### B.2 領域 package 內部

每個領域固定三個檔案：

| 檔案 | 內容 |
|---|---|
| `service.go` | 業務邏輯，對外公開的 `Service` |
| `store.go` | bun 查詢，只給同一個 package 的 service 使用 |
| `model.go` | 領域型別 |

檔案太大時依主題拆開，例如 `service_comment.go`、`store_comment.go`。

### B.3 依賴規則

1. **handler → 領域 service。** 只有 `handler` 會 import `api/gen`，負責在產生的 API 型別和領域型別之間轉換。領域 package 不能 import `api/gen` 或 `handler`。
2. **service → 自己的 store，以及其他領域的 service。** 不能使用其他領域的 store 或直接查詢其他領域的資料表。
3. **領域之間只能單向依賴。** 箭頭指向被依賴的一方：
   ```
   auth ← designer ← shop
               ↑
             work ← social
               ↓      ↓
             moderation
   ```
   - `moderation` 是底層領域：只負責檢舉、封鎖、禁用詞、審核紀錄，不 import 任何其他領域（只存對方的 ID）。`work` 和 `social` 用它做禁用詞過濾和封鎖檢查。
   - 會改變內容狀態的管理決定（影片審核通過或退回、隱藏留言、停權使用者）不放在 `moderation`，而是放在跨領域流程 package `enforcement/`（規則 4），由它記錄審核結果並呼叫 `work`、`social` 改變狀態。
   - 新增依賴時，如果會違反這個方向，代表那段邏輯應該放到跨領域流程 package。
4. **跨領域流程依主題各自建立 package，位在領域之上。** 例如 `account/` 負責帳號生命週期，`enforcement/` 負責管理員的審核決定；之後有新的跨領域流程，再依主題另外建立 package。規則：
   - 可以 import 任何領域 package。
   - 領域 package 不能 import 它們。
   - 不建立 `usecase/`、`flow/` 這類通用的集合 package。
5. **`platform/` 任何 package 都可以使用，但 `platform/` 不能 import 任何領域或流程 package。**

### B.4 交易

- `platform/db` 提供 `RunInTx(ctx, fn func(ctx context.Context) error) error`，把交易放進 context。
- store 一律從 context 取得資料庫連線（有交易就用交易，沒有就用連線池）。
- 同一個交易可以跨多個 store，也可以包含 River 背景工作的寫入，例如「建立作品」和「排轉檔工作」在同一個交易裡完成。

### B.5 錯誤

- 領域回傳 `apperr.Error`，包含 `Code`、`Status`、`Title`，例如 `apperr.New("COMMENT_NOT_FOUND", 404, "找不到留言")`。
- `handler` 統一把錯誤轉成 RFC 9457 `application/problem+json`（`api/openapi.yaml` 的 `Problem`）。
- 不是 `apperr.Error` 的錯誤一律回 500，`code` 為 `INTERNAL`，不把內部錯誤訊息回傳給 App，完整錯誤寫進 log。

### B.6 測試

- **service 和 store**：使用真的 Postgres（docker compose 啟動測試用資料庫，含 PostGIS 和 pgvector），不 mock 資料庫。
- **handler**：用 `httptest` 測試 API 行為，寫法同現有的 `server/internal/handler/handler_test.go`。

---

## C. App 分層

React Native 沒有官方的分層規範。Expo 只規定兩件事：`src/app/` 只能放路由，元件、hooks 等其他程式碼放在 `src/app/` 以外；預設範本提供 `src/components`、`src/constants`、`src/hooks` 作為起點。以下是 Morrow 自己的規則，做法和後端一樣依功能（領域）分。

### C.1 結構

```
apps/mobile/src/
├── app/                # Expo Router 頁面：只負責組合 feature，不寫業務邏輯
├── features/           # 依領域分，對應後端的領域 package
│   ├── auth/
│   ├── feed/           # 影片流、播放器池
│   ├── designer/
│   ├── work/           # 上傳、作品管理
│   ├── social/         # 按讚、收藏、追蹤、留言
│   └── moderation/     # 檢舉、封鎖
├── ui/                 # 共用 UI 元件和設計 token（色票、字型）
├── api/
│   ├── gen/            # orval 產生，不要手改
│   └── fetcher.ts
└── lib/                # 和功能無關的工具，例如 secure-store、版本檢查
```

每個 feature 內部依需要建立：

| 位置 | 內容 |
|---|---|
| `components/` | 這個功能的元件 |
| `hooks/` | 包裝 orval 產生的 hooks，加上這個功能的邏輯 |
| `store.ts` | 這個功能的 Zustand 本機狀態，需要時才建立 |

feature 和其中的資料夾都只在開發該功能時才建立，不預先建空資料夾。

### C.2 依賴規則

1. 只能依 `app/` → `features/` → `ui/`、`api/`、`lib/` 的方向 import。
2. feature 之間不互相 import。需要組合不同 feature 時，在 `app/` 的頁面組合，或由 feature 提供參數讓頁面傳入其他 feature 的元件（例如影片流接受頁面傳入的按讚按鈕）。
3. `ui/` 不能 import 任何 feature，也不能呼叫 API。
4. `api/gen/` 只有 `features/` 可以使用，`app/` 的頁面不直接呼叫 API。

### C.3 資料層

App 不另外建立 service 或 repository 層。orval 產生的 TanStack Query hooks 就是資料層，負責取得資料、快取和更新；feature 的 hooks 直接包裝它們。

---

## D. 需要跟著調整的既有內容

- `docs/tech-stack.md` 第 2 節的 repo 結構：`server/internal/` 從 `handler/`、`service/`、`model/` 改為 B.1 的結構；`apps/mobile/` 改為 C.1 的結構（頁面在 `src/app/`，不是 `app/`）。
- `apps/mobile` 移除 Expo 範本的示範頁面和元件（`src/components`、`src/hooks`、`src/constants` 等），改成 C.1 的結構。
- `.gitignore` 加入 `.worktrees/`。
- 新增根目錄 `CLAUDE.md`（A.4）。
- 第一輪開始前建立 GitHub repo（A.5）。

# 開發流程

根目錄 `CLAUDE.md`「開發流程」的細節：每一輪的步驟、用 Herdr agent 實作的方式、定期審查。`docs/superpowers/` 底下的 spec 和 plan 只是各輪的歷程紀錄，現行規則以 `CLAUDE.md` 和這份文件為準。

## 步驟

一輪只處理一個子功能，例如「Apple 登入 + session」、「LINE 登入」、「刪除帳號」，而不是整個「認證與帳號」。

| 步驟 | Skill | 產出 |
|---|---|---|
| 1. 開分支 | `superpowers:using-git-worktrees` | worktree 放在 `.worktrees/<主題>`（列在 `.gitignore`），分支命名 `feat/<主題>` |
| 2. 釐清需求 | `superpowers:brainstorming` | `docs/superpowers/specs/YYYY-MM-DD-<主題>-design.md`。會動到 API 時，spec 必須寫出 `api/openapi.yaml` 的變更 |
| 3. 拆計畫 | `superpowers:writing-plans` | `docs/superpowers/plans/YYYY-MM-DD-<主題>.md` |
| 4. 實作 | `superpowers:subagent-driven-development`，改用 Herdr 執行（見下一節） | 每個任務一個以上的 commit |
| 5. 驗證 | `superpowers:verification-before-completion` | `make check-gen`、`make test` 實際執行過而且通過 |
| 6. 收尾 | `superpowers:finishing-a-development-branch` | 推上 GitHub 開 PR（App PR 附模擬器截圖，見 `docs/app-screenshots.md`），CI 通過後**停下來等使用者 approve**；approve 之後才合併、刪除 worktree |

spec 和 plan 都 commit 在這輪的分支上，跟著 PR 合併。

## 用 Herdr agent 實作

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

   意見分成 Important（要修才算通過）和 Minor，並標明是這次的變更造成的，還是原本就有的。原本就有的問題不擋這個任務，協調者記下來，留給定期審查。
4. 審查有問題時，把意見送回 `implementer` 修正，回到第 3 步，直到 `reviewer` 通過。
5. 協調者自己執行該任務相關的測試，確認通過後才進入下一個任務。

**所有任務完成後**

- `reviewer` 審查整個分支相對於 main 的 diff。
- 協調者進入步驟 5（驗證）。

**agent 被擋住時**

- Herdr 回報 agent 狀態為 `blocked`（權限確認或提問）時，協調者讀取畫面內容，轉給使用者決定，不代替使用者回答。

## 定期審查

每一輪的審查只看那一輪的 diff，看不到跨 PR 累積的問題：前後寫法不一致、規則改了但舊程式碼沒跟上、過時的註解、重複的 helper、某個模組慢慢變得太大。定期審查整個 main 來補這一塊。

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

# 作品公開狀態：影片對齊只走一條路

> 日期：2026-12-29
> 狀態：設計確定

第一次定期審查（2026-12-29）架構審查的第 1 項，同時修掉 code-review 找到的兩個問題：刪除中帳號的影片仍可公開播放（Spec 軸）、`expire` 在交易外刪影片且失敗不重試（Standards 軸）。只改 server。

## 為什麼

作品「公開」與否同時存在兩個地方：資料庫的狀態欄位，以及影片服務（Cloudflare Stream）的公開設定。現在讓兩邊一致的寫法有三種：

| 寫入 | 對齊方式 |
|---|---|
| `work.Moderate`（發布） | 先 `SetPublic(true)`，再寫資料庫 |
| `work.Update`（設計師下架、重新上架） | 在交易裡 `InsertTx(SyncVisibilityArgs)` |
| `enforcement.HideWork`/`UnhideWork`（管理員） | commit 之後同步呼叫 `SyncVisibility`，衝突時用 `errors.Join` 也要對齊 |

帳號刪除（`account.hideUser` → `work.HideUser`）則完全不對齊：只設 `owner_hidden_at`，而 `SyncVisibility` 的判斷刻意不看 `owner_hidden_at`，註解說交給刪帳號流程處理，但刪帳號流程從沒處理。結果是帳號申請刪除後的 14 天內，拿到播放網址的人照樣能播。

## 使用者的決定

- 帳號刪除中，作品影片改成需要簽章才能播；取消刪除時恢復公開（2026-12-29）。
- 管理員下架指令改成在交易裡排工作，不再在指令裡同步對齊影片服務（2026-12-29）。

## 設計

### 規則

改變作品公開狀態的寫入，在同一個交易裡用 `InsertTx` 排 `SyncVisibilityArgs`；worker 執行 `SyncVisibility`，讀作品**目前**的狀態再對齊，所以重複執行、工作順序前後顛倒都安全。

| 寫入 | 改成 |
|---|---|
| `work.Update` | 不變（已經這樣做） |
| `work.Hide` / `work.Unhide` | 在收到的 `tx` 裡排 `SyncVisibilityArgs` |
| `work.HideUser` / `work.UnhideUser` | 用 `InsertManyTx` 為該使用者每支 `status = published` 且 `unlisted_at IS NULL` 的作品各排一個 `SyncVisibilityArgs`；沒有作品時不排、不是錯誤 |
| `work.Moderate` | 不再直接 `SetPublic`：在交易裡鎖住作品、發布，並排 `SyncVisibilityArgs`。帳號刪除中才轉檔完成的作品會維持需要簽章（見下方「修訂」） |
| `work.expire`（上傳逾時） | 在把作品改成 failed 的交易裡排 `DeleteVideoArgs`，不再於 commit 後直接呼叫 `video.Delete` |

### 「公開」只定義一次

- `SyncVisibility` 改用 `w.Public()`（已發布、設計師沒下架、帳號不是刪除中），刪掉「不用 `Public()`」那段註解。
- `store.searchTags` 的 `LEFT JOIN` 不再手抄條件，和 `publicWorks` 共用同一段 SQL 條件（以表別名為參數）。
- `Public()` 和這段 SQL 條件放在一起，各自的註解指向對方。
- `visibleTo`、`MediaURLs` 已經用 `Public()`，不改。

### enforcement

`HideWork`/`UnhideWork` 只剩一個交易：呼叫 `work.Hide`/`work.Unhide` 和 `moderation.Record`。`sync` 刪除，回傳交易的錯誤。`enforcement` 不再 import `errors`（若沒有其他用途）。

`docs/domain-boundaries.md` 兩處拿 `enforcement` 的 `sync` 當例子（做法 4 的 `enforcement` 說明、做法 5 的最後一點），跟著改：commit 之後同步呼叫的例子改成「需要外部服務的結果才能寫入時先在交易外呼叫（`work.Create` 先向影片服務取得上傳網址）」，其餘交給做法 6。

### 指令行為（`make work-hide`/`make work-unhide`）

交易 commit 即成功。影片服務失敗由 worker 重試；重新執行同一個指令只回 `WORK_STATUS_CONFLICT`，不再對齊影片服務，也不會多記一筆審核紀錄。影片要等 `make worker` 在跑才會實際切換。

`cmd/work-review` 仍依 `VIDEO_HOST` 組裝影片服務，因為 `work.NewService` 需要它；這一輪不改組裝。

`CLAUDE.md`「作品下架」一節最後一段改成：

> 指令在資料庫改好時就成功，並在同一個交易裡排對齊影片公開狀態的工作，由 `make worker` 執行並在失敗時重試；worker 沒在跑時，影片要等它啟動後才會停止公開播放。重新執行同一個指令會回報 `WORK_STATUS_CONFLICT`，不會多記一筆審核紀錄。

## 測試

沿用現有寫法：直接查 `river_job` 表（例如 `service_manage_test.go` 的 `syncJobs`），交易真的 commit 或 rollback。不新增 fake。

**work**

- `TestHideAndUnhide`：`Hide`、`Unhide` 各排 1 個 `work_sync_visibility`；交易 rollback 時工作也不留下。
- `TestHideAndUnhideStatusErrors`：狀態不對時不排工作。
- `TestHideUserAndUnhideUser`：只為 published 且沒被設計師下架的作品排工作；hidden、unlisted、processing、failed 不排；沒有作品不是錯誤。
- `TestSyncVisibility`：`owner_hidden_at` 有值時 `SetPublic(false)`，清掉後回到 `true`。
- 新增：逾時的作品改成 failed，並在同一個交易裡排 `work_delete_video`，不直接呼叫 `video.Delete`。`TestReconcile` 若斷言直接刪除，改成查工作。
- `searchTags` 不把帳號刪除中的作品算進作品數：既有的 `TestHideUserAndUnhideUser` 已經涵蓋，改用共用條件後它必須繼續通過。

**enforcement**

- 保留 `TestHideWork`、`TestUnhideWork`（狀態、審核紀錄），並斷言排了 1 個 `work_sync_visibility`。
- 保留兩個 `…RecordFailureKeeps…`，補上斷言：交易 rollback 後沒有留下工作。
- 刪除 `TestHideWorkVideoFailureThenRetry`、`TestUnhideWorkVideoFailureThenRetry`、`TestConflictReportsSyncFailureToo`：測的同步對齊已不存在。
- 不再對影片 fake 做斷言；`work.NewService` 需要的 VideoHost 沿用測試現有的 fake。

**account**

- `TestDeletionHidesWorksAndCancellingUnhides`：申請刪除後，該帳號已發布的作品有 `work_sync_visibility` 工作；取消刪除後再多一個。這是「刪除中的影片仍公開」的回歸測試。

**worker、cmd**

- `worker.WorkSyncVisibility` 不改。
- `cmd/work-review` 的測試或說明若提到「重跑會再對齊」，跟著改。

## 修訂（2026-12-29，最終審查之後）

最終審查發現：`HideUser` 會為**所有**作品設 `owner_hidden_at`（包括還在轉檔的），但只為已發布的作品排對齊工作；之後轉檔完成，`Moderate` 不看 `owner_hidden_at`，直接 `SetPublic(true)` 再發布，影片就在刪除期間公開，也沒有工作會改回來。

使用者決定（2026-12-29）：`Moderate` 不再直接設公開，改成透過 `SyncVisibilityArgs` 處理。

- `Moderate` 先在交易外讀作品、確認是轉檔完成的 processing（之後接 Rekognition 等外部審核就放在這裡，交易外）；再開交易 `publishProcessing`（只更新 `status = processing` 的列），並在同一個交易裡排 `SyncVisibilityArgs`。交易外檢查之後狀態被改掉時不會發布，多排的工作讀目前狀態，無害；Task 5 審查後依使用者決定拿掉交易內的 `lockWork` 和重新檢查（它們只防這種無害情況，也測不到）。worker 依 `Public()` 對齊，帳號刪除中的作品就是需要簽章。
- 取捨：作品發布到影片真的公開之間，有幾秒鐘（worker 執行下一個工作的時間）作品已經出現在 feed、影片卻還需要簽章，這段期間播不出來。換來的是對齊只剩 `SyncVisibility` 一條路。
- `SetPublic` 在非測試程式裡只剩 `SyncVisibility` 呼叫。
- `docs/domain-boundaries.md` 做法 5 的例子改用 `work.Create`（先在交易外向影片服務取得上傳網址）。
- 測試：`TestModeratePublishesTheWork` 改成檢查發布並排 1 個 `work_sync_visibility`、不呼叫 `SetPublic`，重複執行不多排；新增帳號刪除中的轉檔完成作品經過 `Moderate` 之後排了工作、`SyncVisibility` 設成不公開；刪除 `TestModerateKeepsProcessingWhenSetPublicFails`；`worker` 的 `TestWorkModerateCallsModerate` 改成檢查工作。

## 驗證

`make db-up` 之後，`make check-gen` 沒有差異（不改規格）、`make test` 通過。

## 不做

- `work.Create` 和帳號刪除之間的競態（架構審查第 2 項，另一輪）。
- 已經在刪除中的帳號：上線前沒有正式資料，不補排既有帳號的對齊工作。
- 同一支作品的兩個 `work_sync_visibility` 工作同時執行時，較慢的 `SetPublic` 可能蓋掉較新的結果（需要多個 worker 並行加上外部呼叫延遲）。排進開發順序 #11e，另開一輪（使用者決定，2026-12-29）。

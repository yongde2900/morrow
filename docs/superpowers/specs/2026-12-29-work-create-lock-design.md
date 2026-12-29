# 建立作品時鎖住帳號

> 日期：2026-12-29
> 狀態：設計確定

第一次定期審查（2026-12-29）架構審查的第 2 項：`work.Create` 和帳號刪除之間的競態，以及鎖的順序只能靠呼叫端記住的問題。只改 server。

## 為什麼

`work.Create` 現在的順序：

1. 交易外 `designer.ActiveDesigner`：不是設計師或帳號刪除中（`designers.hidden_at` 有值）就回 `ErrNotDesigner`。
2. 交易外 `video.CreateUpload`：一次網路呼叫。
3. 開交易 `insertWork`，不鎖帳號。

1 到 3 之間，帳號刪除的交易可能先 commit：

- 申請刪除：`work.HideUser` 已經跑完，新作品的 `owner_hidden_at` 是空的；轉檔完成後作品在刪除期間公開。
- 到期刪除（Purge）：設計師那一列已刪，`insertWork` 因外鍵失敗回 500。

另外，交易失敗時（任何原因）2 建立的上傳都沒有人清掉：沒有 `works` 那一列，對帳也找不到它。

`auth.LockDeletionState` 的註解要求呼叫端先呼叫它、再取自己的鎖，順序才和刪除流程一致。目前只有 `designer.Approve` 照做，靠的是每個呼叫端自己記得。

## 使用者的決定

- 鎖的順序收進 `designer`：新增交易內鎖定可操作設計師的方法，`Approve` 和 `work.Create` 都改用（2026-12-29）。
- 交易失敗時，在交易外 best-effort 刪掉已建立的上傳，失敗只寫 log（2026-12-29）。

## 設計

### designer

- 內部 helper `lockAccount(ctx, tx, userID) (pendingDeletion bool, err error)`：依序呼叫 `s.auth.LockDeletionState(ctx, tx, userID)`、`s.store.withTx(tx).lockUser(ctx, userID)`。鎖的順序只寫在這裡，註解說明為什麼要先鎖 auth。
- `Approve` 把現在的兩步換成 `lockAccount`，行為不變。
- 新增公開方法：

  ```go
  // LockActiveDesigner 在 tx 裡鎖住帳號直到交易結束，回傳可以操作的設計師；
  // 不是設計師、被隱藏或帳號刪除中時回傳 ErrNotDesigner，使用者不存在時回傳 auth.ErrUnauthenticated。
  func (s *Service) LockActiveDesigner(ctx context.Context, tx bun.Tx, userID uuid.UUID) (*Designer, error)
  ```

  先 `lockAccount`，`pendingDeletion` 為 true 就回 `ErrNotDesigner`；再用 `withTx(tx)` 查沒被隱藏的設計師，找不到也回 `ErrNotDesigner`。
- `ActiveDesigner`（交易外、不鎖）保留：`work.Create` 的預先檢查和其他唯讀用途繼續用它。

### work.Create

```text
驗證輸入
ActiveDesigner（交易外，避免替不是設計師的人建立上傳）
ownServiceItem
CreateUpload（交易外）
RunInTx
  designer.LockActiveDesigner(tx)   ← 新增，交易的第一步
  ensureTags、insertWork
交易失敗 → video.Delete(videoID)（交易外，失敗只 slog.WarnContext），回傳交易的錯誤
```

- 回傳的 `Detail.Designer` 用交易裡鎖定時讀到的設計師。
- 帳號在預先檢查之後才進入刪除中：回 `ErrNotDesigner`，不寫入作品，刪掉上傳。
- 帳號在預先檢查之後被 Purge：`LockDeletionState` 回 `auth.ErrUnauthenticated`，不寫入作品，刪掉上傳。

### 文件

- `CLAUDE.md`「交易」一段列舉收 `tx` 的公開方法時，加上 `designer.LockActiveDesigner`。
- `auth.LockDeletionState` 的註解補一句：其他領域優先透過 `designer.LockActiveDesigner` 使用。

## 測試

**designer**

- `LockActiveDesigner`：一般設計師回傳設計師；不是設計師、`hidden_at` 有值、帳號刪除中（只設 `users.deletion_scheduled_at`）都回 `ErrNotDesigner`；使用者不存在回 `auth.ErrUnauthenticated`。
- 鎖：另一個交易用 `SELECT … FOR UPDATE` 鎖住 `users` 那一列時，`LockActiveDesigner` 要等到那個交易結束才回傳（用 channel 和逾時判斷）。
- 既有的 `Approve` 測試繼續通過。

**work**

- `fakeVideo` 新增 `onCreate func()`，在 `CreateUpload` 成功回傳前呼叫，模擬預先檢查和交易之間發生的事。
- 新增：`onCreate` 把帳號設成刪除中（`users.deletion_scheduled_at`、`designers.hidden_at`）→ `Create` 回 `ErrNotDesigner`、沒有 `works` 列、`deleted` 含這次的影片 id。
- 新增：`onCreate` 讓交易因其他原因失敗（例如刪掉設計師那一列後 `LockActiveDesigner` 找不到）→ 回錯誤並刪掉上傳。
- 新增：`deleteErr` 有值時，`Create` 仍回交易的錯誤（不是刪除的錯誤）。
- 既有的 `Create` 成功測試：`deleted` 為空。

## 驗證

`make db-up` 之後，`make check-gen` 沒有差異（不改規格）、`make test` 通過。

## 不做

- `designer` 其他寫入（`Apply`、服務項目、個人資料）改用 `LockActiveDesigner`：它們不在刪除中帳號會公開的路徑上，刪除中的設計師本來就看不到。
- `ownServiceItem` 在交易外檢查、交易裡沒有重新確認服務項目還在：外鍵會擋下，屬於另一個問題。
- 上傳建立後、App 還沒傳完檔案之前刪除帳號：作品已寫入並帶 `owner_hidden_at`，由既有流程處理。

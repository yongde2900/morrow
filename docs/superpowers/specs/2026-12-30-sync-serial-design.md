# 影片公開狀態的對齊不並行（開發順序 11e）

同一支作品的 `work_sync_visibility` 工作一次只跑一個。這輪只改 server，不改 API。

## 問題

`work.SyncVisibility` 先讀作品目前是否公開（`Work.Public()`），再呼叫 `VideoHost.SetPublic`。同一支作品的兩個工作同時跑時：

1. A 讀到公開，呼叫 `SetPublic(true)`，這個請求很慢。
2. 作品被下架，排了 B。B 讀到不公開，`SetPublic(false)` 先完成。
3. A 的請求最後才完成，影片停在公開，和作品狀態不符，而且不會再有工作來修正。

## 做法：advisory lock

`SyncVisibility` 在讀狀態之前，先拿這支作品的 Postgres session advisory lock，`SetPublic` 完成後才放掉。後到的工作要等前一個做完才讀狀態，所以讀到的一定是最新的值；它的 `SetPublic` 也一定在前一個之後送出。

不採用的做法：

- **River 的 unique 選項**：`ByState` 一定要包含 `running`，工作正在跑時新排的工作會被略過。正在跑的那個讀的是舊狀態，新的變更就丟了。
- **寫完再讀一次，不一樣就再寫**：不需要鎖，但正確性要靠推理才看得出來，還要限制重寫的次數。

### `platform/db`：`WithLock`

```go
// WithLock 在一條專用連線上拿 key 的 session advisory lock，執行 fn，結束後解鎖並歸還連線。
// fn 收到持鎖的連線 conn，查詢都要用它；fn 不在交易裡，可以呼叫外部服務。
// 等鎖時 ctx 結束就回傳包住 ctx 錯誤的錯誤；同一個 key 的 WithLock 依序執行。
func (d *DB) WithLock(ctx context.Context, key string, fn func(ctx context.Context, conn bun.IDB) error) error
```

- 用 `d.Bun().Conn(ctx)` 借一條連線，執行 `SELECT pg_advisory_lock(hashtextextended(?, 0))`。
- **fn 的查詢走持鎖的這條連線**，每個工作只用一條連線。如果 fn 另外從池裡借連線，連線池用完時（pgxpool 預設 `max(4, CPU 數)`，River 一次最多跑 10 個工作），拿到鎖的工作會等不到第二條連線，全部卡到逾時。帳號刪除時 `HideUser` 為設計師的每支作品各排一個對齊工作，很容易碰到。只用一條連線時，拿到鎖的工作一定做得完；等鎖的工作只會讓別人慢一點，不會卡死。
- fn 結束後用 `context.WithoutCancel(ctx)`（加 5 秒逾時）執行 `pg_advisory_unlock`，ctx 已經逾時也要解鎖。
- 加鎖或解鎖失敗時丟掉這條連線，連線斷開後 Postgres 會放掉鎖，鎖就不會跟著連線回到池裡。pgx 的 stdlib 在連線池模式下，database/sql 丟掉連線（`driver.ErrBadConn`）時只會把它放回 pgxpool，不會關掉。所以要用 `sql.Conn.Raw` 拿到 `*stdlib.Conn`，先關掉底層的 `*pgx.Conn`，再回傳 `driver.ErrBadConn`；pgxpool 收到已關閉的連線時會丟掉它。
- 例外：driver 自己回傳 `driver.ErrBadConn` 時，database/sql 已經先關掉 `sql.Conn`，`Raw` 不會執行。這時加鎖的查詢沒送出，就沒拿到鎖；解鎖用的是不會被取消的新 ctx，不會遇到這種情況。所以解鎖端不漏鎖，靠的是 `WithoutCancel`，不是 `discard`。加鎖失敗時的 `discard` 是防線：pgx 預設在 ctx 結束時已經會關掉連線，它防的是換了 ContextWatcherHandler 的情況，測試測不到。
- 同一個 key 巢狀呼叫 `WithLock` 會卡到 ctx 結束，因為用的是兩條不同的連線。
- 放在 `platform/db`，因為它和 `RunInTx` 一樣是通用的資料庫工具，跟領域無關。key 由呼叫者決定。
- 不同的 key 雜湊後可能相同，最壞情況只是兩支不相關的作品依序對齊，結果仍然正確。
- 鎖不開交易，所以不違反「交易裡不呼叫外部服務」。它只擋同一支作品的對齊工作，而這正是這次要的效果。

### `work.SyncVisibility`

```go
return s.db.WithLock(ctx, "work_sync_visibility:"+workID.String(), func(ctx context.Context, conn bun.IDB) error {
	w, err := (&store{db: conn}).workByID(ctx, workID)
	// … 和現在一樣：不存在回傳 ErrWorkNotFound，否則 SetPublic(w.VideoID, w.Public())
})
```

- 等鎖時會占住一個 worker 名額和一條連線，最多等到工作逾時（River 預設 1 分鐘）。逾時之後由 River 重試，鎖不會殘留。
- 排工作的地方（`Moderate`、`Update`、`Hide`、`Unhide`、`HideUser`、`UnhideUser`）都不用改。

## 測試

- `platform/db`：
  - 同一個 key 依序執行：第一個 fn 卡住時，第二個 fn 不會開始；第一個結束之後第二個才開始。
  - 不同的 key 互不阻擋。
  - fn 回傳錯誤、ctx 在 fn 裡被取消時照樣解鎖：WithLock 回傳之後，`pg_locks` 裡這個資料庫沒有 advisory lock。不能用「再拿一次鎖」來檢查，因為池會把同一條連線借出去，而 session advisory lock 在同一個 session 裡可以重入。
  - fn 收到的 conn 就是持鎖的連線：在 fn 裡用 conn 查 `pg_locks WHERE pid = pg_backend_pid()`，看得到這把鎖。
  - 等鎖時 ctx 逾時，回傳的錯誤包住 `context.DeadlineExceeded`，fn 不會執行。
  - 測試失敗時不能卡住：卡住鎖的 goroutine 要在 `t.Cleanup` 裡放開。
- `work`：fake `VideoHost` 的 `SetPublic` 可以被卡住。A 對公開的作品執行 `SyncVisibility`，卡在 `SetPublic(true)`；這時把作品下架，再跑 B。確認放開 A 之前 B 沒有呼叫 `SetPublic`；放開之後，最後一次呼叫是 `SetPublic(false)`。
- `work`：連線池只剩一條連線（`SetMaxOpenConns(1)`）時，`SyncVisibility` 也做得完；查詢改用 `s.store` 時這個測試會逾時。
- 審查時把 `WithLock` 換成直接呼叫 fn，上面兩個依序執行的測試要失敗。

## 文件

- `docs/tech-stack.md` 開發順序的 #11e 標成已完成。
- `CLAUDE.md`「交易裡不呼叫外部服務」加一句：同一個資源的外部呼叫需要依序執行時（例如讀狀態再寫到外部），用 `platform/db` 的 `WithLock(ctx, key, fn)` 拿 advisory lock，不要開交易鎖資料列；`fn` 裡的查詢用它傳入的 `conn`，不要用 `s.store`，否則連線池用完時會卡死。

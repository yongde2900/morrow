# 影片公開狀態的對齊不並行 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 同一支作品的 `work_sync_visibility` 工作一次只跑一個，避免較慢的 `SetPublic` 蓋掉較新的結果。

**Architecture:** `platform/db` 新增 `WithLock`：在一條從連線池借來的專用連線上拿 Postgres session advisory lock，把這條連線交給 fn 查詢，fn 結束後解鎖。`work.SyncVisibility` 把「讀作品狀態 + `SetPublic`」包進 `WithLock`，key 是 `work_sync_visibility:<作品 id>`。

**Tech Stack:** Go、pgx v5（`pgxpool`）、bun、River、Postgres 18。

設計文件：`docs/superpowers/specs/2026-12-30-sync-serial-design.md`。

## Global Constraints

- 只改 server，不改 `api/openapi.yaml`。
- fn 不在交易裡；鎖只用 session advisory lock，不開交易鎖資料列。
- fn 的查詢走持鎖的連線（`conn bun.IDB`），每次 WithLock 只占一條連線。
- 解鎖用 `context.WithoutCancel(ctx)`（加 5 秒逾時）；解鎖或加鎖失敗時關掉底層的 pgx 連線（不只回傳 `driver.ErrBadConn`），不讓鎖跟著連線回到池裡。
- 需要資料庫的測試用 `dbtest.New(t)`。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。
- 程式碼註解用繁體中文，風格跟周圍一致。
- 完成前：`make db-up`，再跑 `make check-gen` 和 `make test`。

---

### Task 1: `platform/db` 的 `WithLock`

第一版已經 commit（`2640da8`：fn 的查詢另外向連線池借連線）。審查發現兩個問題，設計已經改了，這個任務要把第一版改成下面的樣子：

1. fn 另外借連線時，連線池用完會讓拿到鎖的工作全部卡到逾時。所以 fn 改成收到持鎖的連線 `conn bun.IDB`，查詢都用它。
2. 「再拿一次鎖」檢查不出鎖跟著連線回到池裡，因為池會把同一條連線借出去，而 session advisory lock 可以重入。所以改成直接查 `pg_locks`。此外，測試失敗時卡住鎖的 goroutine 要在 `t.Cleanup` 裡放開，不然 dbtest 關閉連線池時會卡住。

**Files:**
- Modify: `server/internal/platform/db/db.go`
- Modify: `server/internal/platform/db/lock_test.go`

**Interfaces:**
- Produces: `func (d *DB) WithLock(ctx context.Context, key string, fn func(ctx context.Context, conn bun.IDB) error) error`。同一個 key 的呼叫依序執行；fn 的查詢要用 `conn`（持鎖的那條連線）。回傳 fn 的錯誤（原樣，不包裝），或加鎖失敗的錯誤（包住 ctx 的錯誤，等鎖逾時時 `errors.Is(err, context.DeadlineExceeded)` 成立）。

- [ ] **Step 1: 把測試改成新的簽名和檢查方式（先失敗）**

`server/internal/platform/db/lock_test.go` 整個換成：

```go
package db_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
)

// holdLock 在背景拿 key 的鎖並卡住，回傳放開鎖的函式（可以重複呼叫）和 WithLock 回傳的錯誤。
// 測試提早失敗時由 t.Cleanup 放開（在 dbtest 關閉連線池之前執行），才不會卡住。
func holdLock(t *testing.T, d *db.DB, key string) (release func(), done <-chan error) {
	t.Helper()
	entered, unblock, errc := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	release = sync.OnceFunc(func() { close(unblock) })
	t.Cleanup(release)
	go func() {
		errc <- d.WithLock(context.Background(), key, func(context.Context, bun.IDB) error {
			close(entered)
			<-unblock
			return nil
		})
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("holder did not get the lock")
	}
	return release, errc
}

// lockWithin 在 timeout 內拿 key 的鎖，回傳 WithLock 的錯誤。
func lockWithin(d *db.DB, key string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return d.WithLock(ctx, key, func(context.Context, bun.IDB) error { return nil })
}

// assertNoAdvisoryLocks 確認這個資料庫裡沒有任何 session 持有 advisory lock。
// 不用「再拿一次鎖」檢查：池會把同一條連線借出去，而 session advisory lock 在同一個 session 裡可以重入。
func assertNoAdvisoryLocks(t *testing.T, d *db.DB) {
	t.Helper()
	var n int
	err := d.Bun().QueryRowContext(context.Background(),
		`SELECT count(*) FROM pg_locks WHERE locktype = 'advisory'
		 AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("advisory locks held after WithLock returned = %d, want 0", n)
	}
}

func TestWithLockSerializesSameKey(t *testing.T) {
	d := dbtest.New(t)
	release, holderDone := holdLock(t, d, "k")

	started := make(chan struct{})
	waiterDone := make(chan error, 1)
	go func() {
		waiterDone <- d.WithLock(context.Background(), "k", func(context.Context, bun.IDB) error {
			close(started)
			return nil
		})
	}()
	select {
	case <-started:
		t.Fatal("second WithLock ran while the first held the lock")
	case <-time.After(200 * time.Millisecond):
	}

	release()
	if err := <-holderDone; err != nil {
		t.Fatalf("holder WithLock() error = %v", err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("second WithLock did not run after the first released")
	}
	if err := <-waiterDone; err != nil {
		t.Fatalf("waiter WithLock() error = %v", err)
	}
	assertNoAdvisoryLocks(t, d)
}

func TestWithLockDifferentKeysDoNotBlock(t *testing.T) {
	d := dbtest.New(t)
	release, done := holdLock(t, d, "a")
	defer func() { release(); <-done }()

	if err := lockWithin(d, "b", 2*time.Second); err != nil {
		t.Fatalf("WithLock(b) error = %v", err)
	}
}

func TestWithLockPassesLockConnection(t *testing.T) {
	d := dbtest.New(t)
	err := d.WithLock(context.Background(), "k", func(ctx context.Context, conn bun.IDB) error {
		var n int
		if err := conn.QueryRowContext(ctx,
			"SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND pid = pg_backend_pid()").Scan(&n); err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("advisory locks held by conn = %d, want 1", n)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WithLock() error = %v", err)
	}
}

func TestWithLockReleasesAfterError(t *testing.T) {
	d := dbtest.New(t)
	err := d.WithLock(context.Background(), "k", func(context.Context, bun.IDB) error { return errBoom })
	if !errors.Is(err, errBoom) {
		t.Fatalf("WithLock() error = %v, want errBoom", err)
	}
	assertNoAdvisoryLocks(t, d)
}

func TestWithLockReleasesAfterContextCanceled(t *testing.T) {
	d := dbtest.New(t)
	ctx, cancel := context.WithCancel(context.Background())
	err := d.WithLock(ctx, "k", func(ctx context.Context, _ bun.IDB) error {
		cancel()
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("WithLock() error = %v, want context.Canceled", err)
	}
	assertNoAdvisoryLocks(t, d)
}

func TestWithLockContextDoneWhileWaiting(t *testing.T) {
	d := dbtest.New(t)
	release, done := holdLock(t, d, "k")
	defer func() { release(); <-done }()

	ran := false
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err := d.WithLock(ctx, "k", func(context.Context, bun.IDB) error {
		ran = true
		return nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("WithLock() error = %v, want context.DeadlineExceeded", err)
	}
	if ran {
		t.Fatal("fn ran without the lock")
	}
}
```

- [ ] **Step 2: 跑測試確認失敗**

```bash
cd server && go test ./internal/platform/db/ -run TestWithLock -count=1
```

Expected: 編譯失敗，fn 的型別不符（`func(context.Context, bun.IDB) error` 不能當 `func(context.Context) error` 用）。

- [ ] **Step 3: 實作**

`server/internal/platform/db/db.go`：把第一版的 `WithLock` 和 `closeConn` 換成下面的程式碼（`unlockTimeout` 保留）。import 拿掉 `"github.com/jackc/pgx/v5"`，加上 `"database/sql/driver"` 和 `"github.com/jackc/pgx/v5/stdlib"`（已經 import 了就略過）。

```go
// WithLock 在一條專用連線上拿 key 的 session advisory lock，執行 fn，結束後解鎖並歸還連線。
// fn 收到持鎖的連線 conn，查詢都要用它：另外向連線池借連線時，池用完會讓拿到鎖的呼叫全部等不到連線。
// fn 不在交易裡，可以呼叫外部服務。同一個 key 的 WithLock 依序執行；不同的 key 雜湊後相同時也會依序執行，只是比較慢。
// 等鎖時 ctx 結束就回傳包住 ctx 錯誤的錯誤，fn 不會執行。
func (d *DB) WithLock(ctx context.Context, key string, fn func(ctx context.Context, conn bun.IDB) error) error {
	conn, err := d.bun.Conn(ctx)
	if err != nil {
		return fmt.Errorf("db: acquire lock connection: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock(hashtextextended(?, 0))", key); err != nil {
		// 加鎖可能在逾時的同時成功；丟掉連線讓 Postgres 放掉可能拿到的鎖。
		discard(conn)
		return fmt.Errorf("db: lock %q: %w", key, err)
	}
	defer func() {
		// ctx 結束了也要解鎖；解鎖失敗就丟掉連線，不讓鎖跟著連線回到池裡。
		uctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), unlockTimeout)
		defer cancel()
		if _, err := conn.ExecContext(uctx, "SELECT pg_advisory_unlock(hashtextextended(?, 0))", key); err != nil {
			discard(conn)
		}
	}()
	return fn(ctx, conn)
}

// discard 關掉 conn 底層的 pgx 連線，連線斷開後 Postgres 會放掉它持有的鎖。
// database/sql 收到 driver.ErrBadConn 時只會把連線還給 pgxpool、不會關掉，所以要先關掉 *pgx.Conn；pgxpool 會丟掉已關閉的連線。
func discard(conn bun.Conn) {
	_ = conn.Raw(func(dc any) error {
		if c, ok := dc.(*stdlib.Conn); ok {
			ctx, cancel := context.WithTimeout(context.Background(), unlockTimeout)
			defer cancel()
			_ = c.Conn().Close(ctx)
		}
		return driver.ErrBadConn
	})
}
```

如果 `TestWithLockContextDoneWhileWaiting` 因為回傳的錯誤沒有包住 `context.DeadlineExceeded` 而失敗：在加鎖失敗時，如果 `ctx.Err() != nil`，就回傳 `fmt.Errorf("db: lock %q: %w", key, ctx.Err())`，否則回傳原本的錯誤；不要改測試的期望。

- [ ] **Step 4: 跑測試確認通過**

```bash
cd server && go test ./internal/platform/db/ ./internal/importrules/ -count=1 -race
```

Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add server/internal/platform/db/db.go server/internal/platform/db/lock_test.go
git commit -m "Run WithLock's fn on the lock connection and check released locks in pg_locks"
```

---

### Task 2: `work.SyncVisibility` 在鎖裡對齊，更新文件

**Files:**
- Modify: `server/internal/domain/work/service_hide.go:57-68`
- Modify: `server/internal/domain/work/fake_test.go`（`fakeVideo` 加 `onSetPublic`）
- Modify: `server/internal/domain/work/service_hide_test.go`（新增測試）
- Modify: `docs/tech-stack.md`（#11e 狀態）
- Modify: `CLAUDE.md`（「交易裡不呼叫外部服務」）

**Interfaces:**
- Consumes: Task 1 的 `func (d *DB) WithLock(ctx context.Context, key string, fn func(ctx context.Context, conn bun.IDB) error) error`。fn 的查詢要用 `conn`，不要用 `s.store`。
- Produces: `SyncVisibility(ctx, workID) error` 的簽名不變；同一個 workID 的呼叫依序執行。

- [ ] **Step 1: fake 加上卡住 `SetPublic` 的 hook**

`server/internal/domain/work/fake_test.go`：`fakeVideo` 的 `onCreate` 欄位下面加：

```go
	// onSetPublic 在 SetPublic 記錄呼叫之後、回傳之前呼叫（不持有 mu），模擬很慢的請求。
	onSetPublic func()
```

`SetPublic` 改成：

```go
func (f *fakeVideo) SetPublic(_ context.Context, videoID string, public bool) error {
	f.mu.Lock()
	f.setPublic = append(f.setPublic, setPublicCall{videoID, public})
	err, onSetPublic := f.setPublicErr, f.onSetPublic
	f.mu.Unlock()
	if onSetPublic != nil {
		onSetPublic()
	}
	return err
}
```

並加一個並行時讀呼叫紀錄的方法：

```go
// setPublicCalls 回傳目前為止 SetPublic 的呼叫；並行的測試用它讀，不直接讀 setPublic。
func (f *fakeVideo) setPublicCalls() []setPublicCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]setPublicCall(nil), f.setPublic...)
}
```

- [ ] **Step 2: 寫失敗的測試**

`server/internal/domain/work/service_hide_test.go` 的 import 加上 `"time"`（已有就略過），在 `TestSyncVisibility` 後面加：

```go
// 兩個對齊同時跑時，後到的要等前一個的 SetPublic 完成才讀狀態，最後一次 SetPublic 才會是最新的狀態。
func TestSyncVisibilitySerializesPerWork(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	id := insertWithStatus(t, d, newDesigner(t, d), "published")
	var videoID string
	if err := d.Bun().QueryRowContext(ctx, "SELECT video_id FROM works WHERE id = ?", id).Scan(&videoID); err != nil {
		t.Fatal(err)
	}

	entered, release := make(chan struct{}), make(chan struct{})
	first := true
	fake.onSetPublic = func() {
		// 只卡住第一次呼叫。first 在 close(entered) 之前寫入，之後的呼叫都發生在那之後，不需要另外同步。
		if first {
			first = false
			close(entered)
			<-release
		}
	}

	aDone := make(chan error, 1)
	go func() { aDone <- s.SyncVisibility(ctx, id) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first SyncVisibility did not call SetPublic")
	}

	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET owner_hidden_at = now() WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	bDone := make(chan error, 1)
	go func() { bDone <- s.SyncVisibility(ctx, id) }()

	time.Sleep(200 * time.Millisecond)
	if calls := fake.setPublicCalls(); len(calls) != 1 {
		t.Fatalf("SetPublic calls while the first is in flight = %+v, want only the first", calls)
	}

	close(release)
	for _, done := range []chan error{aDone, bDone} {
		if err := <-done; err != nil {
			t.Fatalf("SyncVisibility() error = %v", err)
		}
	}
	want := []setPublicCall{{videoID, true}, {videoID, false}}
	if calls := fake.setPublicCalls(); len(calls) != 2 || calls[0] != want[0] || calls[1] != want[1] {
		t.Fatalf("SetPublic calls = %+v, want %+v", calls, want)
	}
}
```

- [ ] **Step 3: 跑測試確認失敗**

```bash
cd server && go test ./internal/domain/work/ -run TestSyncVisibilitySerializesPerWork -count=1
```

Expected: FAIL，`SetPublic calls while the first is in flight = [{… true} {… false}], want only the first`。

- [ ] **Step 4: 實作**

`server/internal/domain/work/service_hide.go` 的 `SyncVisibility` 換成：

```go
// SyncVisibility 讓影片服務的公開狀態符合作品目前的狀態：顧客看得到（Work.Public）時公開，其他都需要簽章。
// 讀作品目前的狀態，重複執行、順序顛倒都安全；給 SyncVisibilityArgs 的工作用。作品不存在時回傳 ErrWorkNotFound。
// 同一支作品的對齊在 advisory lock 裡依序執行：後到的等前一個的 SetPublic 完成才讀狀態，較慢的請求不會蓋掉較新的結果。
// 查詢用持鎖的連線 conn，每個對齊只占一條連線。
func (s *Service) SyncVisibility(ctx context.Context, workID uuid.UUID) error {
	return s.db.WithLock(ctx, "work_sync_visibility:"+workID.String(), func(ctx context.Context, conn bun.IDB) error {
		w, err := (&store{db: conn}).workByID(ctx, workID)
		if err != nil {
			return err
		}
		if w == nil {
			return ErrWorkNotFound
		}
		return s.video.SetPublic(ctx, w.VideoID, w.Public())
	})
}
```

- [ ] **Step 5: 跑測試確認通過**

```bash
cd server && go test ./internal/domain/work/ ./internal/worker/ ./internal/flow/... -count=1 -race
```

Expected: PASS（包含原本的 `TestSyncVisibility` 和 worker 的 `ErrWorkNotFound` 處理）。

- [ ] **Step 6: 更新文件**

`docs/tech-stack.md` 開發順序表 #11e 那一列，最後一欄（狀態）從空白改成 `已完成`：

```
| 11e | 影片公開狀態的對齊不並行：…（2026-12-29 定期審查提出） | 8 | 已完成 |
```

（只改最後一欄，功能描述原文保留。）

`CLAUDE.md`「**交易裡不呼叫外部服務**」那一項的最後加一句：

```
同一個資源的外部呼叫需要依序執行時（例如讀狀態再寫到外部服務），用 `platform/db` 的 `WithLock(ctx, key, fn)` 拿 advisory lock，不要開交易鎖資料列。
```

- [ ] **Step 7: Commit**

```bash
git add server/internal/domain/work/ docs/tech-stack.md CLAUDE.md
git commit -m "Serialize SyncVisibility per work with an advisory lock"
```

---

## 審查後補的內容

- Task 1：加鎖失敗時，`ctx.Err() != nil` 就包住 `ctx.Err()`；註解補上 `discard` 的限制和同 key 巢狀呼叫會卡住（`35b484d`、`e643c10`）。
- Task 2：新增 `TestSyncVisibilityUsesLockConnection`（只剩一條連線也做得完）；`CLAUDE.md` 那句補上「`fn` 裡的查詢用它傳入的 `conn`，不要用 `s.store`」（`c38d8f4`）。

## 完成前

```bash
make db-up
make check-gen
make test
```

兩個都要通過。

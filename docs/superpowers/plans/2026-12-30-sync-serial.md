# 影片公開狀態的對齊不並行 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 同一支作品的 `work_sync_visibility` 工作一次只跑一個，避免較慢的 `SetPublic` 蓋掉較新的結果。

**Architecture:** `platform/db` 新增 `WithLock`：在一條從 pgx 連線池借來的專用連線上拿 Postgres session advisory lock，執行 fn 後解鎖。`work.SyncVisibility` 把「讀作品狀態 + `SetPublic`」包進 `WithLock`，key 是 `work_sync_visibility:<作品 id>`。

**Tech Stack:** Go、pgx v5（`pgxpool`）、bun、River、Postgres 18。

設計文件：`docs/superpowers/specs/2026-12-30-sync-serial-design.md`。

## Global Constraints

- 只改 server，不改 `api/openapi.yaml`。
- fn 不在交易裡；鎖只用 session advisory lock，不開交易鎖資料列。
- 解鎖用 `context.WithoutCancel(ctx)`（加 5 秒逾時）；解鎖或加鎖失敗時關掉那條連線，不讓鎖跟著連線回到池裡。
- 需要資料庫的測試用 `dbtest.New(t)`。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。
- 程式碼註解用繁體中文，風格跟周圍一致。
- 完成前：`make db-up`，再跑 `make check-gen` 和 `make test`。

---

### Task 1: `platform/db` 的 `WithLock`

**Files:**
- Modify: `server/internal/platform/db/db.go`
- Create: `server/internal/platform/db/lock_test.go`

**Interfaces:**
- Produces: `func (d *DB) WithLock(ctx context.Context, key string, fn func(ctx context.Context) error) error`。同一個 key 的呼叫依序執行；回傳 fn 的錯誤（原樣，不包裝），或加鎖失敗的錯誤（包住 ctx 的錯誤，`errors.Is(err, context.DeadlineExceeded)` 成立）。

- [ ] **Step 1: 寫失敗的測試**

`server/internal/platform/db/lock_test.go`（`errBoom` 已定義在同 package 的 `tx_test.go`）：

```go
package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
)

// holdLock 在背景拿 key 的鎖並卡住，回傳放開鎖的函式和 WithLock 回傳的錯誤。
func holdLock(t *testing.T, d *db.DB, key string) (release func(), done <-chan error) {
	t.Helper()
	entered, unblock, errc := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		errc <- d.WithLock(context.Background(), key, func(context.Context) error {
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
	return func() { close(unblock) }, errc
}

// lockWithin 在 timeout 內拿 key 的鎖，回傳 WithLock 的錯誤。
func lockWithin(d *db.DB, key string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return d.WithLock(ctx, key, func(context.Context) error { return nil })
}

func TestWithLockSerializesSameKey(t *testing.T) {
	d := dbtest.New(t)
	release, holderDone := holdLock(t, d, "k")

	started := make(chan struct{})
	waiterDone := make(chan error, 1)
	go func() {
		waiterDone <- d.WithLock(context.Background(), "k", func(context.Context) error {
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
}

func TestWithLockDifferentKeysDoNotBlock(t *testing.T) {
	d := dbtest.New(t)
	release, done := holdLock(t, d, "a")
	defer func() { release(); <-done }()

	if err := lockWithin(d, "b", 2*time.Second); err != nil {
		t.Fatalf("WithLock(b) error = %v", err)
	}
}

func TestWithLockReleasesAfterError(t *testing.T) {
	d := dbtest.New(t)
	err := d.WithLock(context.Background(), "k", func(context.Context) error { return errBoom })
	if !errors.Is(err, errBoom) {
		t.Fatalf("WithLock() error = %v, want errBoom", err)
	}
	if err := lockWithin(d, "k", 2*time.Second); err != nil {
		t.Fatalf("WithLock() after error = %v", err)
	}
}

func TestWithLockReleasesAfterContextCanceled(t *testing.T) {
	d := dbtest.New(t)
	ctx, cancel := context.WithCancel(context.Background())
	err := d.WithLock(ctx, "k", func(ctx context.Context) error {
		cancel()
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("WithLock() error = %v, want context.Canceled", err)
	}
	if err := lockWithin(d, "k", 2*time.Second); err != nil {
		t.Fatalf("WithLock() after cancel = %v", err)
	}
}

func TestWithLockContextDoneWhileWaiting(t *testing.T) {
	d := dbtest.New(t)
	release, done := holdLock(t, d, "k")
	defer func() { release(); <-done }()

	ran := false
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	err := d.WithLock(ctx, "k", func(context.Context) error {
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
make db-up
cd server && go test ./internal/platform/db/ -run TestWithLock -count=1
```

Expected: 編譯失敗，`d.WithLock undefined`。

- [ ] **Step 3: 實作**

`server/internal/platform/db/db.go`：import 加上 `"time"`，檔案最後加上：

```go
// unlockTimeout 是解鎖最多等多久；超過就關掉連線，由 Postgres 放掉鎖。
const unlockTimeout = 5 * time.Second

// WithLock 在一條專用連線上拿 key 的 session advisory lock，執行 fn，結束後解鎖並歸還連線。
// fn 不在交易裡，可以呼叫外部服務；fn 的查詢照常走連線池，這條連線只負責持有鎖。
// 同一個 key 的 WithLock 依序執行；不同的 key 雜湊後相同時也會依序執行，只是比較慢。
// 等鎖時 ctx 結束就回傳包住 ctx 錯誤的錯誤，fn 不會執行。
func (d *DB) WithLock(ctx context.Context, key string, fn func(ctx context.Context) error) error {
	conn, err := d.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("db: acquire lock connection: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(hashtextextended($1, 0))", key); err != nil {
		// 加鎖可能在逾時的同時成功；關掉連線讓 Postgres 放掉可能拿到的鎖。
		closeConn(ctx, conn.Conn())
		return fmt.Errorf("db: lock %q: %w", key, err)
	}
	defer func() {
		// ctx 結束了也要解鎖；解鎖失敗就關掉連線，不讓鎖跟著連線回到池裡（pgxpool 會丟掉關閉的連線）。
		uctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), unlockTimeout)
		defer cancel()
		if _, err := conn.Exec(uctx, "SELECT pg_advisory_unlock(hashtextextended($1, 0))", key); err != nil {
			closeConn(ctx, conn.Conn())
		}
	}()
	return fn(ctx)
}

func closeConn(ctx context.Context, c *pgx.Conn) {
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), unlockTimeout)
	defer cancel()
	_ = c.Close(cctx)
}
```

import 加上 `"github.com/jackc/pgx/v5"`（`pgx.Conn` 的型別）。

如果 `TestWithLockContextDoneWhileWaiting` 因為 pgx 回傳的錯誤沒有包住 `context.DeadlineExceeded` 而失敗：在加鎖失敗時改成 `if ctxErr := ctx.Err(); ctxErr != nil { return fmt.Errorf("db: lock %q: %w", key, ctxErr) }`，再回傳原本的錯誤；不要改測試的期望。

- [ ] **Step 4: 跑測試確認通過**

```bash
cd server && go test ./internal/platform/db/ -count=1 -race
```

Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add server/internal/platform/db/db.go server/internal/platform/db/lock_test.go
git commit -m "Add db.WithLock to run code under a session advisory lock"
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
- Consumes: Task 1 的 `func (d *DB) WithLock(ctx context.Context, key string, fn func(ctx context.Context) error) error`。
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
func (s *Service) SyncVisibility(ctx context.Context, workID uuid.UUID) error {
	return s.db.WithLock(ctx, "work_sync_visibility:"+workID.String(), func(ctx context.Context) error {
		w, err := s.store.workByID(ctx, workID)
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

## 完成前

```bash
make db-up
make check-gen
make test
```

兩個都要通過。

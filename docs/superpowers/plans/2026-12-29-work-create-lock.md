# 建立作品時鎖住帳號 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `work.Create` 在交易裡鎖住帳號、重新確認設計師可以操作，消除和帳號刪除之間的競態；鎖的順序收進 `designer`。

**Architecture:** `designer` 新增內部 `lockAccount`（先 `auth.LockDeletionState` 再自己的 advisory lock）和公開的 `LockActiveDesigner(ctx, tx, userID)`；`Approve` 改用 `lockAccount`；`work.Create` 交易的第一步呼叫 `LockActiveDesigner`。交易失敗時不刪上傳（維持原決定）。

**Tech Stack:** Go、bun、Postgres（`dbtest.New`）。

設計：`docs/superpowers/specs/2026-12-29-work-create-lock-design.md`。

## Global Constraints

- 只改 server；不改 `api/openapi.yaml`。
- 依 `CLAUDE.md`：交易明確傳遞；收 `tx bun.Tx` 的公開方法自己不開交易；`fn` 裡不用 `s.store` 查詢，用 `s.store.withTx(tx)`。
- 交易裡不呼叫外部服務：`CreateUpload` 留在交易外。
- 交易失敗時不刪上傳（使用者決定，2026-12-29）。
- `LockActiveDesigner` 的錯誤：不是設計師、被隱藏或帳號刪除中 → `ErrNotDesigner`；使用者不存在 → `auth.ErrUnauthenticated`。
- 測試用真的 Postgres（`dbtest.New`），直接用 SQL 準備資料，沿用各 package 既有的 helper。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。
- 完成前 `make db-up`，再跑 `make check-gen` 和 `make test`。

---

### Task 1: designer 的 `lockAccount` 和 `LockActiveDesigner`

**Files:**
- Modify: `server/internal/domain/designer/service.go`（`Approve` 約 105-117 行；`ActiveDesigner` 約 197 行之後新增方法和 helper）
- Modify: `server/internal/domain/auth/service_deletion.go:106-109`（`LockDeletionState` 註解）
- Test: `server/internal/domain/designer/service_test.go`

**Interfaces:**
- Consumes: `auth.Service.LockDeletionState(ctx, tx, userID) (bool, error)`、`txStore.lockUser`、`store.findVisibleDesigner`（`withTx(tx)` 之後跑在交易裡）。
- Produces: `func (s *Service) LockActiveDesigner(ctx context.Context, tx bun.Tx, userID uuid.UUID) (*Designer, error)`（Task 2 使用）。

- [ ] **Step 1: 寫失敗的測試**

加到 `server/internal/domain/designer/service_test.go` 尾端（`time` 要加進 import）：

```go
// lockActive 在自己的交易裡呼叫 LockActiveDesigner。
func lockActive(s *Service, userID uuid.UUID) (*Designer, error) {
	var d *Designer
	err := s.db.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		var err error
		d, err = s.LockActiveDesigner(ctx, tx, userID)
		return err
	})
	return d, err
}

func TestLockActiveDesigner(t *testing.T) {
	s, userID := newDesigner(t)

	d, err := lockActive(s, userID)
	if err != nil {
		t.Fatalf("LockActiveDesigner() error = %v", err)
	}
	if d.UserID != userID || d.DisplayName != "Amy" {
		t.Errorf("LockActiveDesigner() = %+v", d)
	}
}

func TestLockActiveDesignerRejects(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		setup func(t *testing.T, s *Service) uuid.UUID
		want  error
	}{
		"not a designer": {func(t *testing.T, s *Service) uuid.UUID { return createUser(t, s.db) }, ErrNotDesigner},
		"hidden": {func(t *testing.T, s *Service) uuid.UUID {
			userID := createUser(t, s.db)
			makeDesigner(t, s.db, userID)
			if _, err := s.db.Bun().ExecContext(ctx, "UPDATE designers SET hidden_at = now() WHERE user_id = ?", userID); err != nil {
				t.Fatal(err)
			}
			return userID
		}, ErrNotDesigner},
		// 只設帳號狀態、designers 沒隱藏：確認是看 auth 的刪除狀態，不只看 hidden_at。
		"pending deletion": {func(t *testing.T, s *Service) uuid.UUID {
			userID := createUser(t, s.db)
			makeDesigner(t, s.db, userID)
			if _, err := s.db.Bun().ExecContext(ctx,
				"UPDATE users SET deletion_requested_at = now(), deletion_scheduled_at = now() + interval '14 days' WHERE id = ?", userID); err != nil {
				t.Fatal(err)
			}
			return userID
		}, ErrNotDesigner},
		"no such user": {func(*testing.T, *Service) uuid.UUID { return uuid.Must(uuid.NewV7()) }, auth.ErrUnauthenticated},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := newTestService(t)
			if _, err := lockActive(s, c.setup(t, s)); !errors.Is(err, c.want) {
				t.Fatalf("error = %v, want %v", err, c.want)
			}
		})
	}
}

// 帳號刪除流程鎖住 users 那一列時，LockActiveDesigner 要等它結束。
func TestLockActiveDesignerWaitsForAccountLock(t *testing.T) {
	s, userID := newDesigner(t)
	ctx := context.Background()
	tx, err := s.db.Bun().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback() //nolint:errcheck
	if _, err := tx.ExecContext(ctx, "SELECT 1 FROM users WHERE id = ? FOR UPDATE", userID); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := lockActive(s, userID)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("LockActiveDesigner returned while the account was locked (error = %v)", err)
	case <-time.After(200 * time.Millisecond):
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("LockActiveDesigner() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("LockActiveDesigner did not return after the account lock was released")
	}
}
```

- [ ] **Step 2: 跑測試確認失敗**

Run: `cd server && go test ./internal/domain/designer/ -run 'TestLockActiveDesigner' -count=1`
Expected: 編譯失敗，`s.LockActiveDesigner undefined`。

- [ ] **Step 3: 實作**

`server/internal/domain/designer/service.go`，`Approve` 裡把：

```go
		// 和帳號刪除、取消刪除依序執行；要在 lockUser 之前，鎖的順序才和刪除流程一致。
		pendingDeletion, err := s.auth.LockDeletionState(ctx, tx, found.UserID)
		if err != nil {
			return err
		}
		// 和同一個人的 Apply 依序執行。
		if err := st.lockUser(ctx, found.UserID); err != nil {
			return err
		}
```

換成：

```go
		pendingDeletion, err := s.lockAccount(ctx, tx, found.UserID)
		if err != nil {
			return err
		}
```

在 `ActiveDesigner` 之後加上：

```go
// LockActiveDesigner 在 tx 裡鎖住帳號直到交易結束，回傳可以操作的設計師；
// 不是設計師、被隱藏或帳號刪除中時回傳 ErrNotDesigner，使用者不存在時回傳 auth.ErrUnauthenticated。
// 給其他領域在交易裡寫入設計師的資料前使用，寫入期間帳號不會進入刪除中。
func (s *Service) LockActiveDesigner(ctx context.Context, tx bun.Tx, userID uuid.UUID) (*Designer, error) {
	pendingDeletion, err := s.lockAccount(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	if pendingDeletion {
		return nil, ErrNotDesigner
	}
	d, err := s.store.withTx(tx).findVisibleDesigner(ctx, userID)
	if errors.Is(err, ErrDesignerNotFound) {
		return nil, ErrNotDesigner
	}
	return d, err
}

// lockAccount 在 tx 裡依序取得帳號的鎖，回傳帳號是不是刪除中。
// 先鎖 auth 的使用者列（和帳號刪除、取消刪除依序執行），再取 designer 自己的鎖（和同一個人的 Apply 依序執行）；
// 順序和刪除流程一致才不會死鎖，所以要同時取兩個鎖的地方都透過這裡。
func (s *Service) lockAccount(ctx context.Context, tx bun.Tx, userID uuid.UUID) (pendingDeletion bool, err error) {
	pendingDeletion, err = s.auth.LockDeletionState(ctx, tx, userID)
	if err != nil {
		return false, err
	}
	return pendingDeletion, s.store.withTx(tx).lockUser(ctx, userID)
}
```

`server/internal/domain/auth/service_deletion.go` 的 `LockDeletionState` 註解，在「鎖的順序和刪除流程一致：要先呼叫它，才能取得呼叫方自己的鎖。」之後加一行：

```go
// 寫入設計師的資料前，優先用 designer.LockActiveDesigner，它已經處理好順序。
```

- [ ] **Step 4: 跑測試確認通過**

Run: `cd server && go test ./internal/domain/designer/ ./internal/domain/auth/ -count=1`
Expected: `ok`（含既有的 `Approve` 測試）。

- [ ] **Step 5: Commit**

```bash
git add server/internal/domain/designer/service.go server/internal/domain/designer/service_test.go server/internal/domain/auth/service_deletion.go
git commit -m "Add designer.LockActiveDesigner and keep the account lock order in designer"
```

---

### Task 2: `work.Create` 在交易裡鎖住帳號

**Files:**
- Modify: `server/internal/domain/work/service.go`（`Create` 約 51-118 行）
- Modify: `server/internal/domain/work/fake_test.go`（`fakeVideo`）
- Test: `server/internal/domain/work/service_test.go`
- Modify: `CLAUDE.md`（「交易」一段的公開方法列舉）

**Interfaces:**
- Consumes: `designer.Service.LockActiveDesigner(ctx, tx, userID) (*designer.Designer, error)`（Task 1）。
- Produces: 無新介面。

- [ ] **Step 1: 給 fake 加 hook**

`server/internal/domain/work/fake_test.go`，`fakeVideo` 加欄位（放在 `statuses` 下面）：

```go
	// onCreate 在 CreateUpload 成功回傳前呼叫，模擬交易外檢查之後、交易開始之前發生的事。
	onCreate func()
```

`CreateUpload` 改成在解鎖之後呼叫 hook：

```go
func (f *fakeVideo) CreateUpload(_ context.Context, sizeBytes int64, maxDuration time.Duration) (string, string, error) {
	f.mu.Lock()
	f.created = append(f.created, createCall{sizeBytes, maxDuration})
	if f.createErr != nil {
		f.mu.Unlock()
		return "", "", f.createErr
	}
	f.nextID++
	id := fmt.Sprintf("video-%d", f.nextID)
	onCreate := f.onCreate
	f.mu.Unlock()
	if onCreate != nil {
		onCreate()
	}
	return id, "https://upload.example.com/" + id, nil
}
```

- [ ] **Step 2: 寫失敗的測試**

加到 `server/internal/domain/work/service_test.go`，放在 `TestCreateHiddenDesigner` 之後：

```go
// 交易外的檢查通過之後，帳號才申請刪除：交易裡要再擋下。
func TestCreateAccountDeletionAfterCheck(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	designerID := newDesigner(t, d)
	fake.onCreate = func() {
		for _, q := range []string{
			"UPDATE users SET deletion_requested_at = now(), deletion_scheduled_at = now() + interval '14 days' WHERE id = ?",
			"UPDATE designers SET hidden_at = now() WHERE user_id = ?",
		} {
			if _, err := d.Bun().ExecContext(ctx, q, designerID); err != nil {
				t.Error(err)
			}
		}
	}

	_, _, err := s.Create(ctx, designerID, validCreate())
	if !errors.Is(err, designer.ErrNotDesigner) {
		t.Fatalf("error = %v, want ErrNotDesigner", err)
	}
	if n := countRows(t, d, "SELECT count(*) FROM works WHERE designer_id = ?", designerID); n != 0 {
		t.Errorf("works = %d, want 0", n)
	}
}

// 交易外的檢查通過之後，帳號到期被刪除：交易裡回 ErrUnauthenticated，不是外鍵錯誤。
func TestCreateAccountPurgedAfterCheck(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	designerID := newDesigner(t, d)
	fake.onCreate = func() {
		for _, q := range []string{
			"DELETE FROM designers WHERE user_id = ?",
			"DELETE FROM designer_applications WHERE user_id = ?",
			"DELETE FROM users WHERE id = ?",
		} {
			if _, err := d.Bun().ExecContext(ctx, q, designerID); err != nil {
				t.Error(err)
			}
		}
	}

	_, _, err := s.Create(ctx, designerID, validCreate())
	if !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("error = %v, want ErrUnauthenticated", err)
	}
	if n := countRows(t, d, "SELECT count(*) FROM works WHERE designer_id = ?", designerID); n != 0 {
		t.Errorf("works = %d, want 0", n)
	}
}
```

- [ ] **Step 3: 跑測試確認失敗**

Run: `cd server && go test ./internal/domain/work/ -run 'TestCreateAccount' -count=1`
Expected: FAIL。`TestCreateAccountDeletionAfterCheck` 的 error 是 nil（作品寫入了）；`TestCreateAccountPurgedAfterCheck` 的 error 是外鍵錯誤而不是 `ErrUnauthenticated`。

- [ ] **Step 4: 實作**

`server/internal/domain/work/service.go` 的 `Create`：

交易的第一步加上鎖定，並用鎖定時讀到的設計師組 `Detail`。把：

```go
	var detail *Detail
	err = s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		tags, err := st.ensureTags(ctx, tagNames)
```

換成：

```go
	var detail *Detail
	err = s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		// 交易外的檢查和這裡之間帳號可能申請刪除；鎖住帳號再確認，寫入期間帳號不會進入刪除中。
		d, err := s.designer.LockActiveDesigner(ctx, tx, designerID)
		if err != nil {
			return err
		}
		st := s.store.withTx(tx)
		tags, err := st.ensureTags(ctx, tagNames)
```

交易外的 `d, err := s.designer.ActiveDesigner(ctx, designerID)` 改成只檢查錯誤（`d` 不再使用）：

```go
	if _, err := s.designer.ActiveDesigner(ctx, designerID); err != nil {
		return nil, "", err
	}
```

（`detail = &Detail{..., Designer: *d}` 不用改，`d` 現在是交易裡的那一個。）

`Create` 的註解，把

```go
// 先檢查設計師和服務，再向影片服務取得網址（在交易外，不讓交易和鎖等外部呼叫），最後在交易裡建立標籤和作品。
```

換成

```go
// 先檢查設計師和服務，再向影片服務取得網址（在交易外，不讓交易和鎖等外部呼叫），最後在交易裡建立標籤和作品。
// 交易裡會用 designer.LockActiveDesigner 鎖住帳號再確認一次：帳號在這之間申請刪除時回傳 designer.ErrNotDesigner，
// 已被刪除時回傳 auth.ErrUnauthenticated。
```

`CLAUDE.md`「交易」一段，把 `（`HideUser`、`DeleteUserData`、`auth.LockDeletionState`、`moderation.Record`、`work.Hide` 等）` 換成 `（`HideUser`、`DeleteUserData`、`auth.LockDeletionState`、`designer.LockActiveDesigner`、`moderation.Record`、`work.Hide` 等）`。

- [ ] **Step 5: 跑測試確認通過**

Run: `cd server && go test ./internal/domain/work/ ./internal/handler/ ./internal/flow/... -count=1`
Expected: `ok`（含既有的 `TestCreate*`）。

- [ ] **Step 6: Commit**

```bash
git add server/internal/domain/work/service.go server/internal/domain/work/fake_test.go server/internal/domain/work/service_test.go CLAUDE.md
git commit -m "Lock the account inside work.Create before inserting the work"
```

---

### 最終驗證

- [ ] `make db-up`
- [ ] `make check-gen`：結束碼 0。
- [ ] `make test`：結束碼 0。

# 作品公開狀態 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 改變作品公開狀態的寫入都在同一個交易裡排 `SyncVisibilityArgs`，讓影片對齊只剩一條路，並修掉刪除中帳號的影片仍公開、`expire` 刪影片不重試兩個問題。

**Architecture:** `work` 的 `Hide`/`Unhide`/`HideUser`/`UnhideUser` 自己在收到的 `tx` 裡排工作；`SyncVisibility` 改用 `Work.Public()`；`enforcement` 只剩一個交易。`expire` 在交易裡排 `DeleteVideoArgs`。設計見 `docs/superpowers/specs/2026-12-29-work-visibility-design.md`。

**Tech Stack:** Go、bun（Postgres）、River（`platform/river.Inserter`）。

## Global Constraints

- 只改 server 端；不改 `api/openapi.yaml`，`make check-gen` 必須沒有差異。
- 遵守根目錄 `CLAUDE.md` 的分層與交易規則：`fn` 裡只用 `st := s.store.withTx(tx)`，不用 `s.store`；交易裡不呼叫影片服務。
- 測試用真的 Postgres（`dbtest.New(t)`），直接查 `river_job` 表斷言排了哪些工作；不新增 fake。
- 註解和既有程式碼一樣用繁體中文。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。
- 執行測試前先在 repo 根目錄 `make db-up`。單一測試從 `server/` 執行：`go test ./internal/<package>/ -run '<Test>' -count=1`。

---

### Task 1: `Hide`/`Unhide` 排對齊工作，`SyncVisibility` 改用 `Public()`，公開條件只寫一份

**Files:**
- Modify: `server/internal/domain/work/service_hide.go`
- Modify: `server/internal/domain/work/store.go:192-195`（`publicWorks`）、`:255`（`searchTags` 的 JOIN）
- Modify: `server/internal/domain/work/model.go:85`（`Public` 的註解）
- Test: `server/internal/domain/work/service_hide_test.go`

**Interfaces:**
- Consumes: `syncJobs(t *testing.T, d *db.DB, id uuid.UUID) int`（已存在於 `service_manage_test.go:19`，同 package 可直接用）
- Produces: `func publicSQL(alias string) string`（store.go）；`Hide`/`Unhide` 的簽章不變，行為多了排 `SyncVisibilityArgs`

- [ ] **Step 1: 寫失敗的測試**

在 `service_hide_test.go` 的 `TestHideAndUnhide` 裡，`Hide` 成功的斷言之後加：

```go
	if n := syncJobs(t, d, id); n != 1 {
		t.Fatalf("Hide queued %d sync jobs, want 1", n)
	}
```

`Unhide` 成功的斷言之後加：

```go
	if n := syncJobs(t, d, id); n != 2 {
		t.Fatalf("Hide+Unhide queued %d sync jobs, want 2", n)
	}
```

在 `TestHideAndUnhideStatusErrors` 兩個 `for` 迴圈裡，`if err := ...` 之後各加：

```go
		if n := syncJobs(t, d, id); n != 0 {
			t.Errorf("failed transition queued %d sync jobs, want 0", n)
		}
```

新增交易 rollback 的測試：

```go
func TestHideRolledBackQueuesNothing(t *testing.T) {
	s, d, _ := newTestService(t)
	id := insertWithStatus(t, d, newDesigner(t, d), "published")
	boom := errors.New("boom")

	err := d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		if err := s.Hide(ctx, tx, id, "原因"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("RunInTx() error = %v, want boom", err)
	}
	if n := syncJobs(t, d, id); n != 0 {
		t.Fatalf("rolled-back Hide left %d sync jobs, want 0", n)
	}
	if got := loadWork(t, d, id).Status; got != "published" {
		t.Fatalf("status = %q, want published", got)
	}
}
```

在 `TestSyncVisibility` 的 `"video error is returned"` 子測試之前加：

```go
	t.Run("owner hidden is not public", func(t *testing.T) {
		s, d, fake := newTestService(t)
		id := insertWithStatus(t, d, newDesigner(t, d), "published")
		var videoID string
		if err := d.Bun().QueryRowContext(context.Background(), "SELECT video_id FROM works WHERE id = ?", id).Scan(&videoID); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Bun().ExecContext(context.Background(), "UPDATE works SET owner_hidden_at = now() WHERE id = ?", id); err != nil {
			t.Fatal(err)
		}
		if err := s.SyncVisibility(context.Background(), id); err != nil {
			t.Fatalf("SyncVisibility() error = %v", err)
		}
		if _, err := d.Bun().ExecContext(context.Background(), "UPDATE works SET owner_hidden_at = NULL WHERE id = ?", id); err != nil {
			t.Fatal(err)
		}
		if err := s.SyncVisibility(context.Background(), id); err != nil {
			t.Fatalf("SyncVisibility() error = %v", err)
		}
		want := []setPublicCall{{videoID, false}, {videoID, true}}
		if !slices.Equal(fake.setPublic, want) {
			t.Fatalf("SetPublic calls = %+v, want %+v", fake.setPublic, want)
		}
	})
```

在 import 加上 `"slices"`。

- [ ] **Step 2: 執行測試確認失敗**

Run: `cd server && go test ./internal/domain/work/ -run 'TestHideAndUnhide|TestHideAndUnhideStatusErrors|TestHideRolledBackQueuesNothing|TestSyncVisibility' -count=1`
Expected: FAIL：`Hide queued 0 sync jobs, want 1`，以及 `owner hidden is not public` 的 `SetPublic calls = [{... true} {... true}]`。

- [ ] **Step 3: 實作**

`service_hide.go` 的 `Hide`、`Unhide`、`SyncVisibility` 改成：

```go
// Hide 在 tx 裡下架已發布的作品並記下原因；reason 去掉前後空白後需要 1 到 200 個字。
// 作品不存在時回傳 ErrWorkNotFound，不是 published 時回傳 ErrWorkStatusConflict。
// 在同一個交易裡排 SyncVisibilityArgs，commit 之後由 worker 讓影片停止公開播放。
func (s *Service) Hide(ctx context.Context, tx bun.Tx, workID uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n < 1 || n > maxHiddenReasonLength {
		return ErrInvalidHiddenReason
	}
	st := s.store.withTx(tx)
	if err := s.lockForTransition(ctx, st, workID, StatusPublished); err != nil {
		return err
	}
	if err := st.hideWork(ctx, workID, reason); err != nil {
		return err
	}
	return s.inserter.InsertTx(ctx, tx, SyncVisibilityArgs{WorkID: workID}, nil)
}

// Unhide 在 tx 裡恢復被下架的作品並清掉原因，並和 Hide 一樣排 SyncVisibilityArgs。
// 作品不存在時回傳 ErrWorkNotFound，不是 hidden 時回傳 ErrWorkStatusConflict。
func (s *Service) Unhide(ctx context.Context, tx bun.Tx, workID uuid.UUID) error {
	st := s.store.withTx(tx)
	if err := s.lockForTransition(ctx, st, workID, StatusHidden); err != nil {
		return err
	}
	if err := st.setStatus(ctx, workID, StatusPublished, nil); err != nil {
		return err
	}
	return s.inserter.InsertTx(ctx, tx, SyncVisibilityArgs{WorkID: workID}, nil)
}
```

```go
// SyncVisibility 讓影片服務的公開狀態符合作品目前的狀態：顧客看得到（Work.Public）時公開，其他都需要簽章。
// 讀作品目前的狀態，重複執行、順序顛倒都安全；給 SyncVisibilityArgs 的工作用。作品不存在時回傳 ErrWorkNotFound。
func (s *Service) SyncVisibility(ctx context.Context, workID uuid.UUID) error {
	w, err := s.store.workByID(ctx, workID)
	if err != nil {
		return err
	}
	if w == nil {
		return ErrWorkNotFound
	}
	return s.video.SetPublic(ctx, w.VideoID, w.Public())
}
```

`store.go` 的 `publicWorks` 換成共用條件（檔案要 import `"fmt"`，若尚未 import）：

```go
// publicSQL 是 Work.Public 的 SQL 版本，兩者要一起改；alias 是 works 表在查詢裡的名稱。
func publicSQL(alias string) string {
	return fmt.Sprintf("%[1]s.status = '%[2]s' AND %[1]s.unlisted_at IS NULL AND %[1]s.owner_hidden_at IS NULL", alias, StatusPublished)
}

// publicWorks 只留下顧客看得到的作品。
func publicWorks(q *bun.SelectQuery) *bun.SelectQuery {
	return q.Where(publicSQL("?TableAlias"))
}
```

`searchTags` 的 JOIN 改成：

```go
		Join("LEFT JOIN works AS w ON w.tag_ids @> ARRAY[t.id] AND " + publicSQL("w")).
```

`model.go` 的 `Public` 註解改成：

```go
// Public 表示顧客看得到這支作品：已發布、設計師沒有下架、帳號不是刪除中。SQL 版本是 store.go 的 publicSQL，兩者要一起改。
```

- [ ] **Step 4: 執行測試確認通過**

Run: `cd server && go test ./internal/domain/work/ -count=1`
Expected: PASS（含既有的 `TestHideUserAndUnhideUser`：它檢查 `SearchTags` 不算刪除中帳號的作品，確認 JOIN 的共用條件沒接錯；以及 feed、設計師頁的查詢測試，確認 `?TableAlias` 正確展開）。

- [ ] **Step 5: Commit**

```bash
git add server/internal/domain/work/service_hide.go server/internal/domain/work/store.go server/internal/domain/work/model.go server/internal/domain/work/service_hide_test.go
git commit -m "Queue a visibility sync when a work is hidden or unhidden and treat owner-hidden works as not public"
```

---

### Task 2: `HideUser`/`UnhideUser` 為該使用者的作品排對齊工作

**Files:**
- Modify: `server/internal/domain/work/service_account.go:12-22`
- Modify: `server/internal/domain/work/store.go`（在 `setOwnerHiddenAt` 之後新增查詢）
- Test: `server/internal/domain/work/service_account_test.go`
- Test: `server/internal/flow/account/account_test.go:544-567`（`TestDeletionHidesWorksAndCancellingUnhides`）

**Interfaces:**
- Consumes: Task 1 之後 `SyncVisibility` 會看 `owner_hidden_at`；`syncJobs`（`service_manage_test.go:19`）；`insertWorkRow(t, d, designerID, status string, createdAt time.Time) uuid.UUID`（work 測試既有）；account 測試的 `f.addWork(t, designerID) uuid.UUID`（建立一支 published 作品）
- Produces: `func (s *store) listedPublishedIDs(ctx context.Context, designerID uuid.UUID) ([]uuid.UUID, error)`

- [ ] **Step 1: 寫失敗的測試**

`service_account_test.go` 新增：

```go
// 只有 published 而且設計師沒下架的作品，公開狀態會因帳號刪除而改變，才需要排對齊工作。
func TestHideUserQueuesSyncForListedPublishedWorks(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC()
	listed := insertWorkRow(t, d, me, "published", now)
	unlisted := insertWorkRow(t, d, me, "published", now)
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET unlisted_at = now() WHERE id = ?", unlisted); err != nil {
		t.Fatal(err)
	}
	hidden := insertWorkRow(t, d, me, "hidden", now)
	processing := insertWorkRow(t, d, me, "processing", now)
	failed := insertWorkRow(t, d, me, "failed", now)
	theirs := insertWorkRow(t, d, other, "published", now)
	unchanged := []uuid.UUID{unlisted, hidden, processing, failed, theirs}

	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.HideUser(ctx, tx, me) }); err != nil {
		t.Fatalf("HideUser() error = %v", err)
	}
	if n := syncJobs(t, d, listed); n != 1 {
		t.Errorf("HideUser queued %d sync jobs for the listed work, want 1", n)
	}
	for _, id := range unchanged {
		if n := syncJobs(t, d, id); n != 0 {
			t.Errorf("HideUser queued %d sync jobs for work %s, want 0", n, id)
		}
	}

	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.UnhideUser(ctx, tx, me) }); err != nil {
		t.Fatalf("UnhideUser() error = %v", err)
	}
	if n := syncJobs(t, d, listed); n != 2 {
		t.Errorf("HideUser+UnhideUser queued %d sync jobs for the listed work, want 2", n)
	}
	for _, id := range unchanged {
		if n := syncJobs(t, d, id); n != 0 {
			t.Errorf("UnhideUser queued %d sync jobs for work %s, want 0", n, id)
		}
	}
}

func TestHideUserRolledBackQueuesNothing(t *testing.T) {
	s, d, _ := newTestService(t)
	me := newDesigner(t, d)
	id := insertWorkRow(t, d, me, "published", time.Now().UTC())
	boom := errors.New("boom")

	err := d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error {
		if err := s.HideUser(ctx, tx, me); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("RunInTx() error = %v, want boom", err)
	}
	if n := syncJobs(t, d, id); n != 0 {
		t.Fatalf("rolled-back HideUser left %d sync jobs, want 0", n)
	}
}

func TestHideUserWithoutWorksIsNotAnError(t *testing.T) {
	s, d, _ := newTestService(t)
	me := newDesigner(t, d)
	if err := d.RunInTx(context.Background(), func(ctx context.Context, tx bun.Tx) error { return s.HideUser(ctx, tx, me) }); err != nil {
		t.Fatalf("HideUser() error = %v", err)
	}
	if n := countRows(t, d, "SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility'"); n != 0 {
		t.Fatalf("sync jobs = %d, want 0", n)
	}
}
```

`flow/account/account_test.go` 的 `TestDeletionHidesWorksAndCancellingUnhides` 改成記下作品 id 並檢查工作（回歸測試：刪除中帳號的影片要停止公開）：

```go
func TestDeletionHidesWorksAndCancellingUnhides(t *testing.T) {
	f := newFixture(t, redistest.New(t))
	ctx := context.Background()
	reg := f.register(t, testEmail)
	f.becomeDesigner(t, reg.User.ID)
	workID := f.addWork(t, reg.User.ID)
	const hiddenRows = "SELECT count(*) FROM works WHERE designer_id = ? AND owner_hidden_at IS NOT NULL"
	const syncJobs = "SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility' AND args->>'work_id' = ?"

	if _, err := f.account.RequestDeletion(auth.WithSession(ctx, reg.User.ID, reg.Token), testPassword); err != nil {
		t.Fatalf("RequestDeletion() error = %v", err)
	}
	if n := f.count(t, hiddenRows, reg.User.ID); n != 1 {
		t.Fatalf("hidden works after RequestDeletion = %d, want 1", n)
	}
	// 影片要跟著停止公開播放：排了對齊工作。
	if n := f.count(t, syncJobs, workID.String()); n != 1 {
		t.Fatalf("sync jobs after RequestDeletion = %d, want 1", n)
	}

	_, err := f.auth.Login(ctx, testEmail, testPassword)
	if _, err := f.account.CancelDeletion(ctx, cancelTokenFrom(t, err)); err != nil {
		t.Fatalf("CancelDeletion() error = %v", err)
	}
	if n := f.count(t, hiddenRows, reg.User.ID); n != 0 {
		t.Fatalf("hidden works after CancelDeletion = %d, want 0", n)
	}
	if n := f.count(t, syncJobs, workID.String()); n != 2 {
		t.Fatalf("sync jobs after CancelDeletion = %d, want 2", n)
	}
}
```

- [ ] **Step 2: 執行測試確認失敗**

Run: `cd server && go test ./internal/domain/work/ -run 'TestHideUser' -count=1 && go test ./internal/flow/account/ -run TestDeletionHidesWorksAndCancellingUnhides -count=1`
Expected: FAIL：`HideUser queued 0 sync jobs for the listed work, want 1`；account 的 `sync jobs after RequestDeletion = 0, want 1`。

- [ ] **Step 3: 實作**

`store.go`，在 `setOwnerHiddenAt` 之後新增：

```go
// listedPublishedIDs 回傳設計師已發布、沒有自己下架的作品 id；帳號刪除或取消刪除會改變的就是這些作品的公開狀態。
func (s *store) listedPublishedIDs(ctx context.Context, designerID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := s.db.NewSelect().Model((*Work)(nil)).
		Column("id").
		Where("designer_id = ?", designerID).
		Where("status = ?", StatusPublished).
		Where("unlisted_at IS NULL").
		Scan(ctx, &ids)
	return ids, err
}
```

`service_account.go` 的 `HideUser`、`UnhideUser` 改成，並新增 `queueOwnerSync`：

```go
// HideUser 在帳號刪除中隱藏使用者的所有作品（設定 owner_hidden_at），並為公開狀態因此改變的作品排 SyncVisibilityArgs；
// 沒有作品時什麼都不做。tx 必須是 auth 鎖住使用者列的交易，和帳號狀態一起提交。
func (s *Service) HideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	now := time.Now().UTC().Truncate(time.Microsecond)
	st := s.store.withTx(tx)
	if err := st.setOwnerHiddenAt(ctx, userID, &now); err != nil {
		return err
	}
	return s.queueOwnerSync(ctx, tx, st, userID)
}

// UnhideUser 取消 HideUser 的隱藏並同樣排對齊工作；tx 和 HideUser 一樣必須是 auth 的交易。
func (s *Service) UnhideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	st := s.store.withTx(tx)
	if err := st.setOwnerHiddenAt(ctx, userID, nil); err != nil {
		return err
	}
	return s.queueOwnerSync(ctx, tx, st, userID)
}

// queueOwnerSync 為設計師已發布、沒有自己下架的作品各排一個 SyncVisibilityArgs。
func (s *Service) queueOwnerSync(ctx context.Context, tx bun.Tx, st *txStore, designerID uuid.UUID) error {
	ids, err := st.listedPublishedIDs(ctx, designerID)
	if err != nil {
		return err
	}
	params := make([]river.InsertManyParams, len(ids))
	for i, id := range ids {
		params[i] = river.InsertManyParams{Args: SyncVisibilityArgs{WorkID: id}}
	}
	return s.inserter.InsertManyTx(ctx, tx, params)
}
```

- [ ] **Step 4: 執行測試確認通過**

Run: `cd server && go test ./internal/domain/work/ ./internal/flow/account/ -count=1`
Expected: PASS（含 `TestRequestDeletionRollsBackWhenHidingWorksFails`）。

- [ ] **Step 5: Commit**

```bash
git add server/internal/domain/work/service_account.go server/internal/domain/work/store.go server/internal/domain/work/service_account_test.go server/internal/flow/account/account_test.go
git commit -m "Queue visibility syncs for a user's works when account deletion hides or unhides them"
```

---

### Task 3: `expire` 在交易裡排刪除影片的工作

**Files:**
- Modify: `server/internal/domain/work/service_video.go:126-128`（`Reconcile` 的註解）、`:158-182`（`expire`）
- Test: `server/internal/domain/work/service_video_test.go`（`TestReconcile` 的三個子測試）

**Interfaces:**
- Consumes: `deleteVideoJobs(t *testing.T, d *db.DB) []string`（已存在於 `service_account_test.go:141`）
- Produces: 無新名稱

- [ ] **Step 1: 寫失敗的測試**

`TestReconcile` 的 `"expires old works"` 子測試，把最後的 `fake.deleted` 斷言換成：

```go
		if got := deleteVideoJobs(t, d); !slices.Equal(got, []string{"v1"}) {
			t.Fatalf("work_delete_video jobs = %v, want [v1]", got)
		}
		if len(fake.deleted) != 0 {
			t.Fatalf("Delete calls = %v, want none (the job deletes the video)", fake.deleted)
		}
```

`"leaves transcoded works to the moderation job"` 子測試最後加：

```go
		if got := deleteVideoJobs(t, d); len(got) != 0 {
			t.Fatalf("work_delete_video jobs = %v, want none", got)
		}
```

`"does not expire a work that was transcoded meanwhile"` 子測試最後加同一段。

若 `service_video_test.go` 尚未 import `"slices"`，加上。

- [ ] **Step 2: 執行測試確認失敗**

Run: `cd server && go test ./internal/domain/work/ -run TestReconcile -count=1`
Expected: FAIL：`work_delete_video jobs = [], want [v1]`。

- [ ] **Step 3: 實作**

`expire` 改成：

```go
// expire 把超過期限還沒轉檔完成的作品改成 failed，並在同一個交易裡排 DeleteVideoArgs 刪影片。
// 先在交易裡重新確認作品還在等轉檔結果，webhook 剛處理完的作品不動、也不刪影片。
func (s *Service) expire(ctx context.Context, w Work) {
	err := s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		locked, err := st.lockAwaitingVideo(ctx, w.VideoID)
		if err != nil || locked == nil {
			return err
		}
		changed, err := st.failProcessing(ctx, locked.ID, FailureUploadExpired)
		if err != nil || !changed {
			return err
		}
		return s.inserter.InsertTx(ctx, tx, DeleteVideoArgs{VideoID: locked.VideoID}, nil)
	})
	if err != nil {
		slog.WarnContext(ctx, "expire work", "work_id", w.ID, "error", err)
	}
}
```

`Reconcile` 註解的「超過 24 小時的改成 failed（upload_expired）並刪除影片」改成「超過 24 小時的改成 failed（upload_expired）並排刪除影片的工作」。

- [ ] **Step 4: 執行測試確認通過**

Run: `cd server && go test ./internal/domain/work/ -count=1`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add server/internal/domain/work/service_video.go server/internal/domain/work/service_video_test.go
git commit -m "Queue the video deletion of an expired upload in the same transaction"
```

---

### Task 4: `enforcement` 只剩交易，文件跟上

**Files:**
- Modify: `server/internal/flow/enforcement/enforcement.go`
- Modify: `server/internal/flow/enforcement/enforcement_test.go`
- Modify: `CLAUDE.md`（「作品下架」一節最後一段）
- Modify: `docs/domain-boundaries.md:87`、`:106`

**Interfaces:**
- Consumes: Task 1 之後 `work.Hide`/`work.Unhide` 自己排 `SyncVisibilityArgs`
- Produces: `HideWork`/`UnhideWork` 簽章不變（`cmd/work-review` 的 `enforcer` interface 不用改）

- [ ] **Step 1: 改測試**

`enforcement_test.go`：

1. 刪除 `TestHideWorkVideoFailureThenRetry`、`TestUnhideWorkVideoFailureThenRetry`、`TestConflictReportsSyncFailureToo`。
2. `fakeVideo` 不再記錄呼叫，`SetPublic` 也改成不該被呼叫；刪掉 `setPublicCall` 型別：

```go
// fakeVideo 滿足 work.VideoHost；enforcement 不呼叫影片服務，對齊由 worker 執行。
type fakeVideo struct{}

func (fakeVideo) SetPublic(context.Context, string, bool) error {
	return errors.New("unexpected SetPublic")
}
func (fakeVideo) CreateUpload(context.Context, int64, time.Duration) (string, string, error) {
	return "", "", errors.New("unexpected CreateUpload")
}
func (fakeVideo) Delete(context.Context, string) error { return errors.New("unexpected Delete") }
func (fakeVideo) Status(context.Context, string) (cloudflare.Event, error) {
	return cloudflare.Event{}, errors.New("unexpected Status")
}
func (fakeVideo) PlaybackURL(string) string                                  { return "" }
func (fakeVideo) ThumbnailURL(string, time.Duration) string                  { return "" }
func (fakeVideo) SignedPlaybackURL(string, time.Time) string                 { return "" }
func (fakeVideo) SignedThumbnailURL(string, time.Duration, time.Time) string { return "" }
```

`fixture` 的 `fake *fakeVideo` 欄位刪掉；`newFixture` 改傳 `fakeVideo{}`：

```go
	workSvc := work.NewService(d, designer.NewService(d, auth.NewService(d, nil)), fakeVideo{}, inserter)
	modSvc := moderation.NewService(d)
	return fixture{db: d, moderation: modSvc, svc: NewService(d, workSvc, modSvc)}
```

`TestDeleteHiddenWorkKeepsModerationActions` 裡的 `f.fake` 換成 `fakeVideo{}`。

3. 新增 helper：

```go
func (f fixture) syncJobs(t *testing.T, id uuid.UUID) int {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility' AND args->>'work_id' = ?", id.String())
}
```

4. `TestHideWork`：`id, videoID :=` 改成 `id, _ :=`，最後的 `SetPublic` 斷言換成：

```go
	if n := f.syncJobs(t, id); n != 1 {
		t.Fatalf("sync jobs = %d, want 1", n)
	}
```

5. `TestHideWorkRecordFailureKeepsWorkPublished`：最後的 `SetPublic` 斷言換成：

```go
	if n := f.syncJobs(t, id); n != 0 {
		t.Fatalf("sync jobs = %d, want 0 (rolled back with the transaction)", n)
	}
```

6. `TestHideWorkInvalidReasonOrMissingWork`：`SetPublic` 斷言換成：

```go
	if n := f.count(t, "SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility'"); n != 0 {
		t.Fatalf("sync jobs = %d, want 0", n)
	}
```

7. `TestUnhideWork`：`id, videoID :=` 改成 `id, _ :=`，最後的 `SetPublic` 斷言換成：

```go
	if n := f.syncJobs(t, id); n != 2 {
		t.Fatalf("sync jobs = %d, want 2 (hide and unhide)", n)
	}
```

8. `TestUnhideWorkRecordFailureKeepsWorkHidden` 最後加：

```go
	if n := f.syncJobs(t, id); n != 0 {
		t.Fatalf("sync jobs = %d, want 0 (rolled back with the transaction)", n)
	}
```

9. 新增重跑的測試（取代刪掉的 retry 測試，確認衝突時不多記紀錄、不多排工作）：

```go
func TestHideWorkTwiceConflictsWithoutSideEffects(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id, _ := f.newWork(t, "published")
	if err := f.svc.HideWork(ctx, id, "原因"); err != nil {
		t.Fatal(err)
	}

	if err := f.svc.HideWork(ctx, id, "原因"); !errors.Is(err, work.ErrWorkStatusConflict) {
		t.Fatalf("second HideWork() error = %v, want ErrWorkStatusConflict", err)
	}
	if n := len(f.actions(t, id)); n != 1 {
		t.Fatalf("actions = %d, want 1", n)
	}
	if n := f.syncJobs(t, id); n != 1 {
		t.Fatalf("sync jobs = %d, want 1", n)
	}
}
```

10. import 拿掉不再使用的 `"fmt"`、`"sync"`。

- [ ] **Step 2: 執行測試確認失敗**

Run: `cd server && go test ./internal/flow/enforcement/ -count=1`
Expected: FAIL：`TestHideWork` 會因為 `enforcement.sync` 仍呼叫 `SetPublic` 而回傳 `unexpected SetPublic`。

- [ ] **Step 3: 實作**

`enforcement.go` 改成（拿掉 `"errors"` import 和 `sync`）：

```go
// HideWork 下架作品：在同一個交易裡改狀態、記錄審核紀錄，並排對齊影片公開狀態的工作（work.Hide 排的），
// commit 之後由 worker 讓影片停止公開播放。作品不是 published 時回傳 work.ErrWorkStatusConflict，什麼都不改。
func (s *Service) HideWork(ctx context.Context, workID uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	return s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := s.work.Hide(ctx, tx, workID, reason); err != nil {
			return err
		}
		return s.moderation.Record(ctx, tx, moderation.TargetWork, workID, moderation.ActionHide, &reason)
	})
}

// UnhideWork 恢復被下架的作品，流程和 HideWork 對稱。
func (s *Service) UnhideWork(ctx context.Context, workID uuid.UUID) error {
	return s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := s.work.Unhide(ctx, tx, workID); err != nil {
			return err
		}
		return s.moderation.Record(ctx, tx, moderation.TargetWork, workID, moderation.ActionUnhide, nil)
	})
}
```

`CLAUDE.md`「作品下架」一節最後一段（「影片服務失敗時指令回報錯誤……不會多記一筆審核紀錄。」）換成：

```markdown
指令在資料庫改好時就成功，並在同一個交易裡排對齊影片公開狀態的工作，由 `make worker` 執行並在失敗時重試；worker 沒在跑時，影片要等它啟動後才會停止公開播放。重新執行同一個指令會回報 `WORK_STATUS_CONFLICT`，不會多記一筆審核紀錄。
```

`docs/domain-boundaries.md`：

- 第 87 行 `- \`enforcement\`：管理員下架作品，動 \`work\` 和 \`moderation\`，再對齊影片服務。` 改成 `- \`enforcement\`：管理員下架作品，動 \`work\` 和 \`moderation\`；影片服務由 \`work\` 在同一個交易裡排工作對齊。`
- 第 106 行 `- 交易裡不呼叫外部服務；外部服務在 commit 之後做（\`enforcement\` 的 \`sync\`），或交給做法 6。` 改成 `- 交易裡不呼叫外部服務：需要外部服務的結果才能寫入時，先在交易外呼叫（例如 \`work.Moderate\` 先讓影片公開再發布）；寫入之後才要通知外部時交給做法 6。`

- [ ] **Step 4: 執行測試確認通過**

Run: `cd server && go test ./internal/flow/enforcement/ ./cmd/work-review/ ./internal/importrules/ -count=1`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add server/internal/flow/enforcement/enforcement.go server/internal/flow/enforcement/enforcement_test.go CLAUDE.md docs/domain-boundaries.md
git commit -m "Leave video visibility to the queued sync when moderators hide or unhide a work"
```

---

### Task 5: `Moderate` 改成透過 `SyncVisibilityArgs` 公開影片（最終審查後追加）

最終審查發現：帳號刪除中才轉檔完成的作品，`Moderate` 會直接 `SetPublic(true)`，影片在刪除期間公開。使用者決定 `Moderate` 不再直接設公開。見 spec 的「修訂」一節。

**Files:**
- Modify: `server/internal/domain/work/service_video.go`（`Moderate`）
- Modify: `docs/domain-boundaries.md:106`
- Test: `server/internal/domain/work/service_video_test.go`（`TestModeratePublishesTheWork`、`TestModerateKeepsProcessingWhenSetPublicFails`、`TestModerateIgnoresACancelledWork`）
- Test: `server/internal/worker/work_test.go`（`TestWorkModerateCallsModerate`）

**Interfaces:**
- Consumes: `syncJobs(t, d, id) int`（`service_manage_test.go:19`）；`insertTranscoded(t, d, videoID string) uuid.UUID`（`service_video_test.go` 既有）；`txStore.lockWork(ctx, id) (*Work, error)`（不存在時回傳 `ErrWorkNotFound`）；`store.publishProcessing(ctx, id, now) error`；Task 1 之後 `SyncVisibility` 依 `Public()` 對齊
- Produces: `Moderate` 簽章不變

- [ ] **Step 1: 寫失敗的測試**

`service_video_test.go`：`TestModeratePublishesTheWork` 整個換成：

```go
func TestModeratePublishesTheWork(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	id := insertTranscoded(t, d, "v1")

	if err := s.Moderate(ctx, id); err != nil {
		t.Fatalf("Moderate() error = %v", err)
	}
	r := loadWork(t, d, id)
	if r.Status != "published" || r.PublishedAt == nil {
		t.Fatalf("work = %+v, want published with published_at", r)
	}
	// 影片由 SyncVisibilityArgs 的工作公開，Moderate 不直接呼叫影片服務。
	if n := syncJobs(t, d, id); n != 1 {
		t.Fatalf("sync jobs = %d, want 1", n)
	}
	if len(fake.setPublic) != 0 {
		t.Fatalf("SetPublic calls = %v, want none", fake.setPublic)
	}

	if err := s.Moderate(ctx, id); err != nil {
		t.Fatalf("second Moderate() error = %v", err)
	}
	if n := syncJobs(t, d, id); n != 1 {
		t.Fatalf("sync jobs after repeat = %d, want 1", n)
	}
}
```

刪除 `TestModerateKeepsProcessingWhenSetPublicFails`，換成：

```go
// 帳號刪除中才轉檔完成的作品：發布之後由對齊工作維持需要簽章。
func TestModerateOwnerHiddenWorkStaysSigned(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	id := insertTranscoded(t, d, "v1")
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET owner_hidden_at = now() WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}

	if err := s.Moderate(ctx, id); err != nil {
		t.Fatalf("Moderate() error = %v", err)
	}
	if n := syncJobs(t, d, id); n != 1 {
		t.Fatalf("sync jobs = %d, want 1", n)
	}
	if err := s.SyncVisibility(ctx, id); err != nil {
		t.Fatalf("SyncVisibility() error = %v", err)
	}
	want := []setPublicCall{{"v1", false}}
	if !slices.Equal(fake.setPublic, want) {
		t.Fatalf("SetPublic calls = %+v, want %+v", fake.setPublic, want)
	}
}
```

`TestModerateIgnoresACancelledWork`：`s, _, fake :=` 改成 `s, d, fake :=`，最後加：

```go
	if n := countRows(t, d, "SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility'"); n != 0 {
		t.Fatalf("sync jobs = %d, want 0", n)
	}
```

`worker/work_test.go` 的 `TestWorkModerateCallsModerate`：最後的 `SetPublic` 斷言換成：

```go
	var jobs int
	if err := d.Bun().QueryRowContext(context.Background(),
		"SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility' AND args->>'work_id' = ?", id.String()).Scan(&jobs); err != nil {
		t.Fatal(err)
	}
	if jobs != 1 {
		t.Fatalf("sync jobs = %d, want 1", jobs)
	}
	if len(video.setPublic) != 0 {
		t.Fatalf("SetPublic calls = %v, want none", video.setPublic)
	}
```

- [ ] **Step 2: 執行測試確認失敗**

Run: `cd server && go test ./internal/domain/work/ -run 'TestModerate' -count=1 && go test ./internal/worker/ -run TestWorkModerateCallsModerate -count=1`
Expected: FAIL：`sync jobs = 0, want 1`。

- [ ] **Step 3: 實作**

`service_video.go` 的 `Moderate` 換成：

```go
// Moderate 審核轉檔完成的作品，通過就發布，並在同一個交易裡排 SyncVisibilityArgs，由 worker 讓影片公開
// （帳號刪除中的作品則維持需要簽章）。作品不存在（已取消）、已經不是 processing 或還沒轉檔完成時什麼都不做；重複執行安全。
func (s *Service) Moderate(ctx context.Context, workID uuid.UUID) error {
	w, err := s.store.workByID(ctx, workID)
	if err != nil || w == nil {
		return err
	}
	if w.Status != StatusProcessing || w.DurationMS == nil {
		return nil
	}
	// 上架前在這裡（交易外）接 Rekognition 抽畫面審核：被標記的作品不發布，交給管理員。
	return s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		locked, err := st.lockWork(ctx, workID)
		if errors.Is(err, ErrWorkNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if locked.Status != StatusProcessing || locked.DurationMS == nil {
			return nil
		}
		if err := st.publishProcessing(ctx, locked.ID, time.Now().UTC().Truncate(time.Microsecond)); err != nil {
			return err
		}
		return s.inserter.InsertTx(ctx, tx, SyncVisibilityArgs{WorkID: locked.ID}, nil)
	})
}
```

`docs/domain-boundaries.md` 第 106 行改成：

```markdown
- 交易裡不呼叫外部服務：需要外部服務的結果才能寫入時，先在交易外呼叫（例如 `work.Create` 先向影片服務取得上傳網址）；寫入之後才要通知外部時交給做法 6。
```

- [ ] **Step 4: 執行測試確認通過**

Run: `cd server && go test ./internal/domain/work/ ./internal/worker/ ./internal/handler/ -count=1`，再從 repo 根目錄 `make test`。
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add server/internal/domain/work/service_video.go server/internal/domain/work/service_video_test.go server/internal/worker/work_test.go docs/domain-boundaries.md
git commit -m "Publish moderated works through the visibility sync instead of setting the video public directly"
```

---

### 最後：整體驗證（協調者執行）

- [ ] 在 repo 根目錄：`make db-up`、`make check-gen`（沒有差異）、`make test`（全部通過）。
- [ ] `grep -rn "SetPublic" server/internal --include='*.go' | grep -v _test.go`：非測試程式裡只剩 `work.SyncVisibility` 和 `platform` 的實作。
- [ ] `reviewer` 審查整個分支相對於 main 的 diff。

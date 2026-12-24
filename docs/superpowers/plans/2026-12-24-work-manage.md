# 作品管理頁 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 設計師在作品管理頁（畫布 D4）篩選自己的作品，自己下架、重新上架、置頂、刪除。

**Architecture:** `works` 加 `unlisted_at`、`pinned_at` 兩個欄位，和 `status` 互不影響。「公開」統一成 `status = 'published' AND unlisted_at IS NULL AND owner_hidden_at IS NULL`。設計師的操作在交易裡改資料，並用 River 工作對齊影片服務的公開狀態、刪除影片。App 新增作品管理頁和操作選單，設計師頁的作品格和播放頁分辨兩種下架。

**Tech Stack:** Go、bun、River、oapi-codegen；Expo Router、TanStack Query、@testing-library/react-native。

Spec：`docs/superpowers/specs/2026-12-24-work-manage-design.md`。

## Global Constraints

- 一個 PR 只改一端。Part 1（Task 1–4）在 `feat/work-manage`（從 `feat/signed-urls` 開出），只改 server 端和這份計畫、spec、`docs/tech-stack.md`。Part 2（Task 5–8）在 `feat/work-manage-app`，只改 `apps/mobile/`（`src/api/gen/` 除外）。
- API 只做向下相容的變更（`make breaking` 要通過）。`DELETE /v1/me/works/{workId}` 的 operationId 維持 `cancelMyWork`，避免 App 產生的名稱改變。
- 公開的定義：`status = 'published' AND unlisted_at IS NULL AND owner_hidden_at IS NULL`。
- 只有 `published` 能下架、重新上架、置頂，其他狀態回 `WORK_STATUS_CONFLICT`（409）；自己下架時取消置頂；管理員下架時也取消置頂、`unlisted_at` 不動。
- 置頂不限數量；第一頁先放全部置頂的作品（`pinned_at DESC`），再接最多 30 支沒置頂的（`created_at DESC, id DESC`）；之後的頁只有沒置頂的。
- 交易裡不呼叫影片服務：公開狀態改變排 `SyncVisibilityArgs`，刪除排 `DeleteVideoArgs`，都用 `InsertTx`。
- 已下架或被管理員下架的作品，簽章網址只給設計師本人。
- commit 訊息只寫變更內容，不加 `Co-Authored-By` 或其他署名行。
- 每個任務先寫失敗的測試並實際跑一次看到失敗，再實作，完成後 commit。
- App 的顏色、字型只從 `@/ui/theme` 取。

---

# Part 1：server（分支 `feat/work-manage`）

### Task 1：欄位、公開的定義、管理員下架取消置頂

**Files:**
- Create: `server/db/migrations/<時間>_add_works_unlisted_pinned.tx.up.sql`、`.tx.down.sql`（`make migrate-create name=add_works_unlisted_pinned`）
- Modify: `server/db/migrations/migrations_test.go`
- Modify: `server/internal/domain/work/model.go`、`store.go`、`service_query.go`、`service_hide.go`
- Test: `server/internal/domain/work/service_query_test.go`、`service_feed_test.go`、`service_hide_test.go`

**Interfaces:**
- Produces:
  - `Work.UnlistedAt *time.Time`（`bun:"unlisted_at"`）、`Work.PinnedAt *time.Time`（`bun:"pinned_at"`）。
  - `func (w *Work) Public() bool`：`w.Status == StatusPublished && w.UnlistedAt == nil && w.OwnerHiddenAt == nil`。
  - store 的公開條件集中在 `func publicWorks(q *bun.SelectQuery) *bun.SelectQuery`（加上三個條件），影片流、設計師頁已發布清單、標籤計數都用它（標籤計數是 JOIN 條件，直接把 `w.unlisted_at IS NULL` 加進 JOIN）。
  - `Get(workID, viewerID)`：別人看 `Public()`；本人看 `published`（含已下架）或 `hidden`，`owner_hidden_at` 有值時誰都看不到。
  - `MediaURLs`：`Public()` 用公開網址；`published`（已下架）或 `hidden` 用簽章網址；其他空字串。
  - `SyncVisibility`：`SetPublic(w.Status == StatusPublished && w.UnlistedAt == nil)`。
  - `Hide` 同時把 `pinned_at` 設成 NULL。

- [ ] **Step 1：migration**

up：

```sql
ALTER TABLE works ADD COLUMN unlisted_at timestamptz;
ALTER TABLE works ADD COLUMN pinned_at timestamptz;
-- 設計師頁和作品管理頁先取置頂的作品。
CREATE INDEX works_pinned ON works (designer_id, pinned_at DESC) WHERE pinned_at IS NOT NULL;
DROP INDEX works_feed;
CREATE INDEX works_feed ON works (published_at DESC, id DESC)
    WHERE status = 'published' AND unlisted_at IS NULL AND owner_hidden_at IS NULL;
```

down：

```sql
DROP INDEX works_feed;
CREATE INDEX works_feed ON works (published_at DESC, id DESC)
    WHERE status = 'published' AND owner_hidden_at IS NULL;
DROP INDEX works_pinned;
ALTER TABLE works DROP COLUMN pinned_at;
ALTER TABLE works DROP COLUMN unlisted_at;
```

先看 `20261217082444_add_works_feed_index.tx.up.sql` 裡 `works_feed` 的原始定義，down 照原樣還原（上面是推測，以原檔為準）。

`migrations_test.go`：`TestWorksFeedIndex` 的斷言加 `strings.Contains(def, "unlisted_at IS NULL")`；新增：

```go
func TestWorksPinnedIndex(t *testing.T) {
	d := dbtest.New(t)
	var def string
	err := d.Bun().QueryRowContext(context.Background(),
		`SELECT indexdef FROM pg_indexes WHERE tablename = 'works' AND indexname = 'works_pinned'`).Scan(&def)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(def, "(designer_id, pinned_at DESC)") || !strings.Contains(def, "pinned_at IS NOT NULL") {
		t.Errorf("indexdef = %s", def)
	}
}
```

Run: `cd server && go test ./db/migrations/ -v`
Expected：先 FAIL（索引不存在），套上 migration 後 PASS（含 `TestDownThenUpRoundTrip`）。

- [ ] **Step 2：寫失敗的 work 測試**

`service_query_test.go` 加（`insertWorkRow`、`newDesigner` 是既有 helper）：

```go
func TestUnlistedWorkIsOnlyVisibleToItsDesigner(t *testing.T) {
	s, d, fake := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC()
	id := insertWorkRow(t, d, me, "published", now)
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET unlisted_at = now() WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Get(ctx, id, other); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("Get(other) error = %v, want ErrWorkNotFound", err)
	}
	got, err := s.Get(ctx, id, me)
	if err != nil {
		t.Fatalf("Get(designer) error = %v", err)
	}
	if cover, playback := s.MediaURLs(&got.Work, now); !strings.Contains(cover, "/signed/") || !strings.Contains(playback, "/signed/") {
		t.Errorf("MediaURLs(unlisted) = %q, %q; want signed URLs", cover, playback)
	}
	if page, err := s.ListPublished(ctx, me, ""); err != nil || len(page.Items) != 0 {
		t.Errorf("ListPublished() = %v, %v; want no items", page, err)
	}
	if page, err := s.Feed(ctx, ""); err != nil || len(page.Items) != 0 {
		t.Errorf("Feed() = %v, %v; want no items", page, err)
	}
	if err := s.SyncVisibility(ctx, id); err != nil {
		t.Fatal(err)
	}
	if last := fake.setPublic[len(fake.setPublic)-1]; last.Public {
		t.Errorf("SyncVisibility set public = true for an unlisted work")
	}
}
```

（`MediaURLs` 的簽章網址判斷以 `fake_test.go` 的 `SignedThumbnailURL` 格式為準；`fake.setPublic` 是既有的呼叫紀錄。）

標籤計數：`SearchTags` 的既有測試檔加一個案例——一支 published 但 `unlisted_at` 有值的作品，它的標籤 `WorkCount` 不算這支（照既有 `TestSearchTags…` 的寫法）。

`service_hide_test.go` 加：

```go
func TestHideClearsPinKeepsUnlisted(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	id := insertWorkRow(t, d, me, "published", time.Now().UTC())
	if _, err := d.Bun().ExecContext(ctx, "UPDATE works SET pinned_at = now(), unlisted_at = now() WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	if err := d.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error { return s.Hide(ctx, tx, id, "違規內容") }); err != nil {
		t.Fatal(err)
	}
	var pinned, unlisted bool
	if err := d.Bun().QueryRowContext(ctx, "SELECT pinned_at IS NOT NULL, unlisted_at IS NOT NULL FROM works WHERE id = ?", id).Scan(&pinned, &unlisted); err != nil {
		t.Fatal(err)
	}
	if pinned || !unlisted {
		t.Errorf("after Hide: pinned = %v, unlisted = %v; want false, true", pinned, unlisted)
	}
}
```

- [ ] **Step 3：跑測試確認失敗**

Run: `cd server && go test ./internal/domain/work/ -run 'TestUnlisted|TestHideClears|TestSearchTags' -v`
Expected：編譯失敗或斷言失敗（`UnlistedAt` 未定義、已下架的作品仍出現在清單）。

- [ ] **Step 4：實作**

`model.go` 的 `Work` 在 `OwnerHiddenAt` 後面加：

```go
	// UnlistedAt 有值表示設計師自己下架（只有 published 會有），顧客看不到。
	UnlistedAt *time.Time `bun:"unlisted_at"`
	// PinnedAt 有值表示置頂（只有 published 會有），設計師頁排最前面。
	PinnedAt *time.Time `bun:"pinned_at"`
```

和：

```go
// Public 表示顧客看得到這支作品：已發布、設計師沒有下架、帳號不是刪除中。
func (w *Work) Public() bool {
	return w.Status == StatusPublished && w.UnlistedAt == nil && w.OwnerHiddenAt == nil
}
```

`store.go`：

```go
// publicWorks 只留下顧客看得到的作品（Work.Public 的 SQL 版本）。
func publicWorks(q *bun.SelectQuery) *bun.SelectQuery {
	return q.Where("status = ?", StatusPublished).Where("unlisted_at IS NULL").Where("owner_hidden_at IS NULL")
}
```

`listWorks` 的 `publishedOnly` 分支、`feedWorks` 改用 `publicWorks(q)`；`searchTags` 的 JOIN 條件加 `AND w.unlisted_at IS NULL`。

`service_query.go` 的 `visibleTo`：

```go
func visibleTo(w *Work, viewerID uuid.UUID) bool {
	if w.OwnerHiddenAt != nil {
		return false
	}
	if w.DesignerID == viewerID {
		return w.Status == StatusPublished || w.Status == StatusHidden
	}
	return w.Public()
}
```

`MediaURLs`：

```go
func (s *Service) MediaURLs(w *Work, now time.Time) (cover, playback string) {
	at := time.Duration(w.CoverTimeMS) * time.Millisecond
	switch {
	case w.Public():
		return s.video.ThumbnailURL(w.VideoID, at), s.video.PlaybackURL(w.VideoID)
	case w.Status == StatusPublished || w.Status == StatusHidden:
		exp := now.Add(signedURLTTL)
		return s.video.SignedThumbnailURL(w.VideoID, at, exp), s.video.SignedPlaybackURL(w.VideoID, exp)
	default:
		return "", ""
	}
}
```

（`MediaURLs` 的註解改成：公開的作品用公開網址；已下架或被管理員下架用簽章網址，只能給設計師本人；其他狀態沒有。）

`service_hide.go`：`SyncVisibility` 的最後一行改成 `return s.video.SetPublic(ctx, w.VideoID, w.Status == StatusPublished && w.UnlistedAt == nil)`，註解改成「已發布而且設計師沒有下架時公開」。`Hide` 改呼叫新的 store 方法：

```go
// hideWork 把作品改成 hidden、記下原因，並取消置頂；unlisted_at 不動。
func (s *store) hideWork(ctx context.Context, id uuid.UUID, reason string) error {
	_, err := s.db.NewUpdate().Model((*Work)(nil)).
		Set("status = ?", StatusHidden).Set("hidden_reason = ?", reason).Set("pinned_at = NULL").Set("updated_at = now()").
		Where("id = ?", id).Exec(ctx)
	return err
}
```

（`setStatus` 實際更新的欄位以既有程式為準；`hideWork` 要更新和 `setStatus(StatusHidden, &reason)` 相同的欄位再加上 `pinned_at = NULL`。`Unhide` 不變。）

- [ ] **Step 5：跑測試確認通過**

Run: `cd server && go test ./...`
Expected：全部 PASS。

- [ ] **Step 6：Commit**

```bash
git add server/
git commit -m "Add unlisted and pinned columns and use one definition of a public work"
```

### Task 2：清單的置頂排序和篩選

**Files:**
- Modify: `server/internal/domain/work/service_query.go`、`store.go`
- Test: `server/internal/domain/work/service_query_test.go`
- Modify: `server/internal/handler/work.go`（`ListMyWorks` 暫時傳 `FilterAll`，Task 4 再接參數）

**Interfaces:**
- Consumes: Task 1 的 `publicWorks`、`Work.PinnedAt`。
- Produces:

```go
// MyWorkFilter 是作品管理頁的篩選。
type MyWorkFilter string

const (
	FilterAll       MyWorkFilter = ""
	FilterPublished MyWorkFilter = "published" // 顧客看得到的
	FilterUnlisted  MyWorkFilter = "unlisted"  // 自己下架的
	FilterHidden    MyWorkFilter = "hidden"    // 被管理員下架的
)

func (s *Service) ListMine(ctx context.Context, designerID uuid.UUID, filter MyWorkFilter, cursor string) (*Page, error)
func (s *Service) ListPublished(ctx context.Context, designerID uuid.UUID, cursor string) (*Page, error) // 簽名不變
```

不認識的 filter 回傳 `ErrInvalidFilter = apperr.New("INVALID_FILTER", http.StatusUnprocessableEntity, "篩選條件不正確")`（handler 收到的值已經過 OpenAPI 驗證，這是保險）。

- [ ] **Step 1：寫失敗的測試**

```go
// setWork 直接改一支作品的欄位，測試用。
func setWork(t *testing.T, d *db.DB, id uuid.UUID, set string) {
	t.Helper()
	if _, err := d.Bun().ExecContext(context.Background(), "UPDATE works SET "+set+" WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
}

func ids(page *Page) []uuid.UUID {
	out := make([]uuid.UUID, len(page.Items))
	for i, item := range page.Items {
		out[i] = item.Work.ID
	}
	return out
}

func TestListsPutPinnedWorksFirstOnTheFirstPageOnly(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	base := time.Now().UTC().Add(-time.Hour)
	// 33 支：最舊的兩支置頂，其餘 31 支沒置頂。第一頁 = 2 支置頂 + 最新的 30 支；第二頁 = 最舊的那支沒置頂的（works[2]）。
	var works []uuid.UUID
	for i := 0; i < pageSize+3; i++ {
		works = append(works, insertWorkRow(t, d, me, "published", base.Add(time.Duration(i)*time.Second)))
	}
	setWork(t, d, works[0], "pinned_at = now() - interval '1 minute'")
	setWork(t, d, works[1], "pinned_at = now()") // 後置頂的排前面

	for name, list := range map[string]func(cursor string) (*Page, error){
		"mine":      func(c string) (*Page, error) { return s.ListMine(ctx, me, FilterAll, c) },
		"published": func(c string) (*Page, error) { return s.ListPublished(ctx, me, c) },
	} {
		first, err := list("")
		if err != nil {
			t.Fatal(err)
		}
		got := ids(first)
		if len(got) != pageSize+2 || got[0] != works[1] || got[1] != works[0] || got[2] != works[len(works)-1] || first.NextCursor == "" {
			t.Fatalf("%s first page = %v (next %q)", name, got, first.NextCursor)
		}
		second, err := list(first.NextCursor)
		if err != nil {
			t.Fatal(err)
		}
		if got := ids(second); len(got) != 1 || got[0] != works[2] || second.NextCursor != "" {
			t.Fatalf("%s second page = %v (next %q), want only %v", name, got, second.NextCursor, works[2])
		}
	}
}

func TestListMineFilters(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	now := time.Now().UTC()
	public := insertWorkRow(t, d, me, "published", now)
	unlisted := insertWorkRow(t, d, me, "published", now.Add(time.Second))
	setWork(t, d, unlisted, "unlisted_at = now()")
	hidden := insertWorkRow(t, d, me, "hidden", now.Add(2*time.Second))
	processing := insertWorkRow(t, d, me, "processing", now.Add(3*time.Second))

	for filter, want := range map[MyWorkFilter][]uuid.UUID{
		FilterAll:       {processing, hidden, unlisted, public},
		FilterPublished: {public},
		FilterUnlisted:  {unlisted},
		FilterHidden:    {hidden},
	} {
		page, err := s.ListMine(ctx, me, filter, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := ids(page); !slices.Equal(got, want) {
			t.Errorf("filter %q = %v, want %v", filter, got, want)
		}
	}
	if _, err := s.ListMine(ctx, me, "bogus", ""); !errors.Is(err, ErrInvalidFilter) {
		t.Errorf("bogus filter error = %v, want ErrInvalidFilter", err)
	}
}
```

既有呼叫 `s.ListMine(ctx, id, cursor)` 的測試都改成 `s.ListMine(ctx, id, FilterAll, cursor)`。

（`slices` 從標準庫 import。）

- [ ] **Step 2：跑測試確認失敗**

Run: `cd server && go test ./internal/domain/work/ -run 'TestLists|TestListMine' -v`
Expected：編譯失敗（`FilterAll` 未定義）。

- [ ] **Step 3：實作**

`store.go` 的 `listWorks` 改成收篩選函式，並新增取置頂的查詢：

```go
// listWorks 回傳設計師沒置頂的作品，新的在前，最多 limit 個；hasCursor 時只回傳 (created_at, id) 小於 (before, beforeID) 的。
// where 加上篩選條件。
func (s *store) listWorks(ctx context.Context, designerID uuid.UUID, where func(*bun.SelectQuery) *bun.SelectQuery, hasCursor bool, before time.Time, beforeID uuid.UUID, limit int) ([]Work, error) {
	var works []Work
	q := where(s.db.NewSelect().Model(&works).Where("designer_id = ?", designerID).Where("pinned_at IS NULL"))
	if hasCursor {
		q = q.Where("(created_at, id) < (?, ?)", before, beforeID)
	}
	err := q.OrderExpr("created_at DESC, id DESC").Limit(int64(limit)).Scan(ctx)
	return works, err
}

// pinnedWorks 回傳設計師置頂的作品，後置頂的在前。
func (s *store) pinnedWorks(ctx context.Context, designerID uuid.UUID, where func(*bun.SelectQuery) *bun.SelectQuery) ([]Work, error) {
	var works []Work
	err := where(s.db.NewSelect().Model(&works).Where("designer_id = ?", designerID).Where("pinned_at IS NOT NULL")).
		OrderExpr("pinned_at DESC, id DESC").Scan(ctx)
	return works, err
}
```

`service_query.go`：

```go
func filterWhere(f MyWorkFilter) (func(*bun.SelectQuery) *bun.SelectQuery, error) {
	switch f {
	case FilterAll:
		return func(q *bun.SelectQuery) *bun.SelectQuery { return q }, nil
	case FilterPublished:
		return publicWorks, nil
	case FilterUnlisted:
		return func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Where("status = ?", StatusPublished).Where("unlisted_at IS NOT NULL")
		}, nil
	case FilterHidden:
		return func(q *bun.SelectQuery) *bun.SelectQuery { return q.Where("status = ?", StatusHidden) }, nil
	default:
		return nil, ErrInvalidFilter
	}
}
```

`ListMine` 用 `filterWhere(filter)`，`ListPublished` 用 `publicWorks`，兩者呼叫改寫後的 `listPage(ctx, designerID, cursor, where)`：cursor 空字串時先 `pinnedWorks`，結果放在 `listWorks` 的結果前面；`NextCursor` 只看沒置頂的那部分（和現在一樣用最後一支沒置頂作品的 `CreatedAt, ID`）。`FilterAll` 下的 `ListMine` 會包含 `owner_hidden_at` 有值的作品，和現在一樣（帳號刪除中的人不會呼叫）。

`handler/work.go` 的 `ListMyWorks`：`h.work.ListMine(ctx, userID, work.FilterAll, stringValue(req.Params.Cursor))`。

- [ ] **Step 4：跑測試確認通過**

Run: `cd server && go test ./...`
Expected：全部 PASS。

- [ ] **Step 5：Commit**

```bash
git add server/
git commit -m "Put pinned works first and filter my works"
```

### Task 3：`Update`、`Delete`、`SyncVisibilityArgs`

**Files:**
- Modify: `server/internal/domain/work/service.go`（`CancelUpload` → `Delete`）、`service_hide.go` 或新檔 `service_manage.go`（`Update`）、`service_video.go`（`SyncVisibilityArgs`）、`store.go`、`model.go`（移除 `ErrWorkNotCancellable`）
- Test: `server/internal/domain/work/service_manage_test.go`（新）、`service_test.go`（`TestCancelUpload*` 改成 `Delete` 的測試）
- Modify: `server/internal/worker/work.go`、`work_test.go`；`server/cmd/worker/main.go`
- Modify: `server/internal/handler/work.go`（`CancelMyWork` 改呼叫 `Delete`）

**Interfaces:**
- Consumes: Task 1 的 `Work.UnlistedAt/PinnedAt`、`SyncVisibility`。
- Produces:

```go
type UpdateInput struct {
	Unlisted *bool
	Pinned   *bool
}
func (s *Service) Update(ctx context.Context, designerID, workID uuid.UUID, in UpdateInput) (*Detail, error)
func (s *Service) Delete(ctx context.Context, designerID, workID uuid.UUID) error

// SyncVisibilityArgs 是對齊影片公開狀態的 River 工作參數。
type SyncVisibilityArgs struct {
	WorkID uuid.UUID `json:"work_id"`
}
func (SyncVisibilityArgs) Kind() string { return "work_sync_visibility" }
```

`worker.NewWorkSyncVisibility(workSvc)`：呼叫 `SyncVisibility`；回傳 `ErrWorkNotFound` 時當作完成（回傳 nil）。

- [ ] **Step 1：寫失敗的測試**

`service_manage_test.go`（`countRows` 是 `service_video_test.go` 既有的 helper）：

```go
package work

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func ptr[T any](v T) *T { return &v }

func syncJobs(t *testing.T, s *Service, id uuid.UUID) int {
	t.Helper()
	return countRows(t, s.db, "SELECT count(*) FROM river_job WHERE kind = 'work_sync_visibility' AND args->>'work_id' = ?", id.String())
}

func TestUpdateUnlistPinAndRelist(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me := newDesigner(t, d)
	id := insertWorkRow(t, d, me, "published", time.Now().UTC())

	got, err := s.Update(ctx, me, id, UpdateInput{Pinned: ptr(true)})
	if err != nil || got.Work.PinnedAt == nil || got.Work.UnlistedAt != nil {
		t.Fatalf("pin = %+v, %v", got, err)
	}
	if n := syncJobs(t, s, id); n != 0 {
		t.Errorf("pin queued %d sync jobs, want 0 (visibility unchanged)", n)
	}

	got, err = s.Update(ctx, me, id, UpdateInput{Unlisted: ptr(true)})
	if err != nil || got.Work.UnlistedAt == nil || got.Work.PinnedAt != nil {
		t.Fatalf("unlist = %+v, %v; want unlisted and unpinned", got, err)
	}
	if n := syncJobs(t, s, id); n != 1 {
		t.Errorf("unlist queued %d sync jobs, want 1", n)
	}

	got, err = s.Update(ctx, me, id, UpdateInput{Unlisted: ptr(false)})
	if err != nil || got.Work.UnlistedAt != nil {
		t.Fatalf("relist = %+v, %v", got, err)
	}
	if n := syncJobs(t, s, id); n != 2 {
		t.Errorf("relist queued %d sync jobs in total, want 2", n)
	}
}

func TestUpdateRejects(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC()
	published := insertWorkRow(t, d, me, "published", now)
	for _, status := range []string{"processing", "failed", "hidden"} {
		id := insertWorkRow(t, d, me, status, now)
		if _, err := s.Update(ctx, me, id, UpdateInput{Pinned: ptr(true)}); !errors.Is(err, ErrWorkStatusConflict) {
			t.Errorf("%s: error = %v, want ErrWorkStatusConflict", status, err)
		}
	}
	if _, err := s.Update(ctx, me, published, UpdateInput{Unlisted: ptr(true), Pinned: ptr(true)}); !errors.Is(err, ErrWorkStatusConflict) {
		t.Errorf("unlist and pin: error = %v, want ErrWorkStatusConflict", err)
	}
	if _, err := s.Update(ctx, other, published, UpdateInput{Pinned: ptr(true)}); !errors.Is(err, ErrWorkNotFound) {
		t.Errorf("other designer: error = %v, want ErrWorkNotFound", err)
	}
}

func TestDeleteAnyStatusQueuesVideoDeletion(t *testing.T) {
	s, d, _ := newTestService(t)
	ctx := context.Background()
	me, other := newDesigner(t, d), newDesigner(t, d)
	now := time.Now().UTC()
	for _, status := range []string{"processing", "failed", "published", "hidden"} {
		id := insertWorkRow(t, d, me, status, now)
		var videoID string
		if err := d.Bun().QueryRowContext(ctx, "SELECT video_id FROM works WHERE id = ?", id).Scan(&videoID); err != nil {
			t.Fatal(err)
		}
		if err := s.Delete(ctx, other, id); !errors.Is(err, ErrWorkNotFound) {
			t.Errorf("%s: other designer error = %v, want ErrWorkNotFound", status, err)
		}
		if err := s.Delete(ctx, me, id); err != nil {
			t.Fatalf("%s: Delete() error = %v", status, err)
		}
		if n := countRows(t, d, "SELECT count(*) FROM works WHERE id = ?", id); n != 0 {
			t.Errorf("%s: work still exists", status)
		}
		if n := countRows(t, d, "SELECT count(*) FROM river_job WHERE kind = 'work_delete_video' AND args->>'video_id' = ?", videoID); n != 1 {
			t.Errorf("%s: queued %d delete jobs, want 1", status, n)
		}
	}
}
```

（`countRows` 的參數型別以既有 helper 為準，`s.db` 若型別不同改用 `d`。）`service_test.go` 的 `TestCancelUpload*` 四個測試：成功取消改成 `Delete` 並檢查排了 `work_delete_video`；「刪除影片失敗仍刪除作品」刪掉（影片改在工作裡刪）；「已發布不能取消」刪掉（已發布現在可以刪）；「不存在」改成 `Delete` 回 `ErrWorkNotFound`。

`worker/work_test.go`：照既有 `WorkDeleteVideo` 的測試寫 `WorkSyncVisibility`：作品存在時呼叫 `SetPublic`；作品不存在時 `Work()` 回傳 nil。

- [ ] **Step 2：跑測試確認失敗**

Run: `cd server && go test ./internal/domain/work/ ./internal/worker/ -v -run 'Update|Delete|SyncVisibility'`
Expected：編譯失敗（`Update`、`Delete`、`SyncVisibilityArgs` 未定義）。

- [ ] **Step 3：實作**

`service_video.go` 加 `SyncVisibilityArgs`（照 `DeleteVideoArgs` 的寫法和註解：「在改變作品公開狀態的交易裡排，commit 之後由 worker 對齊影片服務」）。

`store.go`：

```go
// updateManaged 寫入 w 的 unlisted_at、pinned_at 和 updated_at。
func (s *store) updateManaged(ctx context.Context, w *Work) error {
	_, err := s.db.NewUpdate().Model(w).Column("unlisted_at", "pinned_at", "updated_at").WherePK().Exec(ctx)
	return err
}
```

（`Work` 若沒有 `UpdatedAt` 欄位，`Column` 去掉 `updated_at`，以 model 為準。）

`service_manage.go`：

```go
package work

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/uptrace/bun"

	"github.com/yongde2900/morrow/server/internal/domain/designer"
)

// UpdateInput 是設計師對自己作品的操作；欄位是 nil 時不改。
type UpdateInput struct {
	Unlisted *bool
	Pinned   *bool
}

// Update 下架、重新上架、置頂自己的作品。只有 published 可以操作，其他狀態回傳 ErrWorkStatusConflict；
// 不是自己的作品回傳 ErrWorkNotFound。下架時同時取消置頂；同時要求下架和置頂回傳 ErrWorkStatusConflict。
// 公開狀態改變時在同一個交易裡排 SyncVisibilityArgs，commit 之後由 worker 對齊影片服務。
func (s *Service) Update(ctx context.Context, designerID, workID uuid.UUID, in UpdateInput) (*Detail, error) {
	if in.Unlisted != nil && *in.Unlisted && in.Pinned != nil && *in.Pinned {
		return nil, ErrWorkStatusConflict
	}
	var w *Work
	err := s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		var err error
		if w, err = st.lockOwnWork(ctx, designerID, workID); err != nil {
			return err
		}
		if w.Status != StatusPublished {
			return ErrWorkStatusConflict
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		wasUnlisted := w.UnlistedAt != nil
		if in.Unlisted != nil {
			w.UnlistedAt = nil
			if *in.Unlisted {
				w.UnlistedAt, w.PinnedAt = &now, nil
			}
		}
		if in.Pinned != nil && w.UnlistedAt == nil {
			w.PinnedAt = nil
			if *in.Pinned {
				w.PinnedAt = &now
			}
		}
		w.UpdatedAt = now
		if err := st.updateManaged(ctx, w); err != nil {
			return err
		}
		if wasUnlisted != (w.UnlistedAt != nil) {
			return s.inserter.InsertTx(ctx, tx, SyncVisibilityArgs{WorkID: w.ID}, nil)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	d, err := s.designer.Designer(ctx, designerID)
	if err != nil {
		return nil, err
	}
	details, err := s.details(ctx, []Work{*w}, map[uuid.UUID]designer.Designer{designerID: *d})
	if err != nil {
		return nil, err
	}
	return &details[0], nil
}

// Delete 刪除自己的作品（任何狀態），在同一個交易裡排 DeleteVideoArgs 刪影片。
// 不是自己的作品回傳 ErrWorkNotFound。moderation 的紀錄不動。
func (s *Service) Delete(ctx context.Context, designerID, workID uuid.UUID) error {
	return s.db.RunInTx(ctx, func(ctx context.Context, tx bun.Tx) error {
		st := s.store.withTx(tx)
		w, err := st.lockOwnWork(ctx, designerID, workID)
		if err != nil {
			return err
		}
		if err := st.deleteWork(ctx, workID); err != nil {
			return err
		}
		return s.inserter.InsertTx(ctx, tx, DeleteVideoArgs{VideoID: w.VideoID}, nil)
	})
}
```

（`river` import 若沒用到就移除；`lockOwnWork` 在 `txStore` 上，`deleteWork` 在 `store` 上——`txStore` 內嵌 `store`，所以 `st.deleteWork` 會跑在交易裡。`Work.UpdatedAt` 的欄位名以 model 為準。）刪掉 `CancelUpload` 和 `model.go` 的 `ErrWorkNotCancellable`（先 `grep -rn "CancelUpload\|ErrWorkNotCancellable" server/` 確認沒有其他呼叫者）。

`worker/work.go`：

```go
// WorkSyncVisibility 讓影片服務的公開狀態符合作品目前的狀態。
type WorkSyncVisibility struct {
	river.WorkerDefaults[work.SyncVisibilityArgs]
	work *work.Service
}

// NewWorkSyncVisibility 建立 WorkSyncVisibility。
func NewWorkSyncVisibility(workSvc *work.Service) *WorkSyncVisibility {
	return &WorkSyncVisibility{work: workSvc}
}

// Work 實作 river.Worker。作品已經刪掉時沒有要對齊的；其他錯誤由 River 重試。
func (w *WorkSyncVisibility) Work(ctx context.Context, job *river.Job[work.SyncVisibilityArgs]) error {
	if err := w.work.SyncVisibility(ctx, job.Args.WorkID); err != nil && !errors.Is(err, work.ErrWorkNotFound) {
		return err
	}
	return nil
}
```

`cmd/worker/main.go` 在 `NewWorkDeleteVideo` 那行下面加 `upstream.AddWorker(workers, worker.NewWorkSyncVisibility(workSvc))`。

`handler/work.go` 的 `CancelMyWork`：`h.work.CancelUpload(...)` 改成 `h.work.Delete(ctx, userID, workID)`。

- [ ] **Step 4：跑測試確認通過**

Run: `cd server && go vet ./... && go test ./...`
Expected：全部 PASS（`cmd/worker/main_test.go` 若檢查註冊的 worker 數量，照新的數量更新）。

- [ ] **Step 5：Commit**

```bash
git add server/
git commit -m "Let designers unlist, relist, pin and delete their works"
```

### Task 4：API、handler、文件

**Files:**
- Modify: `api/openapi.yaml`；Regenerate：`make gen`
- Modify: `server/internal/handler/work.go`
- Test: `server/internal/handler/work_test.go`
- Modify: `docs/tech-stack.md`（11b 那一列不改狀態；`work` 狀態說明若有寫到可見性，補上 `unlisted_at`、`pinned_at`）

**Interfaces:**
- Consumes: Task 2 的 `ListMine(…, MyWorkFilter, …)`，Task 3 的 `Update`、`Delete`。
- Produces（給 App PR）：`GET /v1/me/works?filter=published|unlisted|hidden`、`PATCH /v1/me/works/{workId}`（operationId `updateMyWork`，body `WorkUpdate { unlisted?, pinned? }`，回 200 `Work`）、`DELETE /v1/me/works/{workId}`（operationId 仍是 `cancelMyWork`）任何狀態都能刪、`Work.unlisted`、`Work.pinned`（不設必填（App 的測試 fixture 是型別化的，設必填會讓 server PR 破壞 App typecheck），server 一律回傳；App 端用 `work.unlisted === true` / `work.pinned === true` 判斷）。orval 產生 `useUpdateMyWork`、`useCancelMyWork`、`ListMyWorksParams.filter`、`MyWorkFilter`。

- [ ] **Step 1：寫失敗的 handler 測試**

`work_test.go`（`registerDesigner`、`createWork`、`publishWork`、`workID`、`call`、`wantProblem`、`registerUserWith` 是既有 helper）：

```go
func TestManageMyWork(t *testing.T) {
	env := newEnv(t)
	authorization, userID := registerDesigner(t, env.srv, env.designers)
	other := registerUserWith(t, env.srv, "other@example.com")
	created := createWork(t, env.srv, authorization, validWork)
	publishWork(t, env, created)
	id := workID(created)
	path := "/v1/me/works/" + id

	pinned := call(t, env.srv, http.MethodPatch, path, authorization, `{"pinned":true}`)
	if pinned.status != http.StatusOK || pinned.body["pinned"] != true || pinned.body["unlisted"] != false {
		t.Fatalf("pin: %d %v", pinned.status, pinned.body)
	}
	unlisted := call(t, env.srv, http.MethodPatch, path, authorization, `{"unlisted":true}`)
	if unlisted.status != http.StatusOK || unlisted.body["unlisted"] != true || unlisted.body["pinned"] != false ||
		unlisted.body["playbackUrl"] != "https://video.example.com/signed/video-1/manifest.m3u8" {
		t.Fatalf("unlist: %d %v", unlisted.status, unlisted.body)
	}
	if list := call(t, env.srv, http.MethodGet, "/v1/designers/"+userID+"/works", other, ""); len(list.body["items"].([]any)) != 0 {
		t.Fatalf("public list after unlist = %v", list.body)
	}
	wantProblem(t, call(t, env.srv, http.MethodGet, "/v1/works/"+id, other, ""), http.StatusNotFound, "WORK_NOT_FOUND")
	if mine := call(t, env.srv, http.MethodGet, "/v1/me/works?filter=unlisted", authorization, ""); len(mine.body["items"].([]any)) != 1 {
		t.Fatalf("filter=unlisted = %v", mine.body)
	}
	if mine := call(t, env.srv, http.MethodGet, "/v1/me/works?filter=published", authorization, ""); len(mine.body["items"].([]any)) != 0 {
		t.Fatalf("filter=published = %v", mine.body)
	}
	wantProblem(t, call(t, env.srv, http.MethodPatch, path, other, `{"pinned":true}`), http.StatusNotFound, "WORK_NOT_FOUND")
	wantProblem(t, call(t, env.srv, http.MethodPatch, path, authorization, `{"unlisted":true,"pinned":true}`), http.StatusConflict, "WORK_STATUS_CONFLICT")

	deleted := call(t, env.srv, http.MethodDelete, path, authorization, "")
	if deleted.status != http.StatusNoContent {
		t.Fatalf("delete: %d %v", deleted.status, deleted.body)
	}
	wantProblem(t, call(t, env.srv, http.MethodDelete, path, authorization, ""), http.StatusNotFound, "WORK_NOT_FOUND")
}
```

既有 `TestCancelMyWork` 的「已發布不能取消 → 409 WORK_NOT_CANCELLABLE」那行改成「已發布也能刪 → 204」。既有檢查 `Work` 回應的測試（例如 `TestPublishedWorkIsVisible` 用 `reflect.DeepEqual` 比對清單和單支）不用改，但若有逐一列出欄位的斷言，補上 `unlisted`、`pinned` 為 `false`。`TestEveryBearerOperationRejectsMissingToken` 會自動涵蓋新的 `PATCH`。

- [ ] **Step 2：改規格**

`api/openapi.yaml`：
- `/v1/me/works` 的 `get.parameters` 加：

```yaml
        - name: filter
          in: query
          required: false
          description: 不帶時是全部
          schema:
            $ref: "#/components/schemas/MyWorkFilter"
```

- `/v1/me/works/{workId}` 加 `patch`（照 spec 的 YAML：operationId `updateMyWork`、tags `[work]`、summary「下架、重新上架、置頂自己的作品」、description「只有已發布的作品可以操作，否則回 409 WORK_STATUS_CONFLICT；下架時同時取消置頂。」、bearerAuth、body `WorkUpdate`、200 回 `Work`、default `Problem`）；`delete` 的 summary 改成「刪除自己的作品」、description「任何狀態都能刪；影片會在背景刪除。」，operationId 不改。
- `components.schemas` 加 `MyWorkFilter`（`enum: [published, unlisted, hidden]`，description「published 是顧客看得到的；unlisted 是自己下架的；hidden 是被管理員下架的」）和 `WorkUpdate`（`unlisted`、`pinned` 兩個可省略的 boolean）。
- `Work.required` 不加 `unlisted`、`pinned`（不設必填（App 的測試 fixture 是型別化的，設必填會讓 server PR 破壞 App typecheck），server 一律回傳）；`properties` 加：

```yaml
        unlisted:
          type: boolean
          description: 設計師自己下架；只有已發布的作品可能是 true，顧客看不到
        pinned:
          type: boolean
          description: 置頂；只有已發布的作品可能是 true
```

- `Work.coverUrl`、`playbackUrl` 的說明改成「顧客看得到時是公開網址；已下架或被管理員下架時只有設計師本人拿得到，是 6 小時後失效的簽章網址；其他狀態沒有」。

Run: `make gen`

- [ ] **Step 3：跑測試確認失敗**

Run: `cd server && go test ./internal/handler/ -run 'TestManageMyWork|TestCancelMyWork' -v`
Expected：編譯失敗（`*Handler` 沒有 `UpdateMyWork`）。

- [ ] **Step 4：實作 handler**

```go
func (h *Handler) UpdateMyWork(ctx context.Context, req gen.UpdateMyWorkRequestObject) (gen.UpdateMyWorkResponseObject, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}
	workID, err := uuid.Parse(req.WorkId)
	if err != nil {
		return nil, work.ErrWorkNotFound
	}
	detail, err := h.work.Update(ctx, userID, workID, work.UpdateInput{Unlisted: req.Body.Unlisted, Pinned: req.Body.Pinned})
	if err != nil {
		return nil, err
	}
	return gen.UpdateMyWork200JSONResponse(h.toWork(*detail)), nil
}
```

`ListMyWorks`：

```go
	var filter work.MyWorkFilter
	if req.Params.Filter != nil {
		filter = work.MyWorkFilter(*req.Params.Filter)
	}
	page, err := h.work.ListMine(ctx, userID, filter, stringValue(req.Params.Cursor))
```

`toWork` 加 `Unlisted: w.UnlistedAt != nil, Pinned: w.PinnedAt != nil`。產生的型別名稱以 `server/internal/api/gen/` 為準。

- [ ] **Step 5：跑全部驗證**

Run（repo 根目錄）：`make check-gen && make test && make breaking`
Expected：全部通過；沒有 breaking change。

- [ ] **Step 6：Commit**

```bash
git add api/openapi.yaml server/ apps/mobile/src/api/gen/ docs/tech-stack.md
git commit -m "Add the work management API"
```

---

# Part 2：App（分支 `feat/work-manage-app`）

server PR 開出、CI 通過之後才開始。開分支前確認 #30、#31 是否已合併：
- 都已合併：`git worktree add .worktrees/work-manage-app -b feat/work-manage-app feat/work-manage`（`feat/work-manage` 屆時要先 rebase 到 main）。
- 還沒合併：從 `feat/signed-urls-app` 開 `feat/work-manage-app`，再 `git merge feat/work-manage`；PR 的 base 設成 `feat/work-manage`，#31 合併前 diff 會暫時多出 #31 的改動。

### Task 5：作品格、播放頁、影片流分辨兩種下架和置頂

**Files:**
- Modify: `apps/mobile/src/features/work/components/WorkGrid.tsx`、`WorkGrid.test.tsx`
- Modify: `apps/mobile/src/features/work/components/WorkPlayer.tsx`、`WorkPlayer.test.tsx`
- Create: `apps/mobile/src/features/work/visibility.ts`、`visibility.test.ts`
- Modify: `apps/mobile/src/app/designers/[id]/index.tsx`、`apps/mobile/src/app/designers/[id]/works.tsx`

**Interfaces:**
- Produces:

```ts
// features/work/visibility.ts
import type { Work } from '@/api/gen/models';

export type Visibility = 'public' | 'unlisted' | 'hidden' | 'processing' | 'failed';

// visibility 是作品對顧客的狀態：public 是顧客看得到；unlisted 是自己下架；hidden 是被管理員下架。
export const visibility = (work: Pick<Work, 'status' | 'unlisted'>): Visibility =>
  work.status === 'published' ? (work.unlisted === true ? 'unlisted' : 'public') : work.status;

export const visibilityLabel: Record<Visibility, string> = {
  public: '已發布',
  unlisted: '已下架',
  hidden: '被管理員下架',
  processing: '處理中',
  failed: '處理失敗',
};
```

（`work.status` 的型別若含 `published` 以外、`Visibility` 沒列的值，typecheck 會擋；照產生的 `WorkStatus` 調整。）

- [ ] **Step 1：寫失敗的測試**

`visibility.test.ts`：四種組合（published/unlisted false → public、published/unlisted true → unlisted、hidden → hidden、processing → processing）和 `visibilityLabel` 的五個文字。

`WorkGrid.test.tsx`（`base` fixture 可以補上 `unlisted: false, pinned: false`；App 端一律用 `work.unlisted === true` / `work.pinned === true` 判斷，`visibility` 和 `pinned` 的判斷照此寫）：
- 置頂的作品有「置頂」標記（自己和別人的格子都有）。
- 自己的頁面：`unlisted: true` 的卡片標「已下架」、半透明封面、無障礙名稱「已下架：<描述>」、可以點；`status: 'hidden'` 的卡片標「被管理員下架」和原因、無障礙名稱「被管理員下架：<描述>」。
- 既有「已下架」的測試（11a 寫的，`status: 'hidden'`）改成期待「被管理員下架」。

`WorkPlayer.test.tsx`：`unlisted: true` 顯示「已下架，顧客看不到這支作品」、沒有原因；`status: 'hidden'` 顯示「被管理員下架，顧客看不到這支作品」和原因；既有 11a 的 hidden 測試改成新文字。

- [ ] **Step 2：跑測試確認失敗**

Run: `cd apps/mobile && pnpm jest src/features/work`
Expected：FAIL。

- [ ] **Step 3：實作**

- `WorkGrid` 的 `Tile`：用 `visibility(work)`；可以點的是 `public`、`unlisted`、`hidden`；`unlisted`、`hidden` 用半透明封面；狀態文字用 `visibilityLabel`（`public` 不顯示文字）；`hidden` 下面顯示 `hiddenReason`；無障礙名稱 `public` 是描述，其他是 `${visibilityLabel[v]}：${描述}`。`pinned` 時左上角加：

```tsx
        {work.pinned === true ? (
          <View style={styles.pin}>
            <Text style={styles.pinText}>置頂</Text>
          </View>
        ) : null}
```

```ts
  pin: { position: 'absolute', top: 6, left: 6, paddingHorizontal: 6, paddingVertical: 2, borderRadius: 4, backgroundColor: colors.accent },
  pinText: { fontFamily: fonts.bold, fontSize: 10, color: colors.onAccent },
```

- `WorkPlayer` 的提示：`visibility(work)` 是 `unlisted` 時標題「已下架，顧客看不到這支作品」；`hidden` 時標題「被管理員下架，顧客看不到這支作品」和原因。
- `app/designers/[id]/index.tsx` 的 `openWork`：`visibility(work) === 'public'` 才進影片流，其他開 `/works/{id}`。`app/designers/[id]/works.tsx` 的影片流篩選改成 `visibility(work) === 'public'`。

- [ ] **Step 4：跑測試確認通過**

Run: `cd apps/mobile && pnpm jest src/features/work src/__tests__ && pnpm typecheck && pnpm lint`
Expected：PASS（`__tests__` 裡 11a 的整合測試若斷言「已下架，顧客看不到」而資料是 `status: 'hidden'`，改成新文字）。

- [ ] **Step 5：Commit**

```bash
git add apps/mobile/src
git commit -m "Tell unlisted and hidden works apart and mark pinned works"
```

### Task 6：作品管理的資料 hook

**Files:**
- Create: `apps/mobile/src/features/work/hooks/useManageWorks.ts`、`useManageWorks.test.tsx`

**Interfaces:**
- Consumes: orval 的 `listMyWorks`、`getListMyWorksQueryKey`、`getListDesignerWorksQueryKey`、`useUpdateMyWork`、`useCancelMyWork`、`MyWorkFilter`。
- Produces:

```ts
export type ManageFilter = MyWorkFilter | 'all';
export const useManagedWorks = (filter: ManageFilter): { works: Work[]; fetchNextPage; hasNextPage; isFetchingNextPage; isLoading; isError };
export const useWorkActions = (designerId: string): {
  update: ReturnType<typeof useUpdateMyWork<ApiError>>;
  remove: ReturnType<typeof useCancelMyWork<ApiError>>;
};
export const workActionError = (error: unknown): string; // WORK_STATUS_CONFLICT → 作品狀態已經改變，請重新整理；WORK_NOT_FOUND → 這支作品已經不存在；其他 → 操作失敗，請稍後再試
```

`useManagedWorks` 照 `useWorkList` 的寫法用 `useInfiniteQuery`：query key 是 `[...getListMyWorksQueryKey(filter === 'all' ? undefined : { filter }), 'infinite']`，`queryFn` 呼叫 `listMyWorks({ filter, cursor })`（`all` 時不帶 `filter`）。`useWorkActions` 的兩個 mutation 成功後都 `invalidateQueries({ queryKey: getListMyWorksQueryKey() })`（prefix 失效，涵蓋所有篩選和 `useWorkList` 的自己頁面）和 `getListDesignerWorksQueryKey(designerId)`。

- [ ] **Step 1：寫失敗的測試**

照 `useWorkList.test.tsx` 的寫法 mock `fetch`：
- `useManagedWorks('unlisted')` 打的網址含 `filter=unlisted`；`'all'` 不含 `filter`。
- `useWorkActions(me).update.mutate({ workId, data: { pinned: true } })` 送 `PATCH /v1/me/works/<id>`，成功後 `/v1/me/works` 的快取被標成 stale（`queryClient.getQueryState(key)?.isInvalidated === true`）。
- `remove.mutate({ workId })` 送 `DELETE`，成功後一樣失效。
- `workActionError` 三種訊息。

- [ ] **Step 2：跑測試確認失敗** — `cd apps/mobile && pnpm jest src/features/work/hooks/useManageWorks`，FAIL（模組不存在）。

- [ ] **Step 3：實作**（照上面的 Interfaces；orval 產生的 mutation 變數形狀以 `src/api/gen/endpoints/work/work.ts` 為準）。

- [ ] **Step 4：跑測試確認通過** — `pnpm jest src/features/work && pnpm typecheck && pnpm lint`。

- [ ] **Step 5：Commit** — `git commit -m "Add hooks for managing works"`。

### Task 7：作品管理清單和操作選單元件

**Files:**
- Create: `apps/mobile/src/features/work/components/ManageWorkList.tsx`、`ManageWorkList.test.tsx`
- Create: `apps/mobile/src/features/work/components/WorkActionSheet.tsx`、`WorkActionSheet.test.tsx`

**Interfaces:**
- Consumes: Task 5 的 `visibility`、`visibilityLabel`；Task 6 的 `ManageFilter`、`workActionError`。
- Produces:

```ts
// ManageWorkList 是 D4 的清單：篩選鈕、每一列、空狀態、載入下一頁。不呼叫 API。
type ManageWorkListProps = {
  filter: ManageFilter;
  onChangeFilter: (filter: ManageFilter) => void;
  works: Work[];
  isLoading: boolean;
  onEndReached: () => void;
  onOpenActions: (work: Work) => void;
  onUpload: () => void;
};

// WorkActionSheet 是一支作品的操作選單（底部面板，做法和 ServicePickerSheet 一樣）。不呼叫 API。
type WorkActionSheetProps = {
  work: Work;
  pending: boolean;
  error?: string;
  onPin: (pinned: boolean) => void;
  onUnlist: (unlisted: boolean) => void;
  onDelete: () => void; // 已經確認過才呼叫
  onClose: () => void;
};
```

- [ ] **Step 1：寫失敗的測試**

`ManageWorkList.test.tsx`：
- 四個篩選鈕「全部」「已發布」「已下架」「被管理員下架」，按「已下架」呼叫 `onChangeFilter('unlisted')`；選中的鈕 `accessibilityState.selected === true`。
- 每一列顯示描述（沒有時「作品」）、「關聯服務：<名稱>」（沒有服務時沒有這行）、`#標籤` 以空白分隔、置頂時「置頂」、狀態標籤用 `visibilityLabel`；`unlisted`、`hidden` 的縮圖不透明度 0.45；處理中沒有縮圖。
- 按「更多操作：<描述>」呼叫 `onOpenActions(work)`。
- `filter === 'all'` 且沒有作品：「這裡還沒有作品」和「上傳第一支作品」（按了呼叫 `onUpload`）；其他篩選沒有作品：「沒有符合的作品」、沒有上傳按鈕。
- 清單捲到底呼叫 `onEndReached`（用 `FlatList` 的 `onEndReached`，測試用 `fireEvent(list, 'onEndReached')`）。

`WorkActionSheet.test.tsx`：
- 公開、沒置頂：有「置頂到個人頁最前面」（呼叫 `onPin(true)`）、「下架（顧客暫時看不到）」（`onUnlist(true)`）、「刪除作品」。
- 公開、已置頂：「取消置頂」（`onPin(false)`）。
- 已下架：只有「重新上架」（`onUnlist(false)`）和「刪除作品」。
- 被管理員下架：「下架原因：<原因>」，沒有置頂和上架選項，有「刪除作品」。
- 處理中、處理失敗：只有「刪除作品」。
- 「刪除作品」先跳確認：`jest.spyOn(Alert, 'alert')`，確認標題「刪除這支作品？」、內容「刪除後無法復原，影片也會一起刪除。」、按鈕「取消」「刪除」（`style: 'destructive'`）；呼叫第二個按鈕的 `onPress` 後才呼叫 `onDelete`。
- `pending` 時按鈕停用；`error` 顯示在選單裡（`accessibilityRole="alert"`）。
- 標題是描述；副標「<visibilityLabel> · 關聯服務：<名稱>」，沒有服務時只有狀態。

- [ ] **Step 2：跑測試確認失敗** — `pnpm jest src/features/work/components/ManageWorkList src/features/work/components/WorkActionSheet`，FAIL。

- [ ] **Step 3：實作**

- `ManageWorkList`：`FlatList`（`onEndReachedThreshold={0.5}`），`ListHeaderComponent` 放篩選鈕（橫向排列；選中：`backgroundColor: colors.ink`、文字 `colors.onAccent`；沒選中：`colors.surface` 底、`colors.border` 框、`colors.ink` 字——畫布 D4）。每一列：左邊 56×100 的縮圖（`coverUrl`，`unlisted`/`hidden` 加 `opacity: 0.45`），中間描述（粗體）、服務、標籤（`colors.muted`）、「置頂」標記（`colors.accent`），右邊狀態標籤（公開：`colors.chip` 底 `colors.accent` 字；其他：`colors.divider` 底 `colors.muted` 字）和「⋯」按鈕（`accessibilityLabel` `更多操作：<描述>`，「⋯」對 VoiceOver 隱藏）。
- `WorkActionSheet`：照 `ServicePickerSheet` 的結構（疊在畫面上的半透明背景、`SlideInDown` 的底部面板、安全區域），選項用一致的列樣式；「刪除作品」用 `colors.error`。確認框：

```ts
Alert.alert('刪除這支作品？', '刪除後無法復原，影片也會一起刪除。', [
  { text: '取消', style: 'cancel' },
  { text: '刪除', style: 'destructive', onPress: onDelete },
]);
```

- [ ] **Step 4：跑測試確認通過** — `pnpm jest src/features/work && pnpm typecheck && pnpm lint`。

- [ ] **Step 5：Commit** — `git commit -m "Add the work management list and action sheet"`。

### Task 8：作品管理頁、入口、整合測試

**Files:**
- Create: `apps/mobile/src/app/designer/works.tsx`
- Modify: `apps/mobile/src/app/_layout.tsx`（已登入的那一組加 `designer/works`）
- Modify: `apps/mobile/src/features/work/components/WorkGrid.tsx`、`WorkGrid.test.tsx`（`isOwner` 時「上傳作品」旁加「管理作品」，新 prop `onManage: () => void`）
- Modify: `apps/mobile/src/app/designers/[id]/index.tsx`（傳 `onManage={() => router.push('/designer/works')}`）
- Create: `apps/mobile/src/__tests__/work-manage.test.tsx`
- Modify: `docs/tech-stack.md`（11b 狀態填「已完成」）

**Interfaces:**
- Consumes: Task 6 的 `useManagedWorks`、`useWorkActions`、`workActionError`；Task 7 的 `ManageWorkList`、`WorkActionSheet`；既有的 `useCurrentUser`、`BackButton`。

- [ ] **Step 1：寫失敗的測試**

`WorkGrid.test.tsx`：`isOwner` 時有「管理作品」按鈕，按了呼叫 `onManage`；別人的頁面沒有。

`__tests__/work-manage.test.tsx`（照 `designer-page-flow.test.tsx` 的寫法 mock `fetch`，依 method 和路徑回應，並記錄收到的請求）：
1. 自己的設計師頁 → 按「管理作品」→ 看到作品管理頁和兩支已發布作品。
2. 按第二支的「更多操作」→「置頂到個人頁最前面」→ 送出 `PATCH /v1/me/works/<id>`、body `{"pinned":true}`；假後端之後的 `/v1/me/works` 和 `/v1/designers/<me>/works` 把這支排第一、`pinned: true` → 返回設計師頁，第一格是這支、有「置頂」標記。
3. 回作品管理頁 → 按「更多操作」→「下架（顧客暫時看不到）」→ 送出 `{"unlisted":true}` → 選「已下架」篩選，請求帶 `filter=unlisted`，看到這支。
4. 「刪除作品」→ 確認框按「刪除」（`Alert.alert` 的 spy 呼叫 destructive 按鈕的 `onPress`）→ 送出 `DELETE /v1/me/works/<id>`。

- [ ] **Step 2：跑測試確認失敗** — `pnpm jest src/__tests__/work-manage src/features/work/components/WorkGrid`，FAIL。

- [ ] **Step 3：實作**

`app/designer/works.tsx`：

```tsx
import { useRouter } from 'expo-router';
import { useState } from 'react';
import { StyleSheet, Text, View, Pressable } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import type { Work } from '@/api/gen/models';
import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { ManageWorkList } from '@/features/work/components/ManageWorkList';
import { WorkActionSheet } from '@/features/work/components/WorkActionSheet';
import { type ManageFilter, useManagedWorks, useWorkActions, workActionError } from '@/features/work/hooks/useManageWorks';
import { BackButton } from '@/ui/BackButton';
import { colors, fonts } from '@/ui/theme';

export default function ManageWorksScreen() {
  const router = useRouter();
  const insets = useSafeAreaInsets();
  const { user } = useCurrentUser();
  const [filter, setFilter] = useState<ManageFilter>('all');
  const [selected, setSelected] = useState<Work>();
  const list = useManagedWorks(filter);
  const { update, remove } = useWorkActions(user?.id ?? '');
  const pending = update.isPending || remove.isPending;
  const error = update.error ?? remove.error;

  const close = () => {
    setSelected(undefined);
    update.reset();
    remove.reset();
  };
  const run = (action: () => Promise<unknown>) => {
    action().then(close, () => undefined); // 失敗時選單留著顯示錯誤
  };

  return (
    <View style={[styles.screen, { paddingTop: insets.top }]}>
      <View style={styles.header}>
        <BackButton onPress={() => (router.canGoBack() ? router.back() : router.replace('/'))} />
        <Text accessibilityRole="header" style={styles.title}>
          作品管理
        </Text>
        <Pressable accessibilityRole="button" style={styles.upload} onPress={() => router.push('/works/new')}>
          <Text style={styles.uploadText}>上傳</Text>
        </Pressable>
      </View>
      <ManageWorkList
        filter={filter}
        onChangeFilter={setFilter}
        works={list.works}
        isLoading={list.isLoading}
        onEndReached={() => list.hasNextPage && !list.isFetchingNextPage && list.fetchNextPage()}
        onOpenActions={setSelected}
        onUpload={() => router.push('/works/new')}
      />
      {selected ? (
        <WorkActionSheet
          work={selected}
          pending={pending}
          error={error ? workActionError(error) : undefined}
          onPin={(pinned) => run(() => update.mutateAsync({ workId: selected.id, data: { pinned } }))}
          onUnlist={(unlisted) => run(() => update.mutateAsync({ workId: selected.id, data: { unlisted } }))}
          onDelete={() => run(() => remove.mutateAsync({ workId: selected.id }))}
          onClose={close}
        />
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ground },
  header: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingHorizontal: 24, paddingBottom: 8 },
  title: { fontFamily: fonts.bold, fontSize: 20, color: colors.ink },
  upload: { height: 36, paddingHorizontal: 16, borderRadius: 18, backgroundColor: colors.accent, alignItems: 'center', justifyContent: 'center' },
  uploadText: { fontFamily: fonts.bold, fontSize: 14, color: colors.onAccent },
});
```

（mutation 變數形狀 `{ workId, data }` 以 orval 產生的為準。`list.fetchNextPage()` 回傳 Promise，用 `void` 包起來避免 lint 錯誤。）

`_layout.tsx`：已登入的那一組在 `designer/services` 後面加 `<Stack.Screen name="designer/works" />`。

`WorkGrid`：`isOwner` 時「上傳作品」按鈕旁加同樣樣式的「管理作品」按鈕（兩顆並排，各佔一半寬），按了呼叫 `onManage`；只有空狀態時維持只有「上傳第一支作品」。

`docs/tech-stack.md`：11b 那一列狀態填「已完成」。

- [ ] **Step 4：跑全部驗證**

Run（repo 根目錄）：`make db-up && make check-gen && make test && pnpm --filter mobile lint`
Expected：全部通過。

- [ ] **Step 5：Commit** — `git commit -m "Add the work management screen and its entry"`。

- [ ] **Step 6：實機確認（協調者或使用者）**

下架、重新上架、置頂、刪除各做一次；另一個帳號確認下架的作品看不到、重新上架後看得到、置頂的排第一；刪除後設計師頁和作品管理頁都沒有這支。

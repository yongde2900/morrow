# 外鍵規則掃描與 account 參與者清單 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 用一個掃描 Postgres catalog 的測試守住外鍵規則，並把 account 的三份領域清單合成一份。

**Architecture:** `migrations_test.go` 新增 `TestForeignKeyRules`，對照 `tableDomains`、`deleteActions` 兩張表檢查所有外鍵，取代逐表手寫的斷言。`flow/account` 用 account 自己定義的 `userData` interface 和一份依依賴方向排序的 `participants` 清單，hide、unhide 照順序呼叫，刪除倒過來呼叫。

**Tech Stack:** Go、bun、Postgres 18 catalog（`pg_constraint`、`pg_index`、`pg_tables`）。

Spec：`docs/superpowers/specs/2026-12-29-schema-account-design.md`。

## Global Constraints

- 只改 server 端：`server/db/migrations/migrations_test.go`、`server/internal/flow/account/account.go`（必要時 `account_test.go`）、`CLAUDE.md`「資料庫」一節，以及這份計畫。
- 不改 migration、不改 `api/openapi.yaml`、不改產生的程式碼。
- 外鍵檢查：外鍵欄位（`conkey`）要剛好是某個索引的前 n 個欄位（不看順序）；跨領域的外鍵動作只能是 `a`（NO ACTION）或 `n`（SET NULL）；動作不是 `a` 的外鍵都要列在 `deleteActions`，而且動作一致。
- `tableDomains` 和 catalog 的 `public` 表雙向一致；`deleteActions` 列的外鍵都要存在。
- 所有違反都用 `t.Errorf` 回報，不在第一個違反就停；訊息寫出外鍵名稱、子表、父表和違反的規則。
- `account.NewService` 的簽名不變。`participants` 依領域依賴方向排序，被依賴的在前：`designer`、`work`。
- commit 訊息只寫變更內容，不加署名行；不要 amend。

---

### Task 1: 外鍵規則掃描測試

**Files:**
- Modify: `server/db/migrations/migrations_test.go`
- Modify: `CLAUDE.md`（「資料庫」的外鍵規則）

**Interfaces:**
- Consumes: `dbtest.New(t)`（測試資料庫已套用所有 migration）。
- Produces: `TestForeignKeyRules`、package 變數 `tableDomains`、`deleteActions`。

- [ ] **Step 1: 寫測試**

在 `migrations_test.go` 加入下面的程式（放在原本 `TestUserForeignKeysDoNotCascade` 的位置）。`tableDomains` 要列出測試資料庫 `public` schema 的每一張表；下面是開發資料庫看到的表，測試資料庫若多出 River 的表（例如 `river_client`、`river_client_queue`），照測試的失敗訊息補上，標成 `platform`。River 自己的外鍵如果不是 NO ACTION，也照失敗訊息加進 `deleteActions`。

```go
// tableDomains 是每張表所屬的領域，用來判斷外鍵是不是跨領域；不屬於任何領域的表標成 platform。
// 新增資料表時要加進來。
var tableDomains = map[string]string{
	"users":                 "auth",
	"designer_applications": "designer",
	"designers":             "designer",
	"designer_services":     "designer",
	"works":                 "work",
	"style_categories":      "work",
	"style_tags":            "work",
	"moderation_actions":    "moderation",
	"bun_migrations":        "platform",
	"bun_migration_locks":   "platform",
	"river_job":             "platform",
	"river_leader":          "platform",
	"river_migration":       "platform",
	"river_notification":    "platform",
	"river_queue":           "platform",
	"spatial_ref_sys":       "platform",
}

// deleteActions 列出 ON DELETE 不是 NO ACTION 的外鍵和它的 confdeltype（c：CASCADE、n：SET NULL）。
// 新的 CASCADE 或 SET NULL 要明確加進來。
var deleteActions = map[string]string{
	// 服務項目離開設計師就沒有意義。
	"designer_services_designer_id_fkey": "c",
	// 服務刪掉時作品保留。
	"works_service_id_fkey": "n",
}

// 外鍵規則見 CLAUDE.md「資料庫」：外鍵欄位要有索引，跨領域的外鍵不 cascade。
func TestForeignKeyRules(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	var tables []string
	if err := d.Bun().NewRaw("SELECT tablename FROM pg_tables WHERE schemaname = 'public'").Scan(ctx, &tables); err != nil {
		t.Fatal(err)
	}
	existing := map[string]bool{}
	for _, table := range tables {
		existing[table] = true
		if _, ok := tableDomains[table]; !ok {
			t.Errorf("table %s is not in tableDomains; add it with its domain", table)
		}
	}
	for table := range tableDomains {
		if !existing[table] {
			t.Errorf("tableDomains lists %s, which does not exist", table)
		}
	}

	// indexed：某個索引的前 n 個欄位剛好是外鍵的 n 個欄位（不看順序）。indkey 轉成陣列後從 0 開始。
	var fks []struct {
		Name    string
		Child   string
		Parent  string
		Action  string
		Indexed bool
	}
	err := d.Bun().NewRaw(`SELECT c.conname AS name,
			c.conrelid::regclass::text AS child,
			c.confrelid::regclass::text AS parent,
			c.confdeltype AS action,
			EXISTS (SELECT 1 FROM pg_index i
				WHERE i.indrelid = c.conrelid
				AND (i.indkey::int2[])[0:cardinality(c.conkey) - 1] @> c.conkey
				AND (i.indkey::int2[])[0:cardinality(c.conkey) - 1] <@ c.conkey) AS indexed
		FROM pg_constraint c
		WHERE c.contype = 'f' AND c.connamespace = 'public'::regnamespace`).Scan(ctx, &fks)
	if err != nil {
		t.Fatal(err)
	}

	found := map[string]bool{}
	for _, fk := range fks {
		found[fk.Name] = true
		if !fk.Indexed {
			t.Errorf("%s (%s → %s): foreign key columns are not the leading columns of any index", fk.Name, fk.Child, fk.Parent)
		}
		if tableDomains[fk.Child] != tableDomains[fk.Parent] && fk.Action != "a" && fk.Action != "n" {
			t.Errorf("%s (%s → %s): crosses domains with confdeltype %q, want NO ACTION (a) or SET NULL (n)", fk.Name, fk.Child, fk.Parent, fk.Action)
		}
		want, ok := deleteActions[fk.Name]
		if !ok {
			want = "a"
		}
		if fk.Action != want {
			t.Errorf("%s (%s → %s): confdeltype = %q, want %q; list actions other than NO ACTION in deleteActions", fk.Name, fk.Child, fk.Parent, fk.Action, want)
		}
	}
	for name := range deleteActions {
		if !found[name] {
			t.Errorf("deleteActions lists %s, which does not exist", name)
		}
	}
}
```

- [ ] **Step 2: 跑測試，照失敗訊息補齊兩張表**

Run: `make db-up && cd server && go test ./db/migrations/ -run TestForeignKeyRules -v`

如果失敗，只能是因為 `tableDomains` 少了 River 的表或 `deleteActions` 少了 River 的外鍵；照訊息補上，再跑一次直到 PASS。任何其他失敗（索引缺漏、跨領域 cascade）代表 schema 違反規則，停下來回報，不要改 migration。

- [ ] **Step 3: 確認測試抓得到錯**

逐一暫時做下面三個修改，各跑一次 Step 2 的指令，確認都 FAIL 並且訊息指出對的外鍵，之後還原：

1. 把 `deleteActions` 的 `"works_service_id_fkey": "n"` 改成 `"a"`。
2. 把 `tableDomains` 的 `"style_tags"` 刪掉。
3. 在 `deleteActions` 加 `"no_such_fkey": "c"`。

還原後 `git diff` 只剩 Step 1 的變更。

- [ ] **Step 4: 移除被取代的測試**

- 整個刪除 `TestUserForeignKeysDoNotCascade`、`TestDesignersApplicationIDIsIndexed`、`TestDesignerServicesCascadeAndIndex`、`TestWorksForeignKeyActions`。
- `TestWorkTablesIndexes` 的表格只留 `{"works", "tag_ids"}`、`{"moderation_actions", "target_type"}`，以及後面 `(target_type, target_id)` 的檢查；註解改成「不是外鍵的索引：works.tag_ids 的 GIN 索引；moderation_actions 靠 (target_type, target_id) 查紀錄。外鍵欄位的索引由 TestForeignKeyRules 檢查。」

- [ ] **Step 5: 更新 `CLAUDE.md`「資料庫」**

把：

```markdown
  - 跨領域的外鍵不寫 `ON DELETE`（預設 `NO ACTION`，擋下刪除）。刪除時由跨領域流程 package（例如 `account`）依領域依賴方向，從最上層往下呼叫各領域 `Service` 的刪除方法，最後刪被依賴的那一方。
  - 子資料要在父資料刪掉之後保留時，用 `ON DELETE SET NULL`。
  - `moderation` 只存其他領域的 ID、不設外鍵，不受影響。
```

改成：

```markdown
  - 跨領域的外鍵不用 `CASCADE`，預設 `NO ACTION`（擋下刪除）。刪除時由跨領域流程 package（例如 `account`）依領域依賴方向，從最上層往下呼叫各領域 `Service` 的刪除方法，最後刪被依賴的那一方。
  - 子資料要在父資料刪掉之後保留時，用 `ON DELETE SET NULL`（同領域、跨領域都一樣）。
  - `moderation` 只存其他領域的 ID、不設外鍵，不受影響。
- 上面兩條外鍵規則由 `server/db/migrations` 的 `TestForeignKeyRules` 掃描所有外鍵檢查。新增資料表時把它和所屬領域加進測試裡的 `tableDomains`；`ON DELETE` 不是 `NO ACTION` 的外鍵加進 `deleteActions`。
```

- [ ] **Step 6: 跑整個 migrations 測試**

Run: `cd server && go test ./db/migrations/ -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add server/db/migrations/migrations_test.go CLAUDE.md
git commit -m "Check foreign key rules by scanning the catalog"
```

---

### Task 2: account 的參與者清單

**Files:**
- Modify: `server/internal/flow/account/account.go`
- Test: `server/internal/flow/account/account_test.go`（只在 Step 1 發現抓不到刪除順序時才改）

**Interfaces:**
- Consumes: `designer.Service` 和 `work.Service` 已有的 `HideUser`、`UnhideUser`、`DeleteUserData(ctx context.Context, tx bun.Tx, userID uuid.UUID) error`。
- Produces: 無對外變更；`NewService(authSvc, designerSvc, workSvc, pause)` 簽名不變。

- [ ] **Step 1: 確認刪除順序有測試守著**

暫時把 `deleteUserData` 改成先呼叫 `s.designer.DeleteUserData` 再呼叫 `s.work.DeleteUserData`，跑：

Run: `cd server && go test ./internal/flow/account/ -run TestPurge -v`
Expected: 至少一個測試 FAIL（預期是 `TestPurgeDeletesWorksOfDueDesigner`，先刪設計師會違反 `works_designer_id_fkey`）。

用 `git checkout -- server/internal/flow/account/account.go` 還原。如果沒有任何測試失敗，在 `account_test.go` 補一個測試：設計師有作品、帳號到期，`Purge` 之後作品和設計師都不存在、`res.Purged == 1`；確認它在改反順序時失敗、還原後通過，先 commit 這個測試。

- [ ] **Step 2: 改寫 `account.go`**

在 `Service` 前面加 interface，`Service` 的 `designer`、`work` 兩個欄位換成 `participants`：

```go
// userData 是存使用者資料的領域：刪除中隱藏、取消刪除時恢復、到期時刪除。
type userData interface {
	HideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error
	UnhideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error
	DeleteUserData(ctx context.Context, tx bun.Tx, userID uuid.UUID) error
}

// Service 是 account 流程對外的入口。
type Service struct {
	auth *auth.Service
	// participants 依領域依賴方向排序，被依賴的在前；新的領域照這個順序加進 NewService。
	participants []userData
	// pause 是到期刪除時兩個帳號之間的停頓。
	pause time.Duration
	// sleep 等待指定的時間，ctx 先結束時回傳 ctx.Err()。
	sleep func(ctx context.Context, d time.Duration) error
}

// NewService 建立 account.Service。pause 是 Purge 在兩個帳號之間的停頓，0 表示不停。
func NewService(authSvc *auth.Service, designerSvc *designer.Service, workSvc *work.Service, pause time.Duration) *Service {
	return &Service{
		auth:         authSvc,
		participants: []userData{designerSvc, workSvc},
		pause:        pause,
		sleep:        sleep,
	}
}
```

三個函式改成：

```go
// hideUser 隱藏刪除中帳號在各領域的資料；tx 是 auth 開的交易。
func (s *Service) hideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	for _, p := range s.participants {
		if err := p.HideUser(ctx, tx, userID); err != nil {
			return err
		}
	}
	return nil
}

// unhideUser 取消 hideUser。
func (s *Service) unhideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	for _, p := range s.participants {
		if err := p.UnhideUser(ctx, tx, userID); err != nil {
			return err
		}
	}
	return nil
}

// deleteUserData 刪除帳號在各領域的資料。從清單最後往前刪：後面的領域參照前面的資料，被參照的最後刪。
func (s *Service) deleteUserData(ctx context.Context, tx bun.Tx, userID uuid.UUID) error {
	for i := len(s.participants) - 1; i >= 0; i-- {
		if err := s.participants[i].DeleteUserData(ctx, tx, userID); err != nil {
			return err
		}
	}
	return nil
}
```

- [ ] **Step 3: 跑 account 測試**

Run: `cd server && go test ./internal/flow/account/ -v`
Expected: PASS

- [ ] **Step 4: Commit**

```bash
git add server/internal/flow/account/account.go
git commit -m "List account participants once in dependency order"
```

- [ ] **Step 5: 再確認一次刪除順序**

把 `deleteUserData` 的迴圈暫時改成正向（`for _, p := range s.participants`），跑 Step 1 的指令確認 FAIL，再用 `git checkout -- server/internal/flow/account/account.go` 還原，確認 `git status` 乾淨。

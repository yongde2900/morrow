# 外鍵規則掃描與 account 參與者清單

第一次定期審查（2026-12-29）架構審查的第 5、6 項，合成一個 server PR。

## 第 5 項：外鍵規則改成全庫掃描的測試

### 問題

`CLAUDE.md`「資料庫」有兩條外鍵規則：

- 外鍵欄位都要有索引。
- 跨領域的外鍵不寫 `ON DELETE`。

`server/db/migrations/migrations_test.go` 目前一張表一張表手寫斷言來守這兩條規則：`TestUserForeignKeysDoNotCascade`、`TestDesignersApplicationIDIsIndexed`、`TestDesignerServicesCascadeAndIndex`、`TestWorksForeignKeyActions`，以及 `TestWorkTablesIndexes` 的一部分。新增的表（之後的 social、shop）沒有人守。

### 設計

在 `migrations_test.go` 新增 `TestForeignKeyRules`，比照 `server/internal/importrules`：從 Postgres catalog 列出 `public` schema 的所有外鍵，對照測試檔裡的兩張表來檢查。

**表一：資料表所屬的領域**（`tableDomains map[string]string`）

- 列出 `public` schema 的每一張表。
- 領域表的值是領域名稱：`users` 是 `auth`；`designer_applications`、`designers`、`designer_services` 是 `designer`；`works`、`style_categories`、`style_tags` 是 `work`；`moderation_actions` 是 `moderation`。
- 不屬於任何領域的表（`bun_migrations`、`bun_migration_locks`、`river_*`、PostGIS 的 `spatial_ref_sys`）標成 `platform`。
- catalog 裡有表不在表一裡時，測試失敗，訊息說要把它加進 `tableDomains`。表一裡有表 catalog 裡沒有時，也失敗，以免過時。

**表二：不是 `NO ACTION` 的外鍵**（`deleteActions map[string]string`，外鍵名稱 → `confdeltype`）

- 列出所有 `ON DELETE` 不是 `NO ACTION` 的外鍵和預期的動作，例如 `designer_services_designer_id_fkey` 是 `c`（CASCADE），`works_service_id_fkey` 是 `n`（SET NULL）。River 自己的外鍵如果在 catalog 裡也是 `c`，一起列上。
- catalog 裡的外鍵動作不是 `a` 卻沒列在表二，或動作和表二不同，測試失敗。新的 `CASCADE`、`SET NULL` 必須明確寫進表二。
- 表二列了 catalog 裡沒有的外鍵時，也失敗。

**每個外鍵都要通過的檢查**

1. **索引**：外鍵的欄位（`conkey`）要剛好是某個索引的前幾個欄位（`indkey` 開頭的 n 個欄位，不看順序）。主鍵也算。
2. **跨領域**：子表和父表在表一裡屬於不同領域時，動作只能是 `a`（NO ACTION）或 `n`（SET NULL）。`works_service_id_fkey`（work → designer，SET NULL）就是 `CLAUDE.md`「子資料要在父資料刪掉之後保留時，用 `ON DELETE SET NULL`」的例子。跨領域的 `CASCADE`、`RESTRICT`、`SET DEFAULT` 都失敗。
3. **動作**：照表二檢查，見上一段。

失敗訊息寫出外鍵名稱、子表、父表和違反的規則。所有違反都回報，不在第一個違反就停。

這個測試不檢查外鍵是否符合領域依賴方向（例如 `auth` 的表參照 `work` 的表）。領域之間的 import 方向已經有 `importrules` 測試守著。

**移除的測試**

- 整個移除：`TestUserForeignKeysDoNotCascade`、`TestDesignersApplicationIDIsIndexed`、`TestDesignerServicesCascadeAndIndex`、`TestWorksForeignKeyActions`。它們的斷言由 `TestForeignKeyRules` 和表二取代。
- `TestWorkTablesIndexes`：拿掉外鍵欄位（`works.designer_id`、`works.service_id`、`style_tags.category_id`），只留不是外鍵的索引：`works.tag_ids`，以及 `moderation_actions` 的 `target_type`、`(target_type, target_id)`。

**文件**

在 `CLAUDE.md`「資料庫」的外鍵規則後面加一句，說明這兩條規則由 `server/db/migrations` 的 `TestForeignKeyRules` 檢查；新增資料表要加進 `tableDomains`，不是 `NO ACTION` 的外鍵要加進 `deleteActions`。

「跨領域的外鍵不寫 `ON DELETE`」和既有的 `works_service_id_fkey`（跨領域、SET NULL）衝突，改寫成：跨領域的外鍵不用 `CASCADE`，預設 `NO ACTION`；子資料要保留時用 `SET NULL`（同一個領域內也一樣）。

## 第 6 項：account 的三份領域清單合成一份

### 問題

`server/internal/flow/account/account.go` 有三個函式：`hideUser`、`unhideUser`、`deleteUserData`。每個函式各自依序呼叫 `designer` 和 `work`，等於三份平行的領域清單，每份自己決定順序。之後加 `social` 要改三處，而且刪除的順序（先刪參照別人的資料）容易寫錯。

### 設計

```go
// userData 是存使用者資料的領域：刪除中隱藏、取消刪除時恢復、到期時刪除。
type userData interface {
	HideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error
	UnhideUser(ctx context.Context, tx bun.Tx, userID uuid.UUID) error
	DeleteUserData(ctx context.Context, tx bun.Tx, userID uuid.UUID) error
}
```

- `Service` 用 `participants []userData` 取代 `designer`、`work` 兩個欄位。清單依領域依賴方向排序，被依賴的在前：`designer`、`work`。
- `NewService` 的簽名不變，在裡面組出清單，所以 `cmd/apisrv`、`cmd/worker` 和測試都不用改。
- `hideUser`、`unhideUser` 照清單順序呼叫，遇到錯誤就回傳。
- `deleteUserData` 反過來呼叫：先刪參照別人的資料（`work` 參照 `designer`），被參照的最後刪。
- 清單旁邊的註解寫出排序規則，以及刪除為什麼要反過來。
- `designer.Service` 和 `work.Service` 都已經有這三個方法，簽名相同，不用改。

`CLAUDE.md`「刪除中帳號的隱藏」描述的行為不變，不用改。

### 測試

- 現有的 `account_test.go` 已經涵蓋隱藏、取消和到期刪除。
- 要確認刪除順序有測試守著：把 `deleteUserData` 改成正向呼叫時，要有測試失敗（設計師有作品時，先刪設計師會違反外鍵）。如果現有測試抓不到，補一個「有作品的設計師到期後被刪除」的測試。

## 範圍

- 只改 server：`server/db/migrations/migrations_test.go`、`server/internal/flow/account/`、`CLAUDE.md`「資料庫」一節，以及這份 spec 和計畫。
- 不改 migration、不改 API、不改產生的程式碼。

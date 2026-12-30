package migrations_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/migrate"

	"github.com/yongde2900/morrow/server/db/migrations"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
)

func TestDownThenUpRoundTrip(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	group, err := migrations.Down(ctx, d.Bun())
	if err != nil {
		t.Fatalf("Down() error = %v", err)
	}
	if group.IsZero() {
		t.Fatal("Down() rolled back nothing, want the migrations applied by the template")
	}
	if applied := status(t, d.Bun()).Applied(); len(applied) != 0 {
		t.Fatalf("after Down: applied = %v, want none", applied)
	}

	group, err = migrations.Up(ctx, d.Bun())
	if err != nil {
		t.Fatalf("Up() error = %v", err)
	}
	if group.IsZero() {
		t.Fatal("Up() applied nothing after Down")
	}
	if unapplied := status(t, d.Bun()).Unapplied(); len(unapplied) != 0 {
		t.Fatalf("after Up: unapplied = %v, want none", unapplied)
	}
}

func TestUserDeletionColumnsMustBeSetTogether(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	id := uuid.Must(uuid.NewV7())
	if _, err := d.Bun().ExecContext(ctx,
		"INSERT INTO users (id, email, password_hash, nickname) VALUES (?, 'a@example.com', 'x', 'x')", id); err != nil {
		t.Fatal(err)
	}

	for _, column := range []string{"deletion_requested_at", "deletion_scheduled_at"} {
		_, err := d.Bun().ExecContext(ctx, "UPDATE users SET ? = now() WHERE id = ?", bun.Ident(column), id)

		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
			t.Errorf("setting only %s: error = %v, want check violation (23514)", column, err)
		}
	}
}

func TestRiverTablesExist(t *testing.T) {
	d := dbtest.New(t)

	var exists bool
	err := d.Bun().QueryRowContext(context.Background(), "SELECT to_regclass('river_job') IS NOT NULL").Scan(&exists)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("river_job table does not exist")
	}
}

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

	violations, err := foreignKeyViolations(context.Background(), d.Bun(), "public", tableDomains, deleteActions)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range violations {
		t.Error(v)
	}
}

// foreignKeyViolations 檢查 schema 裡的每張表和外鍵，回傳違反規則的訊息（已排序）。
func foreignKeyViolations(ctx context.Context, db bun.IDB, schema string, domains, actions map[string]string) ([]string, error) {
	var violations []string

	var tables []string
	if err := db.NewRaw("SELECT tablename FROM pg_tables WHERE schemaname = ?", schema).Scan(ctx, &tables); err != nil {
		return nil, err
	}
	existing := map[string]bool{}
	for _, table := range tables {
		existing[table] = true
		if _, ok := domains[table]; !ok {
			violations = append(violations, fmt.Sprintf("table %s is not in tableDomains; add it with its domain", table))
		}
	}
	for table := range domains {
		if !existing[table] {
			violations = append(violations, fmt.Sprintf("tableDomains lists %s, which does not exist", table))
		}
	}

	// indexed：同一張表的某個非部分索引，前 n 個欄位剛好是外鍵的 n 個欄位（不看順序）。indkey 轉成陣列後從 0 開始。
	// 只用 @> 就夠：conkey 的欄位不重複，切片長度最多 n，包含全部 n 個欄位時兩邊就相等。
	var fks []struct {
		Name    string
		Child   string
		Parent  string
		Action  string
		Indexed bool
	}
	err := db.NewRaw(`SELECT c.conname AS name,
			(SELECT relname FROM pg_class WHERE oid = c.conrelid) AS child,
			(SELECT relname FROM pg_class WHERE oid = c.confrelid) AS parent,
			c.confdeltype AS action,
			EXISTS (SELECT 1 FROM pg_index i
				WHERE i.indrelid = c.conrelid
				AND i.indpred IS NULL
				AND (i.indkey::int2[])[0:cardinality(c.conkey) - 1] @> c.conkey) AS indexed
		FROM pg_constraint c
		WHERE c.contype = 'f' AND c.connamespace = ?::regnamespace`, schema).Scan(ctx, &fks)
	if err != nil {
		return nil, err
	}

	found := map[string]bool{}
	for _, fk := range fks {
		found[fk.Name] = true
		if !fk.Indexed {
			violations = append(violations, fmt.Sprintf("%s (%s → %s): foreign key columns are not the leading columns of any index", fk.Name, fk.Child, fk.Parent))
		}
		if domains[fk.Child] != domains[fk.Parent] && fk.Action != "a" && fk.Action != "n" {
			violations = append(violations, fmt.Sprintf("%s (%s → %s): crosses domains with confdeltype %q, want NO ACTION (a) or SET NULL (n)", fk.Name, fk.Child, fk.Parent, fk.Action))
		}
		want, ok := actions[fk.Name]
		if !ok {
			want = "a"
		}
		if fk.Action != want {
			violations = append(violations, fmt.Sprintf("%s (%s → %s): confdeltype = %q, want %q; list actions other than NO ACTION in deleteActions", fk.Name, fk.Child, fk.Parent, fk.Action, want))
		}
	}
	for name := range actions {
		if !found[name] {
			violations = append(violations, fmt.Sprintf("deleteActions lists %s, which does not exist", name))
		}
	}
	slices.Sort(violations)
	return violations, nil
}

// 反例：在獨立的 schema 建 fixture，確認 foreignKeyViolations 抓得到每一種違規，也不會誤報合規的外鍵。
func TestForeignKeyViolationsCatchesBadSchemas(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	_, err := d.Bun().ExecContext(ctx, `
		CREATE SCHEMA fk_fixture;
		CREATE TABLE fk_fixture.p (id int, id2 int, UNIQUE (id, id2), UNIQUE (id));

		-- 沒有索引。
		CREATE TABLE fk_fixture.no_index (id int, p_id int, CONSTRAINT no_index_fkey FOREIGN KEY (p_id) REFERENCES fk_fixture.p (id));
		-- 兩欄外鍵，索引只有一欄。
		CREATE TABLE fk_fixture.short_index (a int, b int, CONSTRAINT short_index_fkey FOREIGN KEY (a, b) REFERENCES fk_fixture.p (id, id2));
		CREATE INDEX ON fk_fixture.short_index (a);
		-- 索引在別張表（欄位位置和外鍵相同）。
		CREATE TABLE fk_fixture.other_table_child (id int, p_id int, CONSTRAINT other_table_fkey FOREIGN KEY (p_id) REFERENCES fk_fixture.p (id));
		CREATE TABLE fk_fixture.other_table_holder (id int, p_id int);
		CREATE INDEX ON fk_fixture.other_table_holder (p_id);
		-- 部分索引。
		CREATE TABLE fk_fixture.partial_index (id int, p_id int, CONSTRAINT partial_index_fkey FOREIGN KEY (p_id) REFERENCES fk_fixture.p (id));
		CREATE INDEX ON fk_fixture.partial_index (p_id) WHERE p_id > 0;
		-- 跨領域 CASCADE（有索引，也列進 actions）。
		CREATE TABLE fk_fixture.cross_cascade (id int, p_id int, CONSTRAINT cross_cascade_fkey FOREIGN KEY (p_id) REFERENCES fk_fixture.p (id) ON DELETE CASCADE);
		CREATE INDEX ON fk_fixture.cross_cascade (p_id);
		-- 合規：同領域 CASCADE 並有索引。
		CREATE TABLE fk_fixture.compliant (id int, p_id int, CONSTRAINT compliant_fkey FOREIGN KEY (p_id) REFERENCES fk_fixture.p (id) ON DELETE CASCADE);
		CREATE INDEX ON fk_fixture.compliant (p_id);
		-- 同領域、有索引、SET NULL，但沒列在 actions。
		CREATE TABLE fk_fixture.unlisted_action (id int, p_id int, CONSTRAINT unlisted_action_fkey FOREIGN KEY (p_id) REFERENCES fk_fixture.p (id) ON DELETE SET NULL);
		CREATE INDEX ON fk_fixture.unlisted_action (p_id);
		-- 不在 domains 的表。
		CREATE TABLE fk_fixture.unregistered (id int);`)
	if err != nil {
		t.Fatal(err)
	}

	domains := map[string]string{
		"p": "x", "no_index": "x", "short_index": "x", "other_table_child": "x", "other_table_holder": "x",
		"partial_index": "x", "cross_cascade": "y", "compliant": "x", "unlisted_action": "x",
		"not_created": "x",
	}
	actions := map[string]string{
		"cross_cascade_fkey": "c",
		"compliant_fkey":     "c",
		"no_such_fkey":       "c",
	}
	got, err := foreignKeyViolations(ctx, d.Bun(), "fk_fixture", domains, actions)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"no_index_fkey (no_index → p): foreign key columns are not the leading columns of any index",
		"short_index_fkey (short_index → p): foreign key columns are not the leading columns of any index",
		"other_table_fkey (other_table_child → p): foreign key columns are not the leading columns of any index",
		"partial_index_fkey (partial_index → p): foreign key columns are not the leading columns of any index",
		`cross_cascade_fkey (cross_cascade → p): crosses domains with confdeltype "c", want NO ACTION (a) or SET NULL (n)`,
		`unlisted_action_fkey (unlisted_action → p): confdeltype = "n", want "a"; list actions other than NO ACTION in deleteActions`,
		"table unregistered is not in tableDomains; add it with its domain",
		"tableDomains lists not_created, which does not exist",
		"deleteActions lists no_such_fkey, which does not exist",
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("violations =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// 不是外鍵的索引：works.tag_ids 的 GIN 索引；moderation_actions 靠 (target_type, target_id) 查紀錄。
// 外鍵欄位的索引由 TestForeignKeyRules 檢查。
func TestWorkTablesIndexes(t *testing.T) {
	d := dbtest.New(t)

	for _, c := range []struct{ table, column string }{
		{"works", "tag_ids"},
		{"moderation_actions", "target_type"},
	} {
		var exists bool
		err := d.Bun().QueryRowContext(context.Background(), `SELECT EXISTS (
			SELECT 1 FROM pg_index i
			JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = i.indkey[0]
			WHERE i.indrelid = ?::regclass AND a.attname = ?)`, c.table, c.column).Scan(&exists)
		if err != nil {
			t.Fatal(err)
		}
		if !exists {
			t.Errorf("%s.%s is not the first column of any index", c.table, c.column)
		}
	}

	var exists bool
	err := d.Bun().QueryRowContext(context.Background(), `SELECT EXISTS (
		SELECT 1 FROM pg_indexes WHERE tablename = 'moderation_actions' AND indexdef LIKE '%(target_type, target_id)')`).Scan(&exists)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Error("moderation_actions (target_type, target_id) is not indexed")
	}
}

func TestStyleTagsSeeded(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	var categories int
	if err := d.Bun().QueryRowContext(ctx, "SELECT count(*) FROM style_categories WHERE id = 'hair'").Scan(&categories); err != nil {
		t.Fatal(err)
	}
	if categories != 1 {
		t.Errorf("style_categories hair rows = %d, want 1", categories)
	}

	var tags int
	if err := d.Bun().QueryRowContext(ctx, "SELECT count(*) FROM style_tags WHERE category_id = 'hair'").Scan(&tags); err != nil {
		t.Fatal(err)
	}
	if tags < 15 {
		t.Errorf("hair style_tags = %d, want at least 15", tags)
	}
}

func TestWorkStatusCheck(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	userID := uuid.Must(uuid.NewV7())
	if _, err := d.Bun().ExecContext(ctx,
		"INSERT INTO users (id, email, password_hash, nickname) VALUES (?, 'w@example.com', 'x', 'x')", userID); err != nil {
		t.Fatal(err)
	}
	appID := uuid.Must(uuid.NewV7())
	if _, err := d.Bun().ExecContext(ctx, `INSERT INTO designer_applications (id, user_id, status, display_name, shop_name, instagram, skills, reviewed_at)
		VALUES (?, ?, 'approved', 'd', 's', 'i', ARRAY['hair'], now())`, appID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Bun().ExecContext(ctx, "INSERT INTO designers (user_id, application_id, display_name, instagram, skills) VALUES (?, ?, 'd', 'i', ARRAY['hair'])", userID, appID); err != nil {
		t.Fatal(err)
	}

	for _, status := range []string{"processing", "failed", "draft", "published", "hidden"} {
		if _, err := d.Bun().ExecContext(ctx, `INSERT INTO works (id, designer_id, video_id, status, cover_time_ms)
			VALUES (?, ?, ?, ?, 0)`, uuid.Must(uuid.NewV7()), userID, "v-"+status, status); err != nil {
			t.Errorf("status %s: %v", status, err)
		}
	}
	_, err := d.Bun().ExecContext(ctx, `INSERT INTO works (id, designer_id, video_id, status, cover_time_ms)
		VALUES (?, ?, 'v-bad', 'bogus', 0)`, uuid.Must(uuid.NewV7()), userID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Errorf("status bogus: error = %v, want check violation (23514)", err)
	}
}

func TestDraftStatusDownMigrationTurnsDraftsIntoProcessing(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	userID := uuid.Must(uuid.NewV7())
	if _, err := d.Bun().ExecContext(ctx,
		"INSERT INTO users (id, email, password_hash, nickname) VALUES (?, 'w@example.com', 'x', 'x')", userID); err != nil {
		t.Fatal(err)
	}
	appID := uuid.Must(uuid.NewV7())
	if _, err := d.Bun().ExecContext(ctx, `INSERT INTO designer_applications (id, user_id, status, display_name, shop_name, instagram, skills, reviewed_at)
		VALUES (?, ?, 'approved', 'd', 's', 'i', ARRAY['hair'], now())`, appID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Bun().ExecContext(ctx, "INSERT INTO designers (user_id, application_id, display_name, instagram, skills) VALUES (?, ?, 'd', 'i', ARRAY['hair'])", userID, appID); err != nil {
		t.Fatal(err)
	}
	workID := uuid.Must(uuid.NewV7())
	if _, err := d.Bun().ExecContext(ctx, `INSERT INTO works (id, designer_id, video_id, status, cover_time_ms)
		VALUES (?, ?, 'v1', 'draft', 0)`, workID, userID); err != nil {
		t.Fatal(err)
	}

	_, down := readMigration(t, "add_work_draft_status")
	if _, err := d.Bun().ExecContext(ctx, down); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := d.Bun().QueryRowContext(ctx, "SELECT status FROM works WHERE id = ?", workID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "processing" {
		t.Errorf("status after down = %q, want processing", status)
	}
}

// River 自己的 migrator 靠 river_migration 判斷哪些版本套用過。
func TestRiverMigrationVersionsRecorded(t *testing.T) {
	d := dbtest.New(t)

	var versions string
	err := d.Bun().QueryRowContext(context.Background(),
		"SELECT coalesce(string_agg(version::text, ',' ORDER BY version), '') FROM river_migration WHERE line = 'main'").Scan(&versions)
	if err != nil {
		t.Fatal(err)
	}
	// River v0.51.2 的 migrate-get --all 包含 001 到 008。
	if want := "1,2,3,4,5,6,7,8"; versions != want {
		t.Fatalf("river_migration versions = %q, want %q", versions, want)
	}
}

func status(t *testing.T, db *bun.DB) migrate.MigrationSlice {
	t.Helper()
	ms, err := migrate.NewMigrator(db, migrations.Migrations).MigrationsWithStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return ms
}

func TestWorksFeedIndex(t *testing.T) {
	d := dbtest.New(t)

	var def string
	err := d.Bun().QueryRowContext(context.Background(),
		`SELECT indexdef FROM pg_indexes WHERE tablename = 'works' AND indexname = 'works_feed'`).Scan(&def)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(def, "(published_at DESC, id DESC)") || !strings.Contains(def, "WHERE") || !strings.Contains(def, "unlisted_at IS NULL") {
		t.Errorf("indexdef = %s", def)
	}
}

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

// 既有帳號的暱稱用 email 的 @ 前面那段回填，超過 30 個字時截斷。
func TestUserNicknameBackfill(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	up, down := readMigration(t, "add_user_nickname")
	if _, err := d.Bun().ExecContext(ctx, down); err != nil {
		t.Fatal(err)
	}
	short, long := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := d.Bun().ExecContext(ctx,
		"INSERT INTO users (id, email, password_hash) VALUES (?, 'amy@example.com', 'x'), (?, ?, 'x')",
		short, long, strings.Repeat("a", 40)+"@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Bun().ExecContext(ctx, up); err != nil {
		t.Fatal(err)
	}

	for id, want := range map[uuid.UUID]string{short: "amy", long: strings.Repeat("a", 30)} {
		var got string
		if err := d.Bun().QueryRowContext(ctx, "SELECT nickname FROM users WHERE id = ?", id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("nickname = %q, want %q", got, want)
		}
	}
	_, err := d.Bun().ExecContext(ctx, "INSERT INTO users (id, email, password_hash) VALUES (?, 'b@example.com', 'x')", uuid.Must(uuid.NewV7()))
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23502" {
		t.Errorf("insert without nickname: error = %v, want not-null violation (23502)", err)
	}
}

// readMigration 讀出名稱是 name 的那一對 .tx.up.sql / .tx.down.sql。
func readMigration(t *testing.T, name string) (up, down string) {
	t.Helper()
	read := func(suffix string) string {
		matches, err := fs.Glob(migrations.FS(), "*_"+name+suffix)
		if err != nil || len(matches) != 1 {
			t.Fatalf("glob %s%s: %v %v", name, suffix, matches, err)
		}
		b, err := fs.ReadFile(migrations.FS(), matches[0])
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	return read(".tx.up.sql"), read(".tx.down.sql")
}

package migrations_test

import (
	"context"
	"errors"
	"io/fs"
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

	_, err := d.Bun().ExecContext(ctx, `INSERT INTO works (id, designer_id, video_id, status, cover_time_ms)
		VALUES (?, ?, 'v1', 'draft', 0)`, uuid.Must(uuid.NewV7()), userID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Errorf("status draft: error = %v, want check violation (23514)", err)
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

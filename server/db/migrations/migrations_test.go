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

// 刪除帳號要由各領域自己刪資料，參照 users 的外鍵不能 cascade。
func TestUserForeignKeysDoNotCascade(t *testing.T) {
	d := dbtest.New(t)

	for _, name := range []string{"designer_applications_user_id_fkey", "designers_user_id_fkey"} {
		var deleteAction string
		err := d.Bun().QueryRowContext(context.Background(),
			"SELECT confdeltype FROM pg_constraint WHERE conname = ?", name).Scan(&deleteAction)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if deleteAction != "a" {
			t.Errorf("%s confdeltype = %q, want %q (NO ACTION)", name, deleteAction, "a")
		}
	}
}

// 刪除申請時 Postgres 要查 designers.application_id，沒有索引會掃整張表。
func TestDesignersApplicationIDIsIndexed(t *testing.T) {
	d := dbtest.New(t)

	var exists bool
	err := d.Bun().QueryRowContext(context.Background(), `SELECT EXISTS (
		SELECT 1 FROM pg_index i
		JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = i.indkey[0]
		WHERE i.indrelid = 'designers'::regclass AND a.attname = 'application_id')`).Scan(&exists)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("designers.application_id is not indexed")
	}
}

// 服務項目離開設計師就沒有意義，跟著刪除；外鍵欄位要有索引。
func TestDesignerServicesCascadeAndIndex(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	var deleteAction string
	err := d.Bun().QueryRowContext(ctx,
		"SELECT confdeltype FROM pg_constraint WHERE conname = 'designer_services_designer_id_fkey'").Scan(&deleteAction)
	if err != nil {
		t.Fatal(err)
	}
	if deleteAction != "c" {
		t.Errorf("confdeltype = %q, want %q (CASCADE)", deleteAction, "c")
	}

	var exists bool
	err = d.Bun().QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM pg_indexes WHERE tablename = 'designer_services' AND indexdef LIKE '%(designer_id, "position")')`).Scan(&exists)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("designer_services (designer_id, position) is not indexed")
	}
}

// 作品的外鍵：服務刪掉作品保留、設計師是跨領域不能 cascade。
func TestWorksForeignKeyActions(t *testing.T) {
	d := dbtest.New(t)

	for name, want := range map[string]string{
		"works_service_id_fkey":  "n",
		"works_designer_id_fkey": "a",
	} {
		var got string
		err := d.Bun().QueryRowContext(context.Background(),
			"SELECT confdeltype FROM pg_constraint WHERE conname = ?", name).Scan(&got)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got != want {
			t.Errorf("%s confdeltype = %q, want %q", name, got, want)
		}
	}
}

// 外鍵欄位都要有以它開頭的索引；moderation_actions 靠 (target_type, target_id) 查紀錄。
func TestWorkTablesIndexes(t *testing.T) {
	d := dbtest.New(t)

	for _, c := range []struct{ table, column string }{
		{"works", "designer_id"},
		{"works", "service_id"},
		{"works", "tag_ids"},
		{"style_tags", "category_id"},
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

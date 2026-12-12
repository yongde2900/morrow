package migrations_test

import (
	"context"
	"errors"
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
		"INSERT INTO users (id, email, password_hash) VALUES (?, 'a@example.com', 'x')", id); err != nil {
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

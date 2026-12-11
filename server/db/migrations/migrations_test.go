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

func status(t *testing.T, db *bun.DB) migrate.MigrationSlice {
	t.Helper()
	ms, err := migrate.NewMigrator(db, migrations.Migrations).MigrationsWithStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return ms
}

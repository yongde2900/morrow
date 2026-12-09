package migrations_test

import (
	"context"
	"testing"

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

func status(t *testing.T, db *bun.DB) migrate.MigrationSlice {
	t.Helper()
	ms, err := migrate.NewMigrator(db, migrations.Migrations).MigrationsWithStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return ms
}

package db_test

import (
	"context"
	"testing"

	"github.com/yongde2900/morrow/server/internal/platform/db"
	"github.com/yongde2900/morrow/server/internal/platform/db/dbtest"
)

func TestOpenFailsWhenUnreachable(t *testing.T) {
	_, err := db.Open(context.Background(), "postgres://morrow:morrow@localhost:1/morrow?sslmode=disable")
	if err == nil {
		t.Fatal("Open() error = nil, want error for unreachable database")
	}
}

func TestExtensionsInstalled(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	rows, err := d.Bun().QueryContext(ctx,
		"SELECT extname FROM pg_extension WHERE extname IN ('postgis', 'vector') ORDER BY extname")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var got []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		got = append(got, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "postgis" || got[1] != "vector" {
		t.Fatalf("extensions = %v, want [postgis vector]", got)
	}
}

func TestDatabasesAreIsolated(t *testing.T) {
	a := dbtest.New(t)
	b := dbtest.New(t)
	ctx := context.Background()

	if _, err := a.Bun().ExecContext(ctx, "CREATE TABLE only_in_a (id int)"); err != nil {
		t.Fatal(err)
	}

	var exists bool
	if err := b.Bun().QueryRowContext(ctx, "SELECT to_regclass('only_in_a') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("table created in one test database is visible in another")
	}
}
